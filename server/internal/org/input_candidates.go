package org

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// PassportCandidate is one issued Passport offered to a Passport input picker.
type PassportCandidate struct {
	DigitalLink string `json:"digitalLink"`
	Org         string `json:"org"`
	Stream      string `json:"stream"`
	Kind        string `json:"kind"`
	SubjectID   string `json:"subjectId"`
	Lot         string `json:"lot"`
	Serial      string `json:"serial"`
	ProductName string `json:"productName,omitempty"`
	IssuedAt    string `json:"issuedAt"`
	// UsedIn counts the Passports that already name this one as an input. Absent
	// unless the viewer's Org issued this Passport: consumer counts are "Used in",
	// which ADR-0025 keeps to the issuing Org.
	UsedIn *int `json:"usedIn,omitempty"`
}

type inputCandidatePage struct {
	Items []PassportCandidate `json:"items"`
	Next  string              `json:"next,omitempty"`
}

type inputResolveRequest struct {
	Stream string `json:"stream"`
	Kind   string `json:"kind"`
	Field  string `json:"field"`
	Raw    string `json:"raw"`
}

// Codes of a refused scan or paste; the picker shows the message and keeps the
// current selection.
const (
	inputErrNotAPassport = "not-a-passport"
	inputErrNotFound     = "not-found"
	inputErrWrongSource  = "wrong-source"
)

type inputResolveResult struct {
	Candidate *PassportCandidate `json:"candidate,omitempty"`
	Error     *inputResolveError `json:"error,omitempty"`
}

type inputResolveError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// declaredInput finds the input a picker belongs to in the caller's own Active
// Config, so only sources that Config declares can ever be listed.
func (h *API) declaredInput(w http.ResponseWriter, ctx context.Context, org, stream, kind, field string) (PassportInputSpec, bool) {
	if stream == "" || kind == "" || field == "" {
		http.Error(w, "stream, kind and field required", http.StatusBadRequest)
		return PassportInputSpec{}, false
	}
	_, cfg, ok := h.resolveStreamScope(w, ctx, org, stream, h.DomainLoader.Configs)
	if !ok {
		return PassportInputSpec{}, false
	}
	in, declared := cfg.Domain.Entities[kind].Inputs[field]
	if !declared {
		http.Error(w, "undeclared passport input", http.StatusBadRequest)
		return PassportInputSpec{}, false
	}
	return in, true
}

func (h *API) candidateOf(ctx context.Context, viewerOrg string, rec DPPRecord) (PassportCandidate, error) {
	c := PassportCandidate{
		DigitalLink: rec.DigitalLink, Org: rec.Org, Stream: rec.Stream, Kind: rec.Kind,
		SubjectID: rec.SubjectID, Lot: rec.Lot, Serial: rec.Serial,
		ProductName: rec.ProductName, IssuedAt: rec.IssuedAt,
	}
	if rec.Org != viewerOrg {
		return c, nil
	}
	n, err := h.DPPs.CountConsumers(ctx, PassportKey{Org: rec.Org, Stream: rec.Stream, SubjectID: rec.SubjectID})
	if err != nil {
		return PassportCandidate{}, err
	}
	c.UsedIn = &n
	return c, nil
}

// handleInputCandidates is GET /api/org/input-candidates?stream&kind&field&q&cursor&limit.
func (h *API) handleInputCandidates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Gate == nil || h.DomainLoader == nil || h.DPPs == nil {
		http.Error(w, "org input candidates not configured", http.StatusInternalServerError)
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
	q := r.URL.Query()
	in, ok := h.declaredInput(w, r.Context(), org, strings.TrimSpace(q.Get("stream")), strings.TrimSpace(q.Get("kind")), strings.TrimSpace(q.Get("field")))
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := h.DPPs.List(r.Context(), PassportQuery{
		Sources: in.From,
		Search:  strings.TrimSpace(q.Get("q")),
		Cursor:  q.Get("cursor"),
		Limit:   limit,
	})
	if err != nil {
		http.Error(w, "failed to list passports", http.StatusInternalServerError)
		return
	}
	out := inputCandidatePage{Items: make([]PassportCandidate, 0, len(page.Items)), Next: page.Next}
	for _, rec := range page.Items {
		c, err := h.candidateOf(r.Context(), org, rec)
		if err != nil {
			http.Error(w, "failed to list passports", http.StatusInternalServerError)
			return
		}
		out.Items = append(out.Items, c)
	}
	writeJSONNoStore(w, http.StatusOK, out, r.Method == http.MethodHead)
}

// handleInputResolve is POST /api/org/input-resolve: a scanned or pasted Digital
// Link becomes one candidate, or a typed refusal (422).
func (h *API) handleInputResolve(w http.ResponseWriter, r *http.Request) {
	_, org, body, ok := h.preparePOSTAuth(w, r, "org input resolve not configured", h.DomainLoader != nil && h.DPPs != nil, writePlainRefusal)
	if !ok {
		return
	}
	var req inputResolveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	in, ok := h.declaredInput(w, r.Context(), org, strings.TrimSpace(req.Stream), strings.TrimSpace(req.Kind), strings.TrimSpace(req.Field))
	if !ok {
		return
	}
	res, err := h.resolveInput(r.Context(), org, in, req.Raw)
	if err != nil {
		http.Error(w, "failed to resolve passport", http.StatusInternalServerError)
		return
	}
	status := http.StatusOK
	if res.Error != nil {
		status = http.StatusUnprocessableEntity
	}
	writeJSONNoStore(w, status, res, false)
}

func (h *API) resolveInput(ctx context.Context, viewerOrg string, in PassportInputSpec, raw string) (inputResolveResult, error) {
	rec, refusal, err := newInputResolver(h.DPPs).admit(ctx, []PassportInputSpec{in}, digitalLinkPathOf(raw))
	if err != nil {
		return inputResolveResult{}, err
	}
	if refusal != nil {
		code := map[inputRefusalReason]string{
			refusedNotAPassport: inputErrNotAPassport,
			refusedNotFound:     inputErrNotFound,
			refusedWrongSource:  inputErrWrongSource,
		}[refusal.reason]
		return inputResolveResult{Error: &inputResolveError{Code: code, Message: refusal.err(in.From).Error()}}, nil
	}
	c, err := h.candidateOf(ctx, viewerOrg, rec)
	if err != nil {
		return inputResolveResult{}, err
	}
	return inputResolveResult{Candidate: &c}, nil
}

// digitalLinkPathOf takes the path of an absolute URL, so a printed QR (which
// carries the public URL) and a hand-typed path resolve alike.
func digitalLinkPathOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil {
			return u.EscapedPath()
		}
	}
	return raw
}

func writeJSONNoStore(w http.ResponseWriter, status int, v any, headOnly bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if headOnly {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
