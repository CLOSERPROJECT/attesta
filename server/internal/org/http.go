package org

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// OperatorIdentity is the verified session actor injected by the host.
type OperatorIdentity struct {
	UserID string
	// DisplayName is human-facing chrome ($operator.displayName); email when known.
	DisplayName string
	Org         string
	Roles       []string
	// RoleBlind is observer Act now / role-blind Worklist canStart. Site modes
	// (e.g. the admin stream page) set this; empty Roles alone does not.
	RoleBlind bool
}

// Gate authenticates the caller; on failure it writes the HTTP error and returns ok=false.
type Gate func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool)

// API serves Load, addressed Task form / recap, Commit, QR resolve, and artifact proxy over HTTP seams.
type API struct {
	DomainLoader  *DomainLoader
	TaskCommitter *TaskCommitter
	// Files backs /api/org/files; nil → route unavailable (500).
	Files *FileAccess
	Gate  Gate
	// DPPs backs GET /api/org/passports; nil → empty list (timeline stays independent).
	DPPs DPPStore
	// Artifacts fetches sidecar bytes with the shared secret; nil → artifact route unavailable.
	Artifacts *SidecarHttpPort
	// Changes feeds GET /api/org/events; nil → route unavailable (500).
	Changes DomainChangeFeed
	// EventsHeartbeat is the keepalive interval on /api/org/events (0 → 25s).
	EventsHeartbeat time.Duration
	// Locale names the viewer's locale for server-formatted numbers; nil means "",
	// which formats in the root locale.
	Locale func(*http.Request) string
}

func (h *API) locale(r *http.Request) string {
	if h.Locale == nil {
		return ""
	}
	return h.Locale(r)
}

// StreamPlayStart is the anchor Job's first Task (Play / mint.startingNew).
type StreamPlayStart struct {
	JobID  string `json:"jobId"`
	TaskID string `json:"taskId"`
}

// StreamListItem is one row of GET /api/org/streams.
type StreamListItem struct {
	Key   string           `json:"key"`
	Title string           `json:"title"`
	Play  *StreamPlayStart `json:"play,omitempty"`
}

func (h *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == "/api/org/domain":
		h.handleLoad(w, r)
	case path == "/api/org/task-form/numbering":
		h.handleTaskFormNumbering(w, r)
	case path == "/api/org/task-form":
		h.handleTaskForm(w, r)
	case path == "/api/org/task-recap":
		h.handleTaskRecap(w, r)
	case path == "/api/org/commit":
		h.handleCommit(w, r)
	case path == "/api/org/qr-resolve":
		h.handleQrResolve(w, r)
	case path == "/api/org/input-candidates":
		h.handleInputCandidates(w, r)
	case path == "/api/org/input-resolve":
		h.handleInputResolve(w, r)
	case path == "/api/org/streams":
		h.handleStreams(w, r)
	case path == "/api/org/timeline":
		h.handleTimeline(w, r)
	case path == "/api/org/passports":
		h.handlePassports(w, r)
	case path == "/api/org/events":
		h.handleEvents(w, r)
	case path == filesPath:
		h.handleFileUpload(w, r)
	case strings.HasPrefix(path, filesPath+"/"):
		h.handleFileOpen(w, r, strings.TrimPrefix(path, filesPath+"/"))
	case strings.HasPrefix(path, ArtifactProxyPathPrefix):
		h.handleArtifact(w, r, strings.TrimPrefix(path, ArtifactProxyPathPrefix))
	default:
		http.NotFound(w, r)
	}
}

