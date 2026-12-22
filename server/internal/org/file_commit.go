package org

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// uploadUsableFor is shorter than uploadKeptFor by more than any Commit takes, so the
// clean-up never deletes a file that a running Commit has just accepted.
const (
	uploadUsableFor = 3 * 24 * time.Hour
	uploadKeptFor   = 4 * 24 * time.Hour
	// uploadRecentFor spares a new upload from reading everything its person ever sent. A
	// day after uploadKeptFor the clean-up has deleted what no Submission took.
	uploadRecentFor = uploadKeptFor + 24*time.Hour
)

// maxUnusedUploads is how many uploads that no Submission took one person can have.
const maxUnusedUploads = 100

// takeFiles checks every file value of a Commit against its File field and replaces it with
// what the server knows about the upload. It returns a new value and the ids it holds. Whether
// another Submission took one of them already is decided by the Domain write (ErrFileTaken).
func (c *TaskCommitter) takeFiles(ctx context.Context, scope Scope, op OperatorIdentity, ref TaskPathRef, jobInstanceID string, task, value map[string]any, now time.Time) (map[string]any, []string, error) {
	shape, err := taskFileShape(task)
	if err != nil {
		return nil, nil, refuseExpr(err)
	}
	t := &fileTaker{
		ctx: ctx, files: c.Files, maxBytes: c.MaxFileBytes, now: now,
		want: Upload{Org: scope.Org, Stream: scope.Stream, JobID: ref.JobID, JobInstanceID: jobInstanceID, TaskID: ref.TaskID, UserID: op.UserID},
	}
	value, err = t.object(shape, value, "", nil)
	if err != nil {
		return nil, nil, err
	}
	return value, t.taken, nil
}

type fileTaker struct {
	ctx      context.Context
	files    FileStore
	maxBytes int64
	now      time.Time
	want     Upload
	taken    []string
}

func refuseValue(code RefusalCode, where, problem string) *Refusal {
	return refuse(http.StatusBadRequest, code, where+": "+problem)
}

func refuseField(code RefusalCode, field fileField, rows []int, problem string) *Refusal {
	r := refuseValue(code, fieldLabel(field, rows), problem)
	r.Field, r.Label, r.Row = propertyPath(field.Path), field.Title, rows
	return r
}

func refuseShape(at string, rows []int, problem string) *Refusal {
	r := refuseValue(CodeInvalidValue, at, problem)
	r.Field, r.Row = propertyPath(at), rows
	return r
}

func propertyPath(at string) []string {
	return strings.Split(strings.ReplaceAll(at, "[]", ""), ".")
}

