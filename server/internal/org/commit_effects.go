package org

import (
	"context"
	"errors"
	"log"
	"net/http"
)

// EffectCode names what a stored Commit could not do afterwards. The reason goes to the log.
type EffectCode string

const (
	EffectNextFormFailed EffectCode = "next-form-failed"
	EffectHTTPFailed     EffectCode = "http-failed"
	EffectLinksNotSaved  EffectCode = "links-not-saved"
)

type FailedEffect struct {
	Code EffectCode `json:"code"`
}

func (t taskCommit) effectFailed(code EffectCode, reason any) FailedEffect {
	log.Printf("org: commit %s/%s %s %s: stored, but %s: %v", t.scope.Org, t.scope.Stream, t.act.Ref, t.submissionID(), code, reason)
	return FailedEffect{Code: code}
}

// commitEffects owns what a Commit causes beside its Domain write. The Passport and the HTTP calls
// are two hooks of the Config and stay apart (ADR-0007, ADR-0010): the Passport is stored with the
// Domain or refuses the Commit, the HTTP calls run once it is stored and refuse nothing.
type commitEffects struct {
	passports    DPPStore
	files        FileStore
	http         HttpPort
	httpBindings ExprBindings
	links        LinkStore
	signer       Signer
	publicOrigin string
}

func (c *TaskCommitter) effects(scope Scope) commitEffects {
	return commitEffects{
		passports:    c.DPPs,
		files:        c.Files,
		http:         c.HttpPort,
		httpBindings: mergeBindings(c.SubmitBindings, SubmitBindingsForStream(c.PublicOrigin, scope.Stream)),
		links:        c.LinkStore,
		signer:       c.Signer,
		publicOrigin: c.PublicOrigin,
	}
}

// freezePassport is the Passport the Commit issues, read on the Domain about to be written, or nil
// when the Task issues none.
func (e commitEffects) freezePassport(ctx context.Context, t taskCommit, applied appliedCommit, inputs *inputResolver) (*DPPRecord, error) {
	if !taskOnSubmitDPP(t.task) {
		return nil, nil
	}
	if e.passports == nil {
		return nil, refuse(http.StatusBadRequest, CodeNotConfigured, "passport store not configured")
	}
	// storePassport refuses this too. Asked first, it is the reason given even when the Passport
	// could not be frozen again.
	if _, err := e.passports.Get(ctx, t.scope, applied.JobInstanceID); err == nil {
		return nil, refusePassportExists()
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	ev := t.on(applied.Domain)
	views, err := gatherPassportInputs(ctx, t.cfg, ev, applied.JobInstanceID, inputs, true)
	if err != nil {
		return nil, err
	}
	record, err := freezeDPP(t.cfg, ev, applied.JobInstanceID, applied.Bindings, t.submissionID(), views)
	if err != nil {
		return nil, err
	}
	// Read on the Domain about to be written, so a file of this very Commit counts.
	source := passportFileSource{files: e.files, cfg: t.cfg, ev: ev, job: jobKey{t.act.Ref.JobID, applied.JobInstanceID}, inputs: views}
	files, leftOut, err := source.named(ctx, record.Snapshot)
	if err != nil {
		return nil, err
	}
	record.logLeftOut(leftOut)
	record.Files = files
	// Last, because the signature is over all of the above.
	if record.Signed, err = signPassport(e.signer, e.publicOrigin, record); err != nil {
		return nil, err
	}
	return &record, nil
}

// storePassport runs in the transaction of the Domain write, and again on each retry of it.
func (e commitEffects) storePassport(ctx context.Context, passport *DPPRecord) error {
	if passport == nil {
		return nil
	}
	return e.passports.Create(ctx, *passport)
}

// run does what follows a stored Commit. Nothing here can refuse it any more.
func (e commitEffects) run(ctx context.Context, t taskCommit, applied appliedCommit, passport *DPPRecord) (links []HttpLinkItem, failed []FailedEffect) {
	if passport != nil {
		links = append(links, passport.link())
	}
	if declared := taskOnSubmitHTTP(t.task); e.http != nil && len(declared) > 0 {
		called := runSubmitHTTPEffects(ctx, e.http, declared, applied.Facts, mergeBindings(applied.Bindings, e.httpBindings), t.on(applied.Domain), applied.JobInstanceID, t.scope.Org)
		links = append(links, called.Links...)
		for _, reason := range called.Errors {
			failed = append(failed, t.effectFailed(EffectHTTPFailed, reason))
		}
	}
	if e.links != nil && len(links) > 0 {
		if err := e.links.Put(ctx, t.scope, applied.submissionAddress(), t.submissionID(), links); err != nil {
			failed = append(failed, t.effectFailed(EffectLinksNotSaved, err))
		}
	}
	return links, failed
}
