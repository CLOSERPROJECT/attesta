package org

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// DPPConfig is the root Org Config passport scheme (one shape per version).
type DPPConfig struct {
	Subject  DPPSubjectConfig  `json:"subject" yaml:"subject"`
	Identity DPPIdentityConfig `json:"identity" yaml:"identity"`
	// Inputs evaluates to the Digital Link paths of the upstream Passports this
	// Passport names, for Configs that bind them on another entity than the
	// subject. Empty means the subject entity's own input fields.
	Inputs   string            `json:"inputs,omitempty" yaml:"inputs"`
	Snapshot DPPSnapshotConfig `json:"snapshot" yaml:"snapshot"`
	// Files are the snapshot keys whose files anyone may open; dots go down, lists are passed
	// through. Files at other keys are only listed.
	Files []string       `json:"files,omitempty" yaml:"files"`
	UNTP  *DPPUNTPConfig `json:"untp,omitempty" yaml:"untp"`
}

// DPPSubjectConfig binds the Lock Job instance id to a Domain entity kind.
type DPPSubjectConfig struct {
	Entity string `json:"entity" yaml:"entity"`
}

// DPPIdentityConfig maps Digital Link / product copy from Domain via exprs or literals.
type DPPIdentityConfig struct {
	GTIN        any `json:"gtin" yaml:"gtin"`
	Lot         any `json:"lot" yaml:"lot"`
	Serial      any `json:"serial" yaml:"serial"`
	ProductName any `json:"productName,omitempty" yaml:"productName,omitempty"`
	Description any `json:"description,omitempty" yaml:"description,omitempty"`
}

// DPPSnapshotConfig is the authored projection frozen on lock.
type DPPSnapshotConfig struct {
	Expr string `json:"expr" yaml:"expr"`
}

// DPPRecord is one issued Passport (org + stream + subject), with frozen snapshot.
type DPPRecord struct {
	Org         string `json:"org"`
	Stream      string `json:"stream"`
	SubjectID   string `json:"subjectId"`
	GTIN        string `json:"gtin"`
	Lot         string `json:"lot"`
	Serial      string `json:"serial"`
	ProductName string `json:"productName,omitempty"`
	Description string `json:"description,omitempty"`
	// Snapshot is what the Config projected. Downstream Configs read it; people read Facts.
	Snapshot map[string]any `json:"snapshot"`
	// Title is the author's heading for Facts, or empty.
	Title         string         `json:"title,omitempty"`
	Facts         []PassportFact `json:"facts,omitempty"`
	Files         []PassportFile `json:"files,omitempty"`
	UNTP          *DPPUNTPConfig `json:"untp,omitempty"`
	ConfigVersion string         `json:"configVersion,omitempty"`
	IssuedAt      string         `json:"issuedAt"`
	DigitalLink   string         `json:"digitalLink"`
	// Kind is the subject entity kind, so a stream's Passports can be listed per kind.
	Kind   string          `json:"kind,omitempty"`
	Inputs []PassportInput `json:"inputs,omitempty"`
	// Signed is the credential as Attesta signed it at issue, a compact JWS, or empty. It is only
	// ever served as it is. No JSON of the record holds it, so passportDigest leaves it out too.
	Signed string `json:"-"`
}

// PassportInput is a frozen edge to an upstream Passport, copied at issue so the
// chain survives later changes to the upstream Config or Domain.
type PassportInput struct {
	Field       string `json:"field,omitempty" bson:"field,omitempty"`
	Org         string `json:"org" bson:"org"`
	Stream      string `json:"stream" bson:"stream"`
	Kind        string `json:"kind" bson:"kind"`
	SubjectID   string `json:"subjectId" bson:"subjectId"`
	DigitalLink string `json:"digitalLink" bson:"digitalLink"`
	GTIN        string `json:"gtin" bson:"gtin"`
	Lot         string `json:"lot" bson:"lot"`
	Serial      string `json:"serial" bson:"serial"`
	ProductName string `json:"productName,omitempty" bson:"productName,omitempty"`
	IssuedAt    string `json:"issuedAt" bson:"issuedAt"`
	Digest      string `json:"digest" bson:"digest"`
	// SignedDigest is over the exact signed text of the upstream Passport, empty if it had none.
	SignedDigest string `json:"signedDigest,omitempty" bson:"signedDigest,omitempty"`
}

// ErrDPPExists is returned when create-once rejects a second lock for the same subject.
var ErrDPPExists = fmt.Errorf("org: passport already exists")

