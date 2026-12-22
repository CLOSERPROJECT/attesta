package org

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// FileAccess decides who may upload a file from a File field and who may open one (ADR-0027).
type FileAccess struct {
	Files      FileStore
	Domains    OpenDomainStore
	Configs    ConfigStore
	Authorizer Authorizer
	// MaxBytes is the largest file a File field takes; 0 refuses uploads.
	MaxBytes int64
	Now      func() time.Time
	// stallAfter replaces uploadStallAfter in tests.
	stallAfter time.Duration
}

func (a *FileAccess) clock() time.Time {
	if a.Now == nil {
		return time.Now().UTC()
	}
	return a.Now().UTC()
}

const filesPath = "/api/org/files"

// multipartOverhead is room for the part headers around a file of exactly the limit.
const multipartOverhead = 1 << 20

// uploadStallAfter ends an upload that sends nothing for this long, or clients that went silent
// would keep their connection and temporary file. A minute lets a phone change network or cross
// a spot without signal. There is no limit on the whole upload.
const uploadStallAfter = time.Minute

// fileRefusal is the error body of the upload endpoint. /app translates Code, so a code
// never changes meaning; Message is for people reading the API.
type fileRefusal struct {
	status  int
	Code    string `json:"code"`
	Message string `json:"message"`
	// MaxBytes comes with too-large only.
	MaxBytes int64 `json:"maxBytes,omitempty"`
}

func refuseFile(status int, code, message string) *fileRefusal {
	return &fileRefusal{status: status, Code: code, Message: message}
}

func badUpload(message string) *fileRefusal {
	return refuseFile(http.StatusBadRequest, "bad-request", message)
}

func uploadFailed() *fileRefusal {
	return refuseFile(http.StatusInternalServerError, "failed", "The file could not be stored.")
}

func uploadInterrupted() *fileRefusal {
	return refuseFile(http.StatusBadRequest, "interrupted", "The upload stopped before the end of the file.")
}

func (h *API) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeFileRefusal(w, refuseFile(http.StatusMethodNotAllowed, "method-not-allowed", "Send a file with POST."))
		return
	}
	a := cmp.Or(h.Files, &FileAccess{})
	r.Body = &movingBody{ReadCloser: r.Body, conn: http.NewResponseController(w), stallAfter: cmp.Or(a.stallAfter, uploadStallAfter)}
	// Up to about twice the limit the client gets its answer; past that, a closed connection.
	drain := func() { drainBody(r, 2*a.MaxBytes+multipartOverhead) }
	if h.Gate == nil || a.Files == nil || a.MaxBytes <= 0 {
		drain()
		writeFileRefusal(w, refuseFile(http.StatusInternalServerError, "not-configured", "File uploads are not configured."))
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		drain()
		return
	}
	upload, field, refusal := a.uploadTarget(r.Context(), op, r.URL.Query())
	if refusal == nil {
		upload, refusal = a.receiveFile(r, upload, field)
	}
	if refusal != nil {
		drain()
		writeFileRefusal(w, refusal)
		return
	}
	writeFileJSON(w, http.StatusCreated, upload.reference())
}

// movingBody fails once the client sends nothing for stallAfter.
type movingBody struct {
	io.ReadCloser
	conn       *http.ResponseController
	stallAfter time.Duration
	err        error
}

func (b *movingBody) Read(p []byte) (int, error) {
	// Draining the rest of a stalled body would wait for the same client again.
	if b.err != nil {
		return 0, b.err
	}
	// Only a ResponseWriter that is no connection, as in a test, has no deadline.
	_ = b.conn.SetReadDeadline(time.Now().Add(b.stallAfter))
	n, err := b.ReadCloser.Read(p)
	b.err = err
	if err == io.EOF {
		// The connection goes on without this body. After any other error the deadline stays, or
		// net/http would wait for the rest of the body before it closes the connection.
		_ = b.conn.SetReadDeadline(time.Time{})
	}
	return n, err
}

