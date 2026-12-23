package org

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// inputsBinding is the name `$inputs` takes in Passport expressions, so no
// transform alias may shadow it.
const inputsBinding = "inputs"

// inputResolver looks up issued Passports by Digital Link path. Issued Passports
// are immutable, so a hit stays valid across Commit retries and is cached; a miss
// is not, because the upstream may issue between retries.
type inputResolver struct {
	store DPPStore
	cache map[string]DPPRecord
	// signatures nil checks no signature.
	signatures SignatureChecker
}

func newInputResolver(store DPPStore) *inputResolver {
	return &inputResolver{store: store, cache: map[string]DPPRecord{}}
}

var (
	errInputNotFound     = errors.New("no issued Passport at this Digital Link")
	errInputNotAPassport = errors.New("not a Passport Digital Link")
)

// resolve takes a canonical path; callers canonicalize first so the cache key is
// the Passport's identity.
func (r *inputResolver) resolve(ctx context.Context, link string) (DPPRecord, error) {
	if rec, ok := r.cache[link]; ok {
		return rec, nil
	}
	if r.store == nil {
		return DPPRecord{}, refuse(http.StatusBadRequest, CodeNotConfigured, "passport store not configured")
	}
	gtin, lot, serial, err := untp.ParsePath(link)
	if err != nil {
		return DPPRecord{}, errInputNotAPassport
	}
	rec, err := r.store.GetByIdentity(ctx, gtin, lot, serial)
	if errors.Is(err, ErrNotFound) {
		return DPPRecord{}, errInputNotFound
	}
	if err != nil {
		return DPPRecord{}, err
	}
	r.cache[link] = rec
	return rec, nil
}

type inputRefusalReason int

const (
	refusedNotAPassport inputRefusalReason = iota + 1
	refusedNotFound
	refusedWrongSource
)

// inputRefusal is why a Digital Link cannot feed an input. Commit, issue and the
// picker each map the reason to their own error type, code and wording.
type inputRefusal struct {
	reason inputRefusalReason
	issuer PassportSource
}

func (f inputRefusal) code() RefusalCode {
	switch f.reason {
	case refusedNotAPassport:
		return CodeInputNotPassport
	case refusedNotFound:
		return CodeInputNotFound
	}
	return CodeInputWrongSource
}

// err words the refusal; declared, when non-empty, names the sources the input
// would have accepted.
func (f inputRefusal) err(declared PassportSources) error {
	switch f.reason {
	case refusedNotAPassport:
		return errInputNotAPassport
	case refusedNotFound:
		return errInputNotFound
	}
	msg := "issued by " + f.issuer.String() + ", not a declared source"
	if len(declared) > 0 {
		msg += " (" + declared.String() + ")"
	}
	return errors.New(msg)
}

// admit resolves link to an issued Passport and checks that one of specs declares
// its source. A refusal is an expected outcome; err is a store failure.
func (r *inputResolver) admit(ctx context.Context, specs []PassportInputSpec, link string) (DPPRecord, *inputRefusal, error) {
	rec, err := r.resolve(ctx, link)
	switch {
	case errors.Is(err, errInputNotAPassport):
		return DPPRecord{}, &inputRefusal{reason: refusedNotAPassport}, nil
	case errors.Is(err, errInputNotFound):
		return DPPRecord{}, &inputRefusal{reason: refusedNotFound}, nil
	case err != nil:
		return DPPRecord{}, nil, err
	}
	for _, in := range specs {
		if in.admits(rec) {
			return rec, nil, nil
		}
	}
	return DPPRecord{}, &inputRefusal{reason: refusedWrongSource, issuer: PassportSource{Org: rec.Org, Stream: rec.Stream, Kind: rec.Kind}}, nil
}

