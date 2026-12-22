package org

import "context"

// AuthorizeCommit carries compact attrs only (Cerbos check payload).
type AuthorizeCommit struct {
	Operator      OperatorIdentity
	Org           string
	Stream        string
	TaskPath      string
	JobID         string
	TaskID        string
	JobInstanceID string
	RolesAllowed  []string
	// Role is the one the person acts in: as named in the Commit, so it is not yet known to be
	// theirs, or found by the server. "" when no role of theirs matches.
	Role string
	// SequenceOk is !Done ∧ startsWhen evaluated in Go (compact boolean; no Domain dump).
	SequenceOk bool
	// ReadyWhenOk is Task readyWhen (JSONata) evaluated in Go → compact boolean attr.
	ReadyWhenOk bool
}

// AuthorizeUpload asks who may upload a file for a Task. It says nothing about whether the Task
// may be completed now, which a Commit decides: a Task can become ready while the person is still
// filling in the form (ADR-0027).
type AuthorizeUpload struct {
	Operator     OperatorIdentity
	Org          string
	Stream       string
	Task         TaskPathRef
	RolesAllowed []string
}

type Authorizer interface {
	AllowCommit(ctx context.Context, q AuthorizeCommit) (bool, error)
	AllowUpload(ctx context.Context, q AuthorizeUpload) (bool, error)
}

type AllowAllAuthorizer struct{}

func (AllowAllAuthorizer) AllowCommit(context.Context, AuthorizeCommit) (bool, error) {
	return true, nil
}

func (AllowAllAuthorizer) AllowUpload(context.Context, AuthorizeUpload) (bool, error) {
	return true, nil
}

// gatesAuthorizer allows what a person with the role could do now. A demo runs under it, or it
// would show work that the Config does not let anybody do.
type gatesAuthorizer struct{ AllowAllAuthorizer }

func (gatesAuthorizer) AllowCommit(_ context.Context, q AuthorizeCommit) (bool, error) {
	return q.SequenceOk && q.ReadyWhenOk, nil
}

type DenyAllAuthorizer struct{}

func (DenyAllAuthorizer) AllowCommit(context.Context, AuthorizeCommit) (bool, error) {
	return false, nil
}

func (DenyAllAuthorizer) AllowUpload(context.Context, AuthorizeUpload) (bool, error) {
	return false, nil
}