// ValidateDPPConfig ensures root passport is well-formed and that any
// onSubmit.passport opt-in has a root block.
func ValidateDPPConfig(cfg OrgConfig) error {
	optIn := orgConfigHasDPPOptIn(cfg)
	if cfg.DPP == nil {
		if optIn {
			return fmt.Errorf("org: onSubmit.passport requires root passport")
		}
		return nil
	}
	if err := validateDPPBlock(cfg.DPP); err != nil {
		return err
	}
	return nil
}

func validateDPPBlock(p *DPPConfig) error {
	if p == nil {
		return fmt.Errorf("org: passport block required")
	}
	if strings.TrimSpace(p.Subject.Entity) == "" {
		return fmt.Errorf("org: passport.subject.entity required")
	}
	if p.Identity.GTIN == nil {
		return fmt.Errorf("org: passport.identity.gtin required")
	}
	if p.Identity.Lot == nil {
		return fmt.Errorf("org: passport.identity.lot required")
	}
	if p.Identity.Serial == nil {
		return fmt.Errorf("org: passport.identity.serial required")
	}
	if strings.TrimSpace(p.Snapshot.Expr) == "" {
		return fmt.Errorf("org: passport.snapshot.expr required")
	}
	if err := validatePassportFiles(p.Files); err != nil {
		return err
	}
	return p.UNTP.validate()
}

func orgConfigHasDPPOptIn(cfg OrgConfig) bool {
	if cfg.Jobs.Values == nil {
		return false
	}
	for _, key := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[key])
		if !ok {
			continue
		}
		if tasksHavePassportOptIn(job.Tasks) {
			return true
		}
	}
	return false
}

func tasksHavePassportOptIn(tasks []TaskConfig) bool {
	for _, t := range tasks {
		if taskOnSubmitDPP(map[string]any(t)) {
			return true
		}
	}
	return false
}

// taskOnSubmitDPP is true when the leaf declares a thin onSubmit.passport hook.
func taskOnSubmitDPP(task map[string]any) bool {
	onSubmit, _ := task["onSubmit"].(map[string]any)
	if onSubmit == nil {
		return false
	}
	raw, ok := onSubmit["passport"]
	if !ok || raw == nil {
		return false
	}
	switch v := raw.(type) {
	case bool:
		return v
	case map[string]any:
		return true
	default:
		return true
	}
}

// freezeDPP evaluates the root passport block into the record to store. It reads and writes no
// store, so a Commit can refuse a Passport that does not evaluate before anything is written.
func freezeDPP(cfg OrgConfig, ev *exprDomain, subjectID string, bindings ExprBindings, issuedAt string, inputs []passportInputView) (DPPRecord, error) {
	if err := ValidateDPPConfig(cfg); err != nil {
		return DPPRecord{}, refuseExpr(err)
	}
	if cfg.DPP == nil {
		return DPPRecord{}, refuseExpr(errors.New("onSubmit.passport requires root passport"))
	}
	subjectID = strings.TrimSpace(subjectID)
	if subjectID == "" {
		return DPPRecord{}, refuseExpr(errors.New("passport subject id required"))
	}

	entity := strings.TrimSpace(cfg.DPP.Subject.Entity)
	if _, ok := ev.Kind(entity)[subjectID]; !ok {
		return DPPRecord{}, refuseExpr(fmt.Errorf("passport subject %s/%s not found in Domain", entity, subjectID))
	}

	evalBindings := mergeBindings(ev.bindings(subjectID, nil), bindings)
	evalBindings = mergeBindings(evalBindings, ExprBindings{"subjectId": subjectID, inputsBinding: inputsBag(inputs)})

	identity, err := evalDPPIdentity(cfg.DPP.Identity, evalBindings)
	if err != nil {
		return DPPRecord{}, refuseExpr(err)
	}
	if err := refusePassportIdentity(subjectID, identity); err != nil {
		return DPPRecord{}, err
	}
	snapshot, err := evalDPPSnapshot(cfg.DPP.Snapshot.Expr, evalBindings)
	if err != nil {
		return DPPRecord{}, refuseExpr(err)
	}

	stream := ""
	if cfg.Stream != nil {
		stream = cfg.Stream.Key
	}
	readable := passportFacts(cfg, snapshot)
	record := DPPRecord{
		Org:           strings.TrimSpace(cfg.Org),
		Stream:        strings.TrimSpace(stream),
		SubjectID:     subjectID,
		GTIN:          identity.gtin,
		Lot:           identity.lot,
		Serial:        identity.serial,
		ProductName:   identity.productName,
		Description:   identity.description,
		Snapshot:      snapshot,
		Title:         readable.Title,
		Facts:         readable.Facts,
		UNTP:          cfg.DPP.UNTP,
		ConfigVersion: strings.TrimSpace(cfg.Version),
		IssuedAt:      issuedAt,
		DigitalLink:   untp.URL(identity.gtin, identity.lot, identity.serial),
		Kind:          entity,
		Inputs:        frozenInputs(inputs),
	}
	record.logLeftOut(readable.LeftOut)
	return record, nil
}