// canonicalPassportPath accepts only the exact path issue would write. Input
// values are compared and indexed as strings, so two spellings of one Passport
// must not both be stored.
func canonicalPassportPath(raw string) error {
	gtin, lot, serial, err := untp.ParsePath(raw)
	if err != nil {
		return fmt.Errorf("not a Digital Link path")
	}
	if untp.URL(gtin, lot, serial) != raw {
		return fmt.Errorf("not in canonical form %s", untp.URL(gtin, lot, serial))
	}
	return nil
}

// checkInputWrites validates the input fields this Commit changed on the entities
// it touched. Unchanged values were checked when they were written. It reads the
// Passport store and writes nothing, so it is safe inside a Domain Update
// callback. min is left to gatherPassportInputs.
func checkInputWrites(ctx context.Context, cfg OrgConfig, before, after Domain, touched []EntityTouch, r *inputResolver) error {
	seen := map[entityKey]struct{}{}
	for _, touch := range touched {
		key := entityKey{touch.Entity, touch.ID}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		spec := cfg.Domain.Entities[touch.Entity]
		was, now := before.Entities[touch.Entity][touch.ID], after.Entities[touch.Entity][touch.ID]
		for _, field := range sortedKeys(spec.Inputs) {
			if reflect.DeepEqual(was[field], now[field]) {
				continue
			}
			if err := checkInputValue(ctx, spec.Inputs[field], now[field], r); err != nil {
				var bad inputValueError
				if !errors.As(err, &bad) {
					return err
				}
				return bad.refusal(string(touch.Entity)+"."+field, []string{string(touch.Entity), field})
			}
		}
	}
	return nil
}

// inputValueError names the offending value, so an operator can tell which of
// several picked Passports was refused.
type inputValueError struct {
	code   RefusalCode
	link   string
	max    int
	reason error
}

func (e inputValueError) Error() string {
	if e.link == "" {
		return e.reason.Error()
	}
	return fmt.Sprintf("%v (%s)", e.reason, e.link)
}

func (e inputValueError) Unwrap() error { return e.reason }

// refusal names the input as label; field is nil for a link no input field holds.
func (e inputValueError) refusal(label string, field []string) *Refusal {
	r := refuse(http.StatusBadRequest, e.code, label+": "+e.Error())
	r.Field, r.Link, r.Max = field, e.link, e.max
	return r
}

func checkInputValue(ctx context.Context, in PassportInputSpec, value any, r *inputResolver) error {
	links, err := inputLinks(in, value)
	if err != nil {
		return inputValueError{code: CodeInvalidValue, reason: err}
	}
	if in.Max > 0 && len(links) > in.Max {
		return inputValueError{code: CodeInputTooMany, max: in.Max, reason: fmt.Errorf("holds %d Passports, more than max %d", len(links), in.Max)}
	}
	seen := map[string]struct{}{}
	for _, link := range links {
		if err := canonicalPassportPath(link); err != nil {
			return inputValueError{code: CodeInputNotPassport, link: link, reason: err}
		}
		if _, dup := seen[link]; dup {
			return inputValueError{code: CodeInputDuplicate, link: link, reason: errors.New("listed twice")}
		}
		seen[link] = struct{}{}
		if _, refusal, err := r.admit(ctx, []PassportInputSpec{in}, link); err != nil {
			return err
		} else if refusal != nil {
			return inputValueError{code: refusal.code(), link: link, reason: refusal.err(in.From)}
		}
	}
	return nil
}