func (h *API) handleTimeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Gate == nil || h.DomainLoader == nil {
		http.Error(w, "org timeline not configured", http.StatusInternalServerError)
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		return
	}
	orgID := strings.TrimSpace(op.Org)
	if orgID == "" {
		http.Error(w, "organization required", http.StatusForbidden)
		return
	}
	streamKey := strings.TrimSpace(r.URL.Query().Get("stream"))
	if streamKey == "" {
		http.Error(w, "stream required", http.StatusBadRequest)
		return
	}
	focus, focusErr := ResolveTimelineFocusWithPreview(
		r.URL.Query().Get("instance"),
		r.URL.Query().Get("preview"),
	)
	if focusErr != nil {
		http.Error(w, "instance required", http.StatusBadRequest)
		return
	}
	scope, cfg, ok := h.resolveStreamScope(w, r.Context(), orgID, streamKey, h.DomainLoader.Configs)
	if !ok {
		return
	}
	domain := EmptyDomain()
	var revision int64
	if instanceID, ok := focus.InstanceID(); ok {
		// Revision first, as in domainSnapshot: it must not be newer than the Domain.
		var revErr error
		if h.DomainLoader.Domains != nil {
			revision, revErr = h.DomainLoader.Domains.Revision(r.Context(), scope)
		}
		if revErr != nil {
			http.Error(w, "failed to load timeline", http.StatusInternalServerError)
			return
		}
		domain, ok = h.ensureStreamInstance(w, r.Context(), scope, cfg, instanceID)
		if !ok {
			return
		}
	} else if h.DomainLoader.Domains != nil {
		var domainErr error
		domain, revision, domainErr = domainSnapshot(r.Context(), h.DomainLoader.Domains, scope)
		if domainErr != nil {
			http.Error(w, "failed to load timeline", http.StatusInternalServerError)
			return
		}
	}

	view := BuildOrgTimelineView(cfg, domain, op, scope.Stream, focus)
	view.Revision = revision
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(view)
}

