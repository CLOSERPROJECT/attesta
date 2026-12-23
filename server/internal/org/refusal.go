package org

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

// RefusalCode names why a Commit or an upload was refused. /app translates it, so a code never
// changes meaning.
type RefusalCode string

const (
	CodeBadRequest       RefusalCode = "bad-request"
	CodeRequestTooLarge  RefusalCode = "request-too-large"
	CodeMethodNotAllowed RefusalCode = "method-not-allowed"
	CodeNotConfigured    RefusalCode = "not-configured"
	CodeFailed           RefusalCode = "failed"
	CodeInterrupted      RefusalCode = "interrupted"

	CodeStreamNotFound   RefusalCode = "stream-not-found"
	CodeInstanceNotFound RefusalCode = "instance-not-found"
	CodeTaskNotFound     RefusalCode = "task-not-found"
	CodeUnknownField     RefusalCode = "unknown-field"

	CodeForbidden      RefusalCode = "forbidden"
	CodeRoleNotAllowed RefusalCode = "role-not-allowed"
	// CodeRoleChoiceNeeded lists in Roles those the person can send the Commit again with.
	CodeRoleChoiceNeeded RefusalCode = "role-choice-needed"
	CodeTaskDone         RefusalCode = "task-done"
	CodeJobNotStarted    RefusalCode = "job-not-started"
	CodeNotReady         RefusalCode = "not-ready"

	CodeClosed         RefusalCode = "closed"
	CodeWrongInstance  RefusalCode = "wrong-instance"
	CodeJobStartsOnce  RefusalCode = "job-starts-once"
	CodeDataChanged    RefusalCode = "data-changed"
	CodeAlreadyExists  RefusalCode = "already-exists"
	CodeRecordMissing  RefusalCode = "record-missing"
	CodePassportExists RefusalCode = "passport-exists"
	// CodePassportEmail: the identity of the Passport, which is public, holds an e-mail address.
	CodePassportEmail RefusalCode = "passport-email"
	// CodePassportDots: the lot or serial is "." or "..", an address no browser can open.
	CodePassportDots RefusalCode = "passport-dots"

	CodeConfigRule  RefusalCode = "config-rule"
	CodeConfigError RefusalCode = "config-error"

	// CodeSchema lists in Fields what the form would have said.
	CodeSchema          RefusalCode = "schema"
	CodeInvalidValue    RefusalCode = "invalid-value"
	CodeNothingToSubmit RefusalCode = "nothing-to-submit"
	CodeUnknownRow      RefusalCode = "unknown-row"
	CodeRowsMissing     RefusalCode = "rows-missing"
	// CodeReasonRequired: the outcome chosen closes the work, and Field, which says why, is blank.
	CodeReasonRequired RefusalCode = "reason-required"

	CodeTooLarge        RefusalCode = "too-large"
	CodeWrongType       RefusalCode = "wrong-type"
	CodeEmpty           RefusalCode = "empty"
	CodeFileRequired    RefusalCode = "file-required"
	CodeFileTooFew      RefusalCode = "file-too-few"
	CodeFileTooMany     RefusalCode = "file-too-many"
	CodeFileNotUploaded RefusalCode = "file-not-uploaded"
	CodeFileDuplicate   RefusalCode = "file-duplicate"
	CodeFileUnavailable RefusalCode = "file-unavailable"
	CodeFileExpired     RefusalCode = "file-expired"
	CodeFileNotAllowed  RefusalCode = "file-not-allowed"
	CodeFileTaken       RefusalCode = "file-taken"
	CodeTooManyUploads  RefusalCode = "too-many-uploads"

	CodeInputNotPassport RefusalCode = "input-not-passport"
	CodeInputNotFound    RefusalCode = "input-not-found"
	CodeInputWrongSource RefusalCode = "input-wrong-source"
	CodeInputDuplicate   RefusalCode = "input-duplicate"
	CodeInputTooFew      RefusalCode = "input-too-few"
	CodeInputTooMany     RefusalCode = "input-too-many"
	// CodeInputSignature: the Passport is signed, and its signature or what it says does not hold.
	CodeInputSignature RefusalCode = "input-signature"
)

// Refusal is the error body of Commit and upload. Message is English for people reading the
// API; a client translates Code and the details, and never matches on Message.
type Refusal struct {
	status  int
	Code    RefusalCode `json:"code"`
	Message string      `json:"message"`
	// Field is the property path, without list positions: those are in Row.
	Field []string `json:"field,omitempty"`
	Label string   `json:"label,omitempty"`
	// Row is the 1-based position in each list on the way to the value, outermost first.
	Row      []int    `json:"row,omitempty"`
	Min      int      `json:"min,omitempty"`
	Max      int      `json:"max,omitempty"`
	MaxBytes int64    `json:"maxBytes,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	// Detail is text written by the Config author, shown as it is.
	Detail string `json:"detail,omitempty"`
	// ID names the entity, row or Job instance concerned.
	ID string `json:"id,omitempty"`
	// Link is the refused Digital Link.
	Link string `json:"link,omitempty"`
	// Fields are the places where the value breaks the form's schema.
	Fields []SchemaError `json:"fields,omitempty"`
}

func (r *Refusal) Error() string {
	return "org: " + string(r.Code) + ": " + r.Message
}

func refuse(status int, code RefusalCode, message string) *Refusal {
	return &Refusal{status: status, Code: code, Message: message}
}

// refuseExpr tells a refusal the Config author wrote ($error) from an expression that broke.
// Only the first one's text reaches the person; the second one goes to the log.
func refuseExpr(err error) *Refusal {
	var rule configRuleError
	if errors.As(err, &rule) {
		r := refuse(http.StatusBadRequest, CodeConfigRule, rule.text)
		r.Detail = rule.text
		return r
	}
	log.Printf("org: commit: config: %v", err)
	return refuse(http.StatusBadRequest, CodeConfigError, "The Config of this stream could not process the data.")
}

func writeRefusal(w http.ResponseWriter, r *Refusal) {
	writeJSON(w, r.status, r)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
}

// writePlainRefusal serves the endpoints that share a helper with Commit and answer in text.
func writePlainRefusal(w http.ResponseWriter, r *Refusal) {
	http.Error(w, r.Message, r.status)
}
