package org

import (
	"context"
	"errors"
	"net/http"
)

// commitEffects owns what a Commit causes beside its Domain write. The Passport and the HTTP calls
// are two hooks of the Config and stay apart (ADR-0007, ADR-0010); both only add links.
type commitEffects struct {
	passports    DPPStore
	http         HttpPort
	httpBindings ExprBindings
	links        LinkStore
}

type effectsOutcome struct {
	links      []HttpLinkItem
	httpErrors []string
}

func (c *TaskCommitter) effects(scope Scope) commitEffects {
	return commitEffects{
		passports:    c.DPPs,
		http:         c.HttpPort,
		httpBindings: mergeBindings(c.SubmitBindings, SubmitBindingsForStream(c.PublicOrigin, scope.Stream)),
		links:        c.LinkStore,
	}
}

// check refuses, before the Domain write, a Commit whose Passport could not be issued.
func (e commitEffects) check(ctx context.Context, t taskCommit, applied *appliedCommit, inputs *inputResolver) error {
	if !taskOnSubmitDPP(t.task) {
		return nil
	}
	if e.passports == nil {
		return refuse(http.StatusBadRequest, CodeNotConfigured, "passport store not configured")
	}
	if _, err := e.passports.Get(ctx, t.scope, applied.JobInstanceID); err == nil {
		return refusePassportExists()
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	var err error
	applied.PassportInputs, err = gatherPassportInputs(ctx, t.cfg, t.on(applied.Domain), applied.JobInstanceID, inputs, true)
	return err
}

func (e commitEffects) run(ctx context.Context, t taskCommit, applied appliedCommit) (effectsOutcome, error) {
	var out effectsOutcome
	if taskOnSubmitDPP(t.task) {
		issued, err := issueDPP(ctx, e.passports, t.cfg, t.on(applied.Domain), applied.JobInstanceID, applied.Bindings, t.submissionID(), applied.PassportInputs)
		if err != nil {
			return effectsOutcome{}, err
		}
		out.links = issued.Links
	}
	if declared := taskOnSubmitHTTP(t.task); e.http != nil && len(declared) > 0 {
		called := runSubmitHTTPEffects(ctx, e.http, declared, applied.Facts, mergeBindings(applied.Bindings, e.httpBindings), t.on(applied.Domain), applied.JobInstanceID, t.scope.Org)
		out.links = append(out.links, called.Links...)
		out.httpErrors = called.Errors
	}
	if e.links != nil && len(out.links) > 0 {
		// Side record only: a store error never fails the Commit.
		_ = e.links.Put(ctx, t.scope, applied.submissionAddress(), t.submissionID(), out.links)
	}
	return out, nil
}