func writeFileRefusal(w http.ResponseWriter, refusal *fileRefusal) {
	writeFileJSON(w, refusal.status, refusal)
}

func writeFileJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
}

// uploadTarget makes every check that does not need the file.
func (a *FileAccess) uploadTarget(ctx context.Context, op OperatorIdentity, q url.Values) (Upload, fileField, *fileRefusal) {
	fail := func(r *fileRefusal) (Upload, fileField, *fileRefusal) { return Upload{}, fileField{}, r }
	org := strings.TrimSpace(op.Org)
	if org == "" {
		return fail(refuseFile(http.StatusForbidden, "forbidden", "An Organization is required."))
	}
	ref := TaskPathRef{JobID: strings.TrimSpace(q.Get("jobId")), TaskID: strings.TrimSpace(q.Get("taskId"))}
	fieldPath := strings.TrimSpace(q.Get("field"))
	scope, err := Scope{Org: org, Stream: q.Get("stream")}.Normalize()
	if err != nil || ref.JobID == "" || ref.TaskID == "" || fieldPath == "" {
		return fail(badUpload("stream, jobId, taskId and field are required."))
	}
	cfg, err := LoadActiveConfig(ctx, a.Configs, scope)
	if errors.Is(err, ErrNotFound) {
		return fail(refuseFile(http.StatusNotFound, "stream-not-found", "This stream does not exist."))
	}
	if err != nil {
		log.Printf("org: file upload: active config %s/%s: %v", scope.Org, scope.Stream, err)
		return fail(uploadFailed())
	}
	job, task, err := lookupLeafTask(cfg, ref)
	if err != nil {
		return fail(refuseFile(http.StatusNotFound, "task-not-found", "This Task does not exist."))
	}
	shape, err := taskFileShape(task)
	if err != nil {
		return fail(uploadFailed())
	}
	field, ok := shape.find(fieldPath)
	if !ok {
		return fail(refuseFile(http.StatusBadRequest, "unknown-field", "This Task has no such file field."))
	}
	jobInstanceID := NormalizeJobInstanceID(q.Get("jobInstanceId"))
	if refusal := a.uploadInstance(ctx, scope, cfg, job, ref, jobInstanceID, q.Get("instance")); refusal != nil {
		return fail(refusal)
	}
	allowed, err := a.Authorizer.AllowCommit(ctx, AuthorizeCommit{
		Operator:     op,
		Org:          scope.Org,
		Stream:       scope.Stream,
		TaskPath:     ref.String(),
		JobID:        ref.JobID,
		TaskID:       ref.TaskID,
		RolesAllowed: rolesAllowedForPath(cfg, ref),
		// Only the role counts here. Whether the Task may be completed now is decided at
		// Commit: it can become ready while the person is still filling in the form.
		SequenceOk:  true,
		ReadyWhenOk: true,
	})
	if err != nil {
		return fail(uploadFailed())
	}
	if !allowed {
		return fail(refuseFile(http.StatusForbidden, "forbidden", "Your role cannot complete this Task."))
	}
	return Upload{
		Org: scope.Org, Stream: scope.Stream, JobID: ref.JobID, JobInstanceID: jobInstanceID, TaskID: ref.TaskID,
		Field: field.Path, UserID: op.UserID, UploadedAt: a.clock(),
	}, field, nil
}