func (r DPPRecord) logLeftOut(reasons []string) {
	for _, reason := range reasons {
		log.Printf("org: passport %s/%s %q: left out %q", r.Org, r.Stream, r.SubjectID, reason)
	}
}

func (r DPPRecord) link() HttpLinkItem {
	return HttpLinkItem{Label: "Digital Product Passport", URL: r.DigitalLink, Action: HttpActionLink}
}

type passportIdentityValues struct {
	gtin        string
	lot         string
	serial      string
	productName string
	description string
}

func evalDPPIdentity(id DPPIdentityConfig, bindings ExprBindings) (passportIdentityValues, error) {
	gtinRaw, err := evalDPPString(id.GTIN, "passport.identity.gtin", bindings)
	if err != nil {
		return passportIdentityValues{}, err
	}
	gtin, err := untp.NormalizeGTIN(gtinRaw)
	if err != nil {
		return passportIdentityValues{}, fmt.Errorf("passport.identity.gtin: %w", err)
	}
	lot, err := evalDPPString(id.Lot, "passport.identity.lot", bindings)
	if err != nil {
		return passportIdentityValues{}, err
	}
	serial, err := evalDPPString(id.Serial, "passport.identity.serial", bindings)
	if err != nil {
		return passportIdentityValues{}, err
	}
	out := passportIdentityValues{gtin: gtin, lot: lot, serial: serial}
	if id.ProductName != nil {
		name, err := evalDPPString(id.ProductName, "passport.identity.productName", bindings)
		if err != nil {
			return passportIdentityValues{}, err
		}
		out.productName = name
	}
	if id.Description != nil {
		desc, err := evalDPPString(id.Description, "passport.identity.description", bindings)
		if err != nil {
			return passportIdentityValues{}, err
		}
		out.description = desc
	}
	return out, nil
}

func evalDPPString(raw any, label string, bindings ExprBindings) (string, error) {
	got, err := evalScalar(raw, map[string]any{}, bindings)
	if err != nil {
		return "", fmt.Errorf("%s: %w", label, err)
	}
	if !got.Defined {
		return "", fmt.Errorf("%s must evaluate to a non-empty string", label)
	}
	s, ok := got.Value.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("%s must evaluate to a non-empty string", label)
	}
	return strings.TrimSpace(s), nil
}

// DPPSnapshotChromeID is the dataReport chrome id injected on Lock Load
// when onSubmit.passport is set — same passport.snapshot.expr as Commit freeze.
const DPPSnapshotChromeID = "passportSnapshot"

// passportSnapshot evaluates passport.snapshot.expr for one subject, the same projection Commit freezes.
func (e *exprDomain) passportSnapshot(expr, subjectID string, inputs []passportInputView) (map[string]any, error) {
	bindings := mergeBindings(e.passportBindings(subjectID), ExprBindings{inputsBinding: inputsBag(inputs)})
	return evalDPPSnapshot(expr, bindings)
}

// passportBindings are what every Passport expression sees before `$inputs`:
// the Lock preview has no transform aliases, so dpp.inputs reads only these and
// gathers the same Passports in the preview and at issue.
func (e *exprDomain) passportBindings(subjectID string) ExprBindings {
	return mergeBindings(e.bindings(subjectID, nil), ExprBindings{"subjectId": subjectID})
}

func evalDPPSnapshot(expr string, bindings ExprBindings) (map[string]any, error) {
	got, err := evaluateExpr(expr, map[string]any{}, bindings)
	if err != nil {
		return nil, fmt.Errorf("passport.snapshot.expr: %w", err)
	}
	m, ok := got.(map[string]any)
	if !ok || m == nil {
		return nil, fmt.Errorf("passport.snapshot.expr must evaluate to an object")
	}
	return cloneAnyMap(m), nil
}

func cloneAnyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func clonePassportRecord(in DPPRecord) DPPRecord {
	out := in
	out.Snapshot = cloneAnyMap(in.Snapshot)
	out.Facts = slices.Clone(in.Facts)
	out.Files = slices.Clone(in.Files)
	out.Inputs = slices.Clone(in.Inputs)
	return out
}