func (h *API) handlePassports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Gate == nil || h.DomainLoader == nil {
		http.Error(w, "org passports not configured", http.StatusInternalServerError)
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		return
	}
	orgID := strings.TrimSpace(op.Org)
	if orgID == "" {
		http.Error(w, "organization required", http.StatusForbidden)
		return
	}
	streamKey := strings.TrimSpace(r.URL.Query().Get("stream"))
	if streamKey == "" {
		http.Error(w, "stream required", http.StatusBadRequest)
		return
	}
	instanceID := strings.TrimSpace(r.URL.Query().Get("instance"))
	if instanceID == "" {
		http.Error(w, "instance required", http.StatusBadRequest)
		return
	}
	focus, focusErr := TimelineInstance(instanceID)
	if focusErr != nil {
		http.Error(w, "instance required", http.StatusBadRequest)
		return
	}
	scope, cfg, ok := h.resolveStreamScope(w, r.Context(), orgID, streamKey, h.DomainLoader.Configs)
	if !ok {
		return
	}
	domain, ok := h.ensureStreamInstance(w, r.Context(), scope, cfg, instanceID)
	if !ok {
		return
	}

	passports := []InstancePassportDTO{}
	if h.DPPs != nil {
		var collectErr error
		passports, collectErr = CollectInstancePassports(r.Context(), cfg, domain, focus, h.DPPs)
		if collectErr != nil {
			http.Error(w, "failed to load passports", http.StatusInternalServerError)
			return
		}
		if passports == nil {
			passports = []InstancePassportDTO{}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(InstancePassportsView{Passports: passports})
}

func (h *API) handleStreams(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Gate == nil || h.DomainLoader == nil || h.DomainLoader.Configs == nil {
		http.Error(w, "org streams not configured", http.StatusInternalServerError)
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		return
	}
	org := strings.TrimSpace(op.Org)
	if org == "" {
		http.Error(w, "organization required", http.StatusForbidden)
		return
	}
	keys, err := h.DomainLoader.Configs.ListStreams(r.Context(), org)
	if err != nil {
		http.Error(w, "failed to list streams", http.StatusInternalServerError)
		return
	}
	out := make([]StreamListItem, 0, len(keys))
	for _, key := range keys {
		scope := Scope{Org: org, Stream: key}
		cfg, err := LoadActiveConfig(r.Context(), h.DomainLoader.Configs, scope)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			log.Printf("org: list streams: active config %s/%s: %v", org, key, err)
			http.Error(w, "failed to list streams", http.StatusInternalServerError)
			return
		}
		if cfg.Stream == nil {
			continue
		}
		title := strings.TrimSpace(cfg.Stream.Title)
		if title == "" {
			title = key
		}
		item := StreamListItem{Key: key, Title: title}
		if play := streamPlayStart(cfg); play != nil {
			item.Play = play
		}
		out = append(out, item)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(out)
}

func (h *API) handleLoad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Gate == nil || h.DomainLoader == nil {
		http.Error(w, "org load not configured", http.StatusInternalServerError)
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		return
	}
	org := strings.TrimSpace(op.Org)
	if org == "" {
		http.Error(w, "organization required", http.StatusForbidden)
		return
	}
	scope, cfg, instanceID, ok := h.requireStreamAndInstance(w, r, org, h.DomainLoader.Configs, true)
	if !ok {
		return
	}

	result, err := h.DomainLoader.loadWithConfig(r.Context(), scope, op, cfg, instanceID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "active config not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to load domain", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(result); err != nil {
		return
	}
}

func (h *API) handleTaskForm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	op, scope, cfg, focus, jobID, taskID, jobInstanceID, ok := h.gateTaskForm(w, r)
	if !ok {
		return
	}
	var bundle *TaskFormBundle
	var err error
	if focus.IsBootPreview() {
		bundle, err = bootPreviewTaskBundle(cfg, op, jobID, taskID, h.locale(r))
	} else {
		instanceID, liveOK := h.resolveTaskFormLiveStream(w, r.Context(), scope, cfg, focus, jobID, taskID, jobInstanceID)
		if !liveOK {
			return
		}
		var mount taskFormMount
		mount, err = h.DomainLoader.prepareTaskFormMountWithConfig(
			r.Context(), scope, op, cfg, jobID, taskID, jobInstanceID, instanceID,
		)
		if err == nil {
			mount.Ref.Seed = parseSeedQuery(r.URL.Query())
			bundle, err = h.DomainLoader.buildTaskFormBundle(r.Context(), mount, h.locale(r))
		}
	}
	if err != nil {
		if errors.Is(err, ErrTaskBundleForbidden) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "active config not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to load task form", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(bundle)
}

// taskFormNumberingBody is POST /api/org/task-form/numbering — draft facts for a
// re-peek of `$next.<kind>` (ADR-0021: does not reserve).
type taskFormNumberingBody struct {
	Draft map[string]any `json:"draft"`
}

type taskFormNumberingResponse struct {
	// Wire: omit only when chrome has no `$next`; empty map still serializes (omitzero).
	Numbering map[string]int64 `json:"numbering,omitzero"`
}

func (h *API) handleTaskFormNumbering(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	op, scope, cfg, focus, jobID, taskID, jobInstanceID, ok := h.gateTaskForm(w, r)
	if !ok {
		return
	}
	body, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	var req taskFormNumberingBody
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
	}
	var numbering map[string]int64
	var err error
	if focus.IsBootPreview() {
		numbering, err = NumberingForTaskDraft(cfg, EmptyDomain(), jobID, taskID, req.Draft, plantDay(cfg, time.Now()))
	} else {
		instanceID, liveOK := h.resolveTaskFormLiveStream(w, r.Context(), scope, cfg, focus, jobID, taskID, jobInstanceID)
		if !liveOK {
			return
		}
		var mount taskFormMount
		mount, err = h.DomainLoader.prepareTaskFormMountWithConfig(
			r.Context(), scope, op, cfg, jobID, taskID, jobInstanceID, instanceID,
		)
		if err == nil {
			mount.Ref.Seed = parseSeedQuery(r.URL.Query())
			numbering, err = NumberingForTaskDraft(
				mount.Config, mount.Domain, mount.Ref.JobID, mount.Ref.TaskID, req.Draft, mount.Day,
			)
		}
	}
	if err != nil {
		if errors.Is(err, ErrTaskBundleForbidden) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "active config not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to peek numbering", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(taskFormNumberingResponse{Numbering: numbering})
}

// resolveTaskFormLiveStream resolves Play vs open-instance for live Task form
// routes (GET task-form and POST task-form/numbering). Boot preview skips this.
func (h *API) resolveTaskFormLiveStream(
	w http.ResponseWriter,
	ctx context.Context,
	scope Scope,
	cfg OrgConfig,
	focus TimelineFocus,
	jobID, taskID, jobInstanceID string,
) (streamInstanceID string, ok bool) {
	play := IsAnchorStartTask(cfg, jobID, taskID) && NormalizeJobInstanceID(jobInstanceID) == ""
	instanceID := ""
	if id, ok := focus.InstanceID(); ok {
		instanceID = id
	}
	if play {
		return "", true
	}
	if instanceID == "" {
		http.Error(w, "instance required", http.StatusBadRequest)
		return "", false
	}
	if _, ok := h.ensureStreamInstance(w, ctx, scope, cfg, instanceID); !ok {
		return "", false
	}
	return instanceID, true
}

// gateTaskForm authenticates and resolves stream/job/task query shared by GET
// task-form and POST task-form/numbering.
func (h *API) gateTaskForm(
	w http.ResponseWriter,
	r *http.Request,
) (OperatorIdentity, Scope, OrgConfig, TimelineFocus, string, string, string, bool) {
	if h.Gate == nil || h.DomainLoader == nil {
		http.Error(w, "org task-form not configured", http.StatusInternalServerError)
		return OperatorIdentity{}, Scope{}, OrgConfig{}, TimelineFocus{}, "", "", "", false
	}
	op, gated := h.Gate(w, r)
	if !gated {
		return OperatorIdentity{}, Scope{}, OrgConfig{}, TimelineFocus{}, "", "", "", false
	}
	org := strings.TrimSpace(op.Org)
	if org == "" {
		http.Error(w, "organization required", http.StatusForbidden)
		return OperatorIdentity{}, Scope{}, OrgConfig{}, TimelineFocus{}, "", "", "", false
	}
	q := r.URL.Query()
	jobID := strings.TrimSpace(q.Get("jobId"))
	taskID := strings.TrimSpace(q.Get("taskId"))
	jobInstanceID := q.Get("jobInstanceId")
	if jobID == "" || taskID == "" {
		http.Error(w, "jobId and taskId required", http.StatusBadRequest)
		return OperatorIdentity{}, Scope{}, OrgConfig{}, TimelineFocus{}, "", "", "", false
	}
	streamKey := strings.TrimSpace(q.Get("stream"))
	if streamKey == "" {
		http.Error(w, "stream required", http.StatusBadRequest)
		return OperatorIdentity{}, Scope{}, OrgConfig{}, TimelineFocus{}, "", "", "", false
	}
	scope, cfg, scoped := h.resolveStreamScope(w, r.Context(), org, streamKey, h.DomainLoader.Configs)
	if !scoped {
		return OperatorIdentity{}, Scope{}, OrgConfig{}, TimelineFocus{}, "", "", "", false
	}
	focus, focusErr := ResolveTimelineFocusWithPreview(q.Get("instance"), q.Get("preview"))
	if focusErr != nil {
		http.Error(w, "instance required", http.StatusBadRequest)
		return OperatorIdentity{}, Scope{}, OrgConfig{}, TimelineFocus{}, "", "", "", false
	}
	return op, scope, cfg, focus, jobID, taskID, jobInstanceID, true
}

func (h *API) handleTaskRecap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Gate == nil || h.DomainLoader == nil {
		http.Error(w, "org task-recap not configured", http.StatusInternalServerError)
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		return
	}
	org := strings.TrimSpace(op.Org)
	if org == "" {
		http.Error(w, "organization required", http.StatusForbidden)
		return
	}
	scope, cfg, instanceID, ok := h.requireStreamAndInstance(w, r, org, h.DomainLoader.Configs, true)
	if !ok {
		return
	}
	q := r.URL.Query()
	addr := SubmissionAddress{
		JobID:         strings.TrimSpace(q.Get("jobId")),
		JobInstanceID: strings.TrimSpace(q.Get("jobInstanceId")),
		TaskID:        strings.TrimSpace(q.Get("taskId")),
	}
	if addr.JobID == "" || addr.TaskID == "" || addr.JobInstanceID == "" {
		http.Error(w, "jobId, jobInstanceId, and taskId required", http.StatusBadRequest)
		return
	}
	page, ok := parseTaskRecapPage(q)
	if !ok {
		http.Error(w, "offset must be a non-negative integer", http.StatusBadRequest)
		return
	}

	list, err := h.DomainLoader.taskRecap(r.Context(), scope, cfg, instanceID, addr, page)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "task recap not found", http.StatusNotFound)
			return
		}
		if strings.Contains(err.Error(), "submission address required") {
			http.Error(w, "invalid submission address", http.StatusBadRequest)
			return
		}
		http.Error(w, "failed to load task recap", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(list)
}