// rows are the 1-based list positions on the way to a value.
func (t *fileTaker) object(shape *fileShape, value map[string]any, at string, rows []int) (map[string]any, error) {
	if _, forged := value[fileIDKey]; forged {
		return nil, refuseReference(at)
	}
	for _, name := range sortedKeys(value) {
		if shape.props[name] == nil {
			if err := checkNoReferences(value[name], joinPath(at, name)); err != nil {
				return nil, err
			}
		}
	}
	out := cloneFacts(value)
	for _, name := range sortedKeys(shape.props) {
		child, sent := shape.props[name], value[name]
		if list, isList := sent.([]any); isList && len(list) == 0 && child.required && child.field != nil {
			sent = nil
		}
		if sent != nil {
			taken, err := t.value(child, sent, joinPath(at, name), rows)
			if err != nil {
				return nil, err
			}
			out[name] = taken
			continue
		}
		delete(out, name)
		if !child.required || child.items != nil {
			continue
		}
		if child.field != nil {
			return nil, refuseField(CodeFileRequired, *child.field, rows, "a file is required.")
		}
		// A required object left out must still answer for the required files inside it.
		if _, err := t.object(child, nil, joinPath(at, name), rows); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (t *fileTaker) value(shape *fileShape, raw any, at string, rows []int) (any, error) {
	switch {
	case shape.field != nil && !shape.field.Many:
		return t.take(*shape.field, raw, rows)
	case shape.field != nil:
		return t.takeMany(*shape.field, raw, rows)
	case shape.items != nil:
		list, ok := raw.([]any)
		if !ok {
			return nil, refuseShape(at, rows, "must be a list.")
		}
		out := make([]any, len(list))
		for i, item := range list {
			row, ok := item.(map[string]any)
			if !ok {
				return nil, refuseShape(at, rows, "every row must be an object.")
			}
			taken, err := t.object(shape.items, row, at+"[]", append(slices.Clone(rows), i+1))
			if err != nil {
				return nil, err
			}
			out[i] = taken
		}
		return out, nil
	}
	nested, ok := raw.(map[string]any)
	if !ok {
		return nil, refuseShape(at, rows, "must be an object.")
	}
	return t.object(shape, nested, at, rows)
}

func (t *fileTaker) takeMany(field fileField, raw any, rows []int) (any, error) {
	list, ok := raw.([]any)
	if !ok {
		return nil, refuseField(CodeInvalidValue, field, rows, "must be a list of files.")
	}
	if len(list) < field.Min {
		r := refuseField(CodeFileTooFew, field, rows, fmt.Sprintf("too few files, at least %d needed.", field.Min))
		r.Min = field.Min
		return nil, r
	}
	if field.Max > 0 && len(list) > field.Max {
		r := refuseField(CodeFileTooMany, field, rows, fmt.Sprintf("too many files, at most %d allowed.", field.Max))
		r.Max = field.Max
		return nil, r
	}
	out := make([]any, len(list))
	for i, item := range list {
		taken, err := t.take(field, item, rows)
		if err != nil {
			return nil, err
		}
		out[i] = taken
	}
	return out, nil
}

func (t *fileTaker) take(field fileField, raw any, rows []int) (any, error) {
	sent, _ := raw.(map[string]any)
	id, _ := sent[fileIDKey].(string)
	if id == "" {
		return nil, refuseField(CodeFileNotUploaded, field, rows, "this is not an uploaded file.")
	}
	if t.files == nil {
		return nil, fmt.Errorf("org: Task %s/%s was sent a file, but no file store is configured", t.want.JobID, t.want.TaskID)
	}
	if slices.Contains(t.taken, id) {
		return nil, refuseField(CodeFileDuplicate, field, rows, "the same file is in the form twice.")
	}
	// One answer for a missing file and for someone else's: an id must not tell which exist.
	unavailable := refuseField(CodeFileUnavailable, field, rows, "this file is no longer available. Upload it again.")
	if !fileIDRE.MatchString(id) {
		return nil, unavailable
	}
	u, err := t.files.Get(t.ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, unavailable
	}
	if err != nil {
		return nil, fmt.Errorf("org: read upload: %w", err)
	}
	madeFor := Upload{Org: u.Org, Stream: u.Stream, JobID: u.JobID, JobInstanceID: u.JobInstanceID, TaskID: u.TaskID, UserID: u.UserID}
	if madeFor != t.want || u.Field != field.Path {
		return nil, unavailable
	}
	switch {
	case t.now.Sub(u.UploadedAt) > uploadUsableFor:
		return nil, refuseField(CodeFileExpired, field, rows, "this file was uploaded more than 3 days ago. Upload it again.")
	case t.maxBytes > 0 && u.Size > t.maxBytes:
		r := refuseField(CodeTooLarge, field, rows, "this file is too large.")
		r.MaxBytes = t.maxBytes
		return nil, r
	case !field.accepts(u.Type):
		return nil, refuseField(CodeWrongType, field, rows, "this type of file is not accepted.")
	}
	t.taken = append(t.taken, id)
	return u.reference(), nil
}

// checkNoReferences fails on a file reference where no File field is declared: it would show a
// file that nobody checked.
func checkNoReferences(v any, at string) error {
	switch x := v.(type) {
	case map[string]any:
		if _, forged := x[fileIDKey]; forged {
			return refuseReference(at)
		}
		for _, key := range sortedKeys(x) {
			if err := checkNoReferences(x[key], joinPath(at, key)); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range x {
			if err := checkNoReferences(item, at+"[]"); err != nil {
				return err
			}
		}
	}
	return nil
}

func refuseReference(at string) error {
	if at == "" {
		at = "form"
	}
	r := refuseValue(CodeFileNotAllowed, at, "a file can only be sent in a file field.")
	r.Field = propertyPath(at)
	return r
}

func joinPath(at, name string) string {
	if at == "" {
		return name
	}
	return at + "." + name
}

func fieldLabel(f fileField, rows []int) string {
	if len(rows) == 0 {
		return f.Title
	}
	at := make([]string, len(rows))
	for i, n := range rows {
		at[i] = strconv.Itoa(n)
	}
	return f.Title + " (row " + strings.Join(at, ".") + ")"
}
