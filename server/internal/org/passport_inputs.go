package org

import (
	"context"
	"errors"
	"fmt"
	"reflect"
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
		return DPPRecord{}, &CommitError{Kind: "prep", Message: "passport store not configured"}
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
// callback. min is left to Passport issue.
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
				var ce *CommitError
				if errors.As(err, &ce) {
					return err
				}
				return &CommitError{Kind: "input", Message: fmt.Sprintf("%s.%s: %v", touch.Entity, field, err)}
			}
		}
	}
	return nil
}

// inputValueError names the offending value, so an operator can tell which of
// several picked Passports was refused.
type inputValueError struct {
	link   string
	reason error
}

func (e inputValueError) Error() string { return fmt.Sprintf("%v (%s)", e.reason, e.link) }

func (e inputValueError) Unwrap() error { return e.reason }

func checkInputValue(ctx context.Context, in PassportInputSpec, value any, r *inputResolver) error {
	links, err := inputLinks(in, value)
	if err != nil {
		return err
	}
	if in.Max > 0 && len(links) > in.Max {
		return fmt.Errorf("holds %d Passports, more than max %d", len(links), in.Max)
	}
	seen := map[string]struct{}{}
	for _, link := range links {
		if err := canonicalPassportPath(link); err != nil {
			return inputValueError{link, err}
		}
		if _, dup := seen[link]; dup {
			return inputValueError{link, errors.New("listed twice")}
		}
		seen[link] = struct{}{}
		if _, refusal, err := r.admit(ctx, []PassportInputSpec{in}, link); err != nil {
			return err
		} else if refusal != nil {
			return inputValueError{link, refusal.err(in.From)}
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