// A stray limit is ignored: the page size is the server's.
func parseTaskRecapPage(q url.Values) (TaskRecapPage, bool) {
	page := TaskRecapPage{Scope: q.Get("scope")}
	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		offset, err := strconv.Atoi(rawOffset)
		if err != nil || offset < 0 {
			return TaskRecapPage{}, false
		}
		page.Offset = offset
	}
	return page, true
}

func (h *API) handleCommit(w http.ResponseWriter, r *http.Request) {
	op, org, body, ok := h.preparePOSTAuth(w, r, "org commit not configured", h.TaskCommitter != nil, writeRefusal)
	if !ok {
		return
	}

	var req CommitRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRefusal(w, refuse(http.StatusBadRequest, CodeBadRequest, "invalid json"))
		return
	}

	streamKey := strings.TrimSpace(r.URL.Query().Get("stream"))
	if streamKey == "" {
		writeRefusal(w, refuse(http.StatusBadRequest, CodeBadRequest, "stream required"))
		return
	}
	scope, cfg, refusal := streamScope(r.Context(), org, streamKey, h.TaskCommitter.Configs)
	if refusal != nil {
		writeRefusal(w, refusal)
		return
	}
	ref, err := ParseTaskPath(strings.TrimSpace(req.TaskPath))
	play := err == nil && req.mintKind() == MintKindStartingNew && IsAnchorStartTask(cfg, ref.JobID, ref.TaskID)
	instanceID := strings.TrimSpace(r.URL.Query().Get("instance"))
	if !play {
		if instanceID == "" {
			writeRefusal(w, refuse(http.StatusBadRequest, CodeBadRequest, "instance required"))
			return
		}
		if _, refusal := h.streamInstance(r.Context(), scope, cfg, instanceID); refusal != nil {
			writeRefusal(w, refusal)
			return
		}
	}
	req.StreamInstanceID = instanceID
	req.Locale = h.locale(r)

	result, err := h.TaskCommitter.commitUnder(r.Context(), scope, cfg, op, req)
	if err != nil {
		writeCommitError(w, err)
		return
	}
	writeCommitResult(w, result)
}