// uploadInstance holds an upload to the instance rules of handleCommit and Commit.
func (a *FileAccess) uploadInstance(ctx context.Context, scope Scope, cfg OrgConfig, job Job, ref TaskPathRef, jobInstanceID, instanceID string) *fileRefusal {
	if jobInstanceID == "" {
		if IsAnchorStartTask(cfg, ref.JobID, ref.TaskID) {
			return nil
		}
		if OrderedTaskIDs(job.Tasks)[0] != ref.TaskID {
			return badUpload("jobInstanceId is required: this Task does not start its Job.")
		}
	}
	instanceID = strings.TrimSpace(instanceID)
	if instanceID == "" {
		return badUpload("instance is required.")
	}
	domain, err := ReadStreamInstanceDomain(ctx, a.Domains, cfg, scope, instanceID)
	if errors.Is(err, ErrNotFound) {
		return refuseFile(http.StatusNotFound, "instance-not-found", "This instance does not exist.")
	}
	if err != nil {
		return uploadFailed()
	}
	if jobInstanceID == "" {
		jobInstanceID, ref.JobID = instanceID, cfg.Stream.Instance.Job
	}
	if !JobInstanceBelongsToStream(cfg, domain, ref.JobID, jobInstanceID, instanceID) {
		return refuseFile(http.StatusConflict, "wrong-instance", "This Task belongs to another instance.")
	}
	for _, inst := range domain.JobInstances {
		if inst.JobID == ref.JobID && inst.ID == jobInstanceID && !inst.Closing.Closed() {
			return nil
		}
	}
	return refuseFile(http.StatusConflict, "closed", "This work is already closed.")
}

func (a *FileAccess) receiveFile(r *http.Request, upload Upload, field fileField) (Upload, *fileRefusal) {
	tooLarge := refuseFile(http.StatusRequestEntityTooLarge, "too-large", "The file is too large.")
	tooLarge.MaxBytes = a.MaxBytes
	limit := a.MaxBytes + multipartOverhead
	if r.ContentLength > limit {
		return Upload{}, tooLarge
	}
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return Upload{}, badUpload("Send the file as multipart/form-data.")
	}
	parts := multipart.NewReader(io.LimitReader(r.Body, limit), params["boundary"])
	part, err := parts.NextPart()
	if err != nil {
		return Upload{}, uploadInterrupted()
	}
	if part.FileName() == "" {
		return Upload{}, badUpload("Send exactly one part, and make it a file.")
	}

	content := &readErrorKeeper{src: part}
	head := make([]byte, fileSniffBytes)
	n, err := io.ReadFull(content, head)
	if n == 0 {
		if err == io.EOF {
			return Upload{}, refuseFile(http.StatusBadRequest, "empty", "The file is empty.")
		}
		return Upload{}, uploadInterrupted()
	}
	head = head[:n]
	upload.Name = cleanFileName(part.FileName())
	upload.Type = detectFileType(head, upload.Name)
	if !field.accepts(upload.Type) {
		return Upload{}, refuseFile(http.StatusUnsupportedMediaType, "wrong-type", "This field does not accept this type of file.")
	}
	failed := func(err error) (Upload, *fileRefusal) {
		log.Printf("org: file upload: %v", err)
		return Upload{}, uploadFailed()
	}
	// The store saves only a few files at once (maxRunningSaves). It gets the file when all of it
	// is here, so that a slow line takes no place from the others.
	file, err := unnamedTempFile()
	if err != nil {
		return failed(err)
	}
	defer file.Close()
	size, err := io.Copy(file, io.LimitReader(io.MultiReader(bytes.NewReader(head), content), a.MaxBytes+1))
	switch {
	case size > a.MaxBytes:
		return Upload{}, tooLarge
	case content.err != nil:
		return Upload{}, uploadInterrupted()
	case err != nil:
		return failed(err)
	}
	if _, err := parts.NextPart(); err == nil {
		return Upload{}, badUpload("Send exactly one part, and make it a file.")
	} else if err != io.EOF {
		return Upload{}, uploadInterrupted()
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return failed(err)
	}
	upload, err = a.Files.Save(r.Context(), upload, file, a.MaxBytes)
	switch {
	case r.Context().Err() != nil:
		return Upload{}, uploadInterrupted()
	case err != nil:
		return failed(err)
	}
	return upload, nil
}