// inputLinks reads a stored input value as Digital Link paths. Absent, null and
// "" (a cleared single input) hold none.
func inputLinks(in PassportInputSpec, value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	if !in.Many {
		s, ok := value.(string)
		if !ok {
			return nil, errors.New("must be one Digital Link path")
		}
		if s == "" {
			return nil, nil
		}
		return []string{s}, nil
	}
	switch list := value.(type) {
	case []string:
		return list, nil
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, errors.New("must be a list of Digital Link paths")
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, errors.New("must be a list of Digital Link paths")
}

func (in PassportInputSpec) admits(rec DPPRecord) bool {
	for _, src := range in.From {
		if src.admits(rec) {
			return true
		}
	}
	return false
}

func (s PassportSources) String() string {
	names := make([]string, len(s))
	for i, src := range s {
		names[i] = src.String()
	}
	return strings.Join(names, ", ")
}

// passportInputView is one upstream Passport that a Passport being issued names.
// Field is the input field holding it, or "" when dpp.inputs returned a path that
// no input field of the subject or its linked entities holds.
type passportInputView struct {
	Field        string
	Record       DPPRecord
	Digest       string
	SignedDigest string
}

// gatherPassportInputs resolves the upstream Passports a Passport for subjectID
// names. Commit calls it inside the Domain Update callback and hands the result
// to freezeDPP, so nothing is resolved after the Domain write. The Lock preview
// calls it with enforceMin false, so it shows what would freeze before the
// operator has filled every input.
func gatherPassportInputs(ctx context.Context, cfg OrgConfig, ev *exprDomain, subjectID string, r *inputResolver, enforceMin bool) ([]passportInputView, error) {
	if cfg.DPP == nil {
		return nil, nil
	}
	subjectKind := strings.TrimSpace(cfg.DPP.Subject.Entity)
	if _, ok := ev.Kind(subjectKind)[subjectID]; !ok {
		return nil, nil
	}
	expr := strings.TrimSpace(cfg.DPP.Inputs)
	holders := inputHolders(cfg.Domain, ev.Domain, subjectKind, subjectID, expr != "")
	if enforceMin {
		if err := checkInputMins(cfg.Domain, holders); err != nil {
			return nil, err
		}
	}

	type pick struct{ holder, field, link string }
	var picks []pick
	if expr == "" {
		for _, h := range holders {
			for _, field := range sortedKeys(cfg.Domain.Entities[h.kind].Inputs) {
				links, _ := inputLinks(cfg.Domain.Entities[h.kind].Inputs[field], h.facts[field])
				for _, link := range links {
					picks = append(picks, pick{h.kind, field, link})
				}
			}
		}
	} else {
		links, err := evalDPPInputs(expr, ev.passportBindings(subjectID))
		if err != nil {
			return nil, refuseExpr(err)
		}
		for _, link := range links {
			kind, field := holderOf(cfg.Domain, holders, link)
			picks = append(picks, pick{kind, field, link})
		}
	}

	var views []passportInputView
	seen := map[string]struct{}{}
	for _, p := range picks {
		if _, dup := seen[p.link]; dup {
			continue
		}
		seen[p.link] = struct{}{}
		label, specs := "passport.inputs", allInputSpecs(cfg.Domain)
		if p.field != "" {
			label, specs = p.holder+"."+p.field, []PassportInputSpec{cfg.Domain.Entities[p.holder].Inputs[p.field]}
		}
		rec, err := resolveInput(ctx, specs, p.link, r)
		if err != nil {
			var bad inputValueError
			if errors.As(err, &bad) {
				var field []string
				if p.field != "" {
					field = []string{p.holder, p.field}
				}
				return nil, bad.refusal(label, field)
			}
			return nil, err
		}
		digest, err := passportDigest(rec)
		if err != nil {
			return nil, err
		}
		view := passportInputView{Field: p.field, Record: rec, Digest: digest}
		if rec.Signed != "" {
			view.SignedDigest = sha256Multibase([]byte(rec.Signed))
		}
		views = append(views, view)
	}
	return views, nil
}

// inputHolder is an entity whose input fields may feed the Passport.
type inputHolder struct {
	kind, id string
	facts    map[string]any
}

// inputHolders lists the subject, then (when dpp.inputs is set) every entity one
// declared ref away from it in either direction, by kind then id. Only kinds that
// declare inputs are listed. One hop covers rows that ref their parent and a
// parent the subject refs; deeper shapes name their paths in dpp.inputs and are
// attributed to no field.
func inputHolders(dc DomainConfig, d Domain, subjectKind, subjectID string, linked bool) []inputHolder {
	subjectSpec := dc.Entities[subjectKind]
	subjectFacts := d.Entities[subjectKind][subjectID]
	var out []inputHolder
	seen := map[entityKey]struct{}{}
	add := func(kind, id string) {
		facts, ok := d.Entities[kind][id]
		key := entityKey{kind, id}
		if _, dup := seen[key]; dup || !ok || len(dc.Entities[kind].Inputs) == 0 {
			return
		}
		seen[key] = struct{}{}
		out = append(out, inputHolder{kind, id, facts})
	}
	add(subjectKind, subjectID)
	if !linked {
		return out
	}
	for _, kind := range sortedKeys(dc.Entities) {
		spec := dc.Entities[kind]
		if len(spec.Inputs) == 0 {
			continue
		}
		var ids []string
		for _, via := range spec.refsTo(subjectKind) {
			for id, facts := range d.Entities[kind] {
				if refID(facts, via) == subjectID {
					ids = append(ids, id)
				}
			}
		}
		for _, via := range subjectSpec.refsTo(kind) {
			if id := refID(subjectFacts, via); id != "" {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		for _, id := range ids {
			add(kind, id)
		}
	}
	return out
}

// checkInputMins enforces min per holder: min is declared on the entity kind, so
// each linked entity of that kind must hold min Passports in the field, as the
// subject must under the default inputs. A row that names no upstream Passport
// therefore blocks the Lock. How many rows a Passport needs is not an input
// law; Config states it with readyWhen or the Task schema.
func checkInputMins(dc DomainConfig, holders []inputHolder) error {
	for _, h := range holders {
		inputs := dc.Entities[h.kind].Inputs
		for _, field := range sortedKeys(inputs) {
			in := inputs[field]
			links, err := inputLinks(in, h.facts[field])
			refused := func(code RefusalCode, message string) *Refusal {
				r := refuse(http.StatusBadRequest, code, fmt.Sprintf("%s.%s: %s (%s %s)", h.kind, field, message, h.kind, h.id))
				r.Field, r.ID = []string{h.kind, field}, h.id
				return r
			}
			if err != nil {
				return refused(CodeInvalidValue, err.Error())
			}
			if len(links) < in.Min {
				r := refused(CodeInputTooFew, fmt.Sprintf("holds %d Passports, fewer than min %d", len(links), in.Min))
				r.Min = in.Min
				return r
			}
		}
	}
	return nil
}

// holderOf names the first holder field, in holder then field order, that holds
// link. Reuse is allowed, so the same path may sit in several fields.
func holderOf(dc DomainConfig, holders []inputHolder, link string) (string, string) {
	for _, h := range holders {
		inputs := dc.Entities[h.kind].Inputs
		for _, field := range sortedKeys(inputs) {
			links, _ := inputLinks(inputs[field], h.facts[field])
			if slices.Contains(links, link) {
				return h.kind, field
			}
		}
	}
	return "", ""
}

func allInputSpecs(dc DomainConfig) []PassportInputSpec {
	var out []PassportInputSpec
	for _, kind := range sortedKeys(dc.Entities) {
		inputs := dc.Entities[kind].Inputs
		for _, field := range sortedKeys(inputs) {
			out = append(out, inputs[field])
		}
	}
	return out
}

// resolveInput re-checks a value at issue: the Config may have changed since the
// value was written, and dpp.inputs paths were never checked on write. Signatures are checked only
// here, because what is signed next says that it was made from these Passports.
func resolveInput(ctx context.Context, specs []PassportInputSpec, link string, r *inputResolver) (DPPRecord, error) {
	if err := canonicalPassportPath(link); err != nil {
		return DPPRecord{}, inputValueError{code: CodeInputNotPassport, link: link, reason: err}
	}
	rec, refusal, err := r.admit(ctx, specs, link)
	if err != nil {
		return DPPRecord{}, err
	}
	if refusal != nil {
		return DPPRecord{}, inputValueError{code: refusal.code(), link: link, reason: refusal.err(nil)}
	}
	if r.signatures != nil && rec.Signed != "" {
		if err := checkSignedRecord(r.signatures, rec); err != nil {
			log.Printf("org: input %s: signature: %v", link, err)
			return DPPRecord{}, inputValueError{code: CodeInputSignature, link: link, reason: errors.New("the signature of this Passport could not be confirmed, ask the administrator")}
		}
	}
	return rec, nil
}

// evalDPPInputs reads dpp.inputs as Digital Link paths. Undefined, null and ""
// name none, so an expression over rows with a cleared input still evaluates.
func evalDPPInputs(expr string, bindings ExprBindings) ([]string, error) {
	got, err := evaluateExpr(expr, map[string]any{}, bindings)
	if err != nil {
		return nil, fmt.Errorf("passport.inputs: %w", err)
	}
	var items []any
	switch v := got.(type) {
	case nil:
		return nil, nil
	case string:
		items = []any{v}
	case []any:
		items = v
	default:
		return nil, fmt.Errorf("passport.inputs must evaluate to Digital Link paths, got %T", got)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok && item != nil {
			return nil, fmt.Errorf("passport.inputs must evaluate to Digital Link paths, got %T", item)
		}
		if s != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// inputsBag is `$inputs`: each upstream record with its snapshot, tagged with the
// field holding it. Snapshots pass through JSON so a Mongo-decoded record reads
// like a fresh one.
func inputsBag(views []passportInputView) []any {
	out := make([]any, 0, len(views))
	for _, v := range views {
		rec := v.Record
		out = append(out, map[string]any{
			"field":         v.Field,
			"digitalLink":   rec.DigitalLink,
			"org":           rec.Org,
			"stream":        rec.Stream,
			"kind":          rec.Kind,
			"subjectId":     rec.SubjectID,
			"gtin":          rec.GTIN,
			"lot":           rec.Lot,
			"serial":        rec.Serial,
			"productName":   rec.ProductName,
			"description":   rec.Description,
			"issuedAt":      rec.IssuedAt,
			"configVersion": rec.ConfigVersion,
			"digest":        v.Digest,
			"snapshot":      cloneMapJSON(rec.Snapshot),
		})
	}
	return out
}

func frozenInputs(views []passportInputView) []PassportInput {
	if len(views) == 0 {
		return nil
	}
	out := make([]PassportInput, len(views))
	for i, v := range views {
		rec := v.Record
		out[i] = PassportInput{
			Field:     v.Field,
			Org:       rec.Org,
			Stream:    rec.Stream,
			Kind:      rec.Kind,
			SubjectID: rec.SubjectID,
			// Not rec.DigitalLink: records are found by these three.
			DigitalLink:  untp.URL(rec.GTIN, rec.Lot, rec.Serial),
			GTIN:         rec.GTIN,
			Lot:          rec.Lot,
			Serial:       rec.Serial,
			ProductName:  rec.ProductName,
			IssuedAt:     rec.IssuedAt,
			Digest:       v.Digest,
			SignedDigest: v.SignedDigest,
		}
	}
	return out
}

// passportDigest fingerprints an issued record: a multibase (base64url) sha2-256
// multihash of the record's JSON with keys sorted and no HTML escaping. Issued
// records never change, so every field counts, except the signed text, which is
// made from the others; the store's own id is not part of the record. Going through
// a generic map sorts keys independently of struct field order and makes a
// Mongo-decoded record hash like the one that was created. It is not the
// credential's digestMultibase: that is SignedDigest.
func passportDigest(rec DPPRecord) (string, error) {
	raw, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(generic); err != nil {
		return "", err
	}
	return sha256Multibase(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}

func sha256Multibase(data []byte) string {
	sum := sha256.Sum256(data)
	return untp.SHA256Multibase(hex.EncodeToString(sum[:]))
}