type qrResolveRequest struct {
	Raw string `json:"raw"`
}

func (h *API) handleQrResolve(w http.ResponseWriter, r *http.Request) {
	op, org, body, ok := h.preparePOSTAuth(w, r, "org qr-resolve not configured", h.DomainLoader != nil, writePlainRefusal)
	if !ok {
		return
	}
	var req qrResolveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	streamKey := strings.TrimSpace(r.URL.Query().Get("stream"))
	if streamKey == "" {
		http.Error(w, "stream required", http.StatusBadRequest)
		return
	}
	scope, cfg, ok := h.resolveStreamScope(w, r.Context(), org, streamKey, h.DomainLoader.Configs)
	if !ok {
		return
	}
	instanceID := strings.TrimSpace(r.URL.Query().Get("instance"))
	if instanceID != "" {
		if _, ok := h.ensureStreamInstance(w, r.Context(), scope, cfg, instanceID); !ok {
			return
		}
	}

	loaded, err := h.DomainLoader.loadWithConfig(r.Context(), scope, op, cfg, "")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "active config not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to resolve qr", http.StatusInternalServerError)
		return
	}
	result := ResolveQR(loaded.Config, loaded.Domain, op, req.Raw)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if result.Error != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
	} else {
		w.WriteHeader(http.StatusOK)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(result)
}