// unnamedTempFile has lost its name already, so the system frees it even after a crash.
func unnamedTempFile() (*os.File, error) {
	file, err := os.CreateTemp("", "attesta-upload-*")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(file.Name()); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// readErrorKeeper tells a broken request apart from a full disk.
type readErrorKeeper struct {
	src io.Reader
	err error
}

func (k *readErrorKeeper) Read(p []byte) (int, error) {
	n, err := k.src.Read(p)
	if err != nil && err != io.EOF {
		k.err = err
	}
	return n, err
}

// handleFileOpen answers 404 for every file the viewer may not open, so that an id never
// tells whether a file exists.
func (h *API) handleFileOpen(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	a := h.Files
	if h.Gate == nil || a == nil || a.Files == nil {
		http.Error(w, "org files not configured", http.StatusInternalServerError)
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	upload, err := a.shownFile(r.Context(), op.Org, q.Get("stream"), strings.TrimSpace(q.Get("instance")), id)
	if err != nil {
		writeFileOpenError(w, err)
		return
	}
	serveFile(w, r, a.Files, upload, "private, no-store")
}

func writeFileOpenError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}
	http.Error(w, "failed to open file", http.StatusInternalServerError)
}

// serveFile sends a file that the caller has decided the viewer may open. Who may open it
// also decides how long it may be cached, so cacheControl comes from the caller.
func serveFile(w http.ResponseWriter, r *http.Request, files FileStore, upload Upload, cacheControl string) {
	var content io.ReadCloser
	if r.Method != http.MethodHead {
		var err error
		if content, err = files.Open(r.Context(), upload.ID); err != nil {
			writeFileOpenError(w, err)
			return
		}
		defer content.Close()
	}
	for key, value := range fileHeaders(upload) {
		w.Header().Set(key, value)
	}
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Content-Length", strconv.FormatInt(upload.Size, 10))
	if content != nil {
		_, _ = io.Copy(w, content)
	}
}

// shownFile returns ErrNotFound unless the Org stream instance shows the file.
func (a *FileAccess) shownFile(ctx context.Context, org, stream, instanceID, id string) (Upload, error) {
	scope, err := Scope{Org: org, Stream: stream}.Normalize()
	if err != nil || instanceID == "" || !fileIDRE.MatchString(id) {
		return Upload{}, ErrNotFound
	}
	cfg, err := LoadActiveConfig(ctx, a.Configs, scope)
	if err != nil {
		return Upload{}, err
	}
	domain, err := ReadStreamInstanceDomain(ctx, a.Domains, cfg, scope, instanceID)
	if err != nil {
		return Upload{}, err
	}
	if !instanceShowsFile(cfg, domain, instanceID, id) {
		return Upload{}, ErrNotFound
	}
	upload, err := a.Files.Get(ctx, id)
	if err != nil {
		return Upload{}, err
	}
	if upload.scope() != scope {
		return Upload{}, ErrNotFound
	}
	return upload, nil
}

func instanceShowsFile(cfg OrgConfig, domain Domain, instanceID, id string) bool {
	members := resolveStreamMembers(cfg, configExprDomain(cfg, domain, time.Now()), instanceID)
	// A Job instance that closed with this instance stays its member, whatever the facts say now.
	closedWith := map[jobKey]bool{}
	for _, inst := range domain.JobInstances {
		if inst.Closing.Instance == instanceID {
			closedWith[inst.key()] = true
		}
	}
	for _, sub := range domain.Submissions {
		if !closedWith[jobKey{sub.JobID, sub.JobInstanceID}] && !members.has(sub.JobID, sub.JobInstanceID) {
			continue
		}
		if slices.Contains(sub.Files, id) {
			return true
		}
		for _, touch := range sub.EntitiesTouched {
			if holdsFile(domain.Entities[touch.Entity][touch.ID], id) {
				return true
			}
		}
	}
	return false
}

func holdsFile(v any, id string) bool {
	switch x := v.(type) {
	case map[string]any:
		if x[fileIDKey] == id {
			return true
		}
		for _, child := range x {
			if holdsFile(child, id) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, func(item any) bool { return holdsFile(item, id) })
	}
	return false
}