// preparePOSTAuth gates a POST, requires org, and reads the body.
// depOK is the route-specific dependency (TaskCommitter or DomainLoader); Gate is always required.
func (h *API) preparePOSTAuth(
	w http.ResponseWriter,
	r *http.Request,
	notConfigured string,
	depOK bool,
	answer func(http.ResponseWriter, *Refusal),
) (op OperatorIdentity, org string, body []byte, ok bool) {
	if r.Method != http.MethodPost {
		answer(w, refuse(http.StatusMethodNotAllowed, CodeMethodNotAllowed, "method not allowed"))
		return
	}
	if h.Gate == nil || !depOK {
		answer(w, refuse(http.StatusInternalServerError, CodeNotConfigured, notConfigured))
		return
	}
	op, gated := h.Gate(w, r)
	if !gated {
		return
	}
	org = strings.TrimSpace(op.Org)
	if org == "" {
		answer(w, refuse(http.StatusForbidden, CodeForbidden, "organization required"))
		return
	}
	body, refusal := jsonBody(w, r)
	if refusal != nil {
		answer(w, refusal)
		return
	}
	return op, org, body, true
}

func writeCommitResult(w http.ResponseWriter, result CommitResult) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(result)
}

func (h *API) handleArtifact(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Gate == nil {
		http.Error(w, "org artifacts not configured", http.StatusInternalServerError)
		return
	}
	op, ok := h.Gate(w, r)
	if !ok {
		return
	}
	org := strings.TrimSpace(op.Org)
	if org == "" {
		http.Error(w, "organization required", http.StatusForbidden)
		return
	}
	id = strings.TrimSpace(id)
	if !validArtifactID(id) {
		http.NotFound(w, r)
		return
	}
	if h.Artifacts == nil {
		http.Error(w, "org-http not configured", http.StatusServiceUnavailable)
		return
	}

	art, err := h.Artifacts.FetchArtifact(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "invalid artifact") {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to fetch artifact", http.StatusBadGateway)
		return
	}
	// Fail closed: artifact must be bound to this session's org at create time.
	if art.OrgID == "" || art.OrgID != org {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if art.ContentType != "" {
		w.Header().Set("Content-Type", art.ContentType)
	}
	if art.Disposition != "" {
		w.Header().Set("Content-Disposition", art.Disposition)
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(art.Body)
}

func (h *API) requireStreamAndInstance(
	w http.ResponseWriter,
	r *http.Request,
	org string,
	configs ConfigStore,
	requireInstance bool,
) (Scope, OrgConfig, string, bool) {
	streamKey := strings.TrimSpace(r.URL.Query().Get("stream"))
	instanceID := strings.TrimSpace(r.URL.Query().Get("instance"))
	if streamKey == "" || (requireInstance && instanceID == "") {
		http.Error(w, "stream and instance required", http.StatusBadRequest)
		return Scope{}, OrgConfig{}, "", false
	}
	scope, cfg, ok := h.resolveStreamScope(w, r.Context(), org, streamKey, configs)
	if !ok {
		return Scope{}, OrgConfig{}, "", false
	}
	if requireInstance {
		if _, ok := h.ensureStreamInstance(w, r.Context(), scope, cfg, instanceID); !ok {
			return Scope{}, OrgConfig{}, "", false
		}
	}
	return scope, cfg, instanceID, true
}

func (h *API) resolveStreamScope(
	w http.ResponseWriter,
	ctx context.Context,
	org, streamKey string,
	configs ConfigStore,
) (Scope, OrgConfig, bool) {
	scope, cfg, refusal := streamScope(ctx, org, streamKey, configs)
	if refusal != nil {
		writePlainRefusal(w, refusal)
		return Scope{}, OrgConfig{}, false
	}
	return scope, cfg, true
}

func streamScope(ctx context.Context, org, streamKey string, configs ConfigStore) (Scope, OrgConfig, *Refusal) {
	fail := func(status int, code RefusalCode, message string) (Scope, OrgConfig, *Refusal) {
		return Scope{}, OrgConfig{}, refuse(status, code, message)
	}
	if configs == nil {
		return fail(http.StatusInternalServerError, CodeNotConfigured, "org config store required")
	}
	scope, err := Scope{Org: org, Stream: streamKey}.Normalize()
	if err != nil {
		return fail(http.StatusBadRequest, CodeBadRequest, "stream required")
	}
	cfg, err := LoadActiveConfig(ctx, configs, scope)
	if errors.Is(err, ErrNotFound) {
		return fail(http.StatusNotFound, CodeStreamNotFound, "stream not found")
	}
	if err != nil {
		log.Printf("org: active config %s/%s: %v", scope.Org, scope.Stream, err)
		return fail(http.StatusInternalServerError, CodeFailed, "failed to resolve stream")
	}
	return scope, cfg, nil
}

func streamPlayStart(cfg OrgConfig) *StreamPlayStart {
	if cfg.Stream == nil {
		return nil
	}
	jobID := strings.TrimSpace(cfg.Stream.Instance.Job)
	if jobID == "" {
		return nil
	}
	jobVal, ok := cfg.Jobs.Get(jobID)
	if !ok {
		return nil
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return nil
	}
	ordered := OrderedTaskIDs(job.Tasks)
	if len(ordered) == 0 {
		return nil
	}
	return &StreamPlayStart{JobID: jobID, TaskID: ordered[0]}
}

// ensureStreamInstance answers 404 unless the instance exists, and returns the
// Domain it read for that instance (ReadStreamInstanceDomain).
func (h *API) ensureStreamInstance(
	w http.ResponseWriter,
	ctx context.Context,
	scope Scope,
	cfg OrgConfig,
	instanceID string,
) (Domain, bool) {
	domain, refusal := h.streamInstance(ctx, scope, cfg, instanceID)
	if refusal != nil {
		writePlainRefusal(w, refusal)
		return Domain{}, false
	}
	return domain, true
}

func (h *API) streamInstance(ctx context.Context, scope Scope, cfg OrgConfig, instanceID string) (Domain, *Refusal) {
	if h.DomainLoader == nil || h.DomainLoader.Domains == nil {
		return Domain{}, refuse(http.StatusInternalServerError, CodeNotConfigured, "org domain store required")
	}
	domain, err := ReadStreamInstanceDomain(ctx, h.DomainLoader.Domains, cfg, scope, instanceID)
	if errors.Is(err, ErrNotFound) {
		return Domain{}, refuse(http.StatusNotFound, CodeInstanceNotFound, "instance not found")
	}
	if err != nil {
		log.Printf("org: stream instance %s/%s %q: %v", scope.Org, scope.Stream, instanceID, err)
		return Domain{}, refuse(http.StatusInternalServerError, CodeFailed, "failed to resolve instance")
	}
	return domain, nil
}

func writeCommitError(w http.ResponseWriter, err error) {
	var refusal *Refusal
	switch {
	case errors.As(err, &refusal):
	case errors.Is(err, ErrNotFound):
		refusal = refuse(http.StatusNotFound, CodeStreamNotFound, "active config not found")
	default:
		log.Printf("org: commit: %v", err)
		refusal = refuse(http.StatusInternalServerError, CodeFailed, "failed to commit")
	}
	writeRefusal(w, refusal)
}

// parseSeedQuery collects ?seed.<field>= values for ProjectionSeedID
// (provisional form projection scope; distinct from Commit jobInstanceId).
func parseSeedQuery(q url.Values) map[string]string {
	var out map[string]string
	for key, vals := range q {
		if !strings.HasPrefix(key, "seed.") || len(vals) == 0 {
			continue
		}
		field := strings.TrimSpace(strings.TrimPrefix(key, "seed."))
		if !simpleSeedField(field) {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[field] = vals[0]
	}
	return out
}
