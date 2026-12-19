package org

import (
	"context"
	"errors"
	"strings"
)

type TraceDirection string

const (
	TraceUp   TraceDirection = "up"
	TraceDown TraceDirection = "down"
)

// TraceLimits bounds a trace. Depth counts edges from the root; Nodes counts
// distinct Passports, root included. Zero values take the direction's default.
type TraceLimits struct{ Depth, Nodes int }

const (
	defaultTraceUpDepth   = 8
	defaultTraceDownDepth = 3
	maxTraceNodes         = 200
)

// PassportSummary is the public identity of one Passport in a trace.
type PassportSummary struct {
	Org         string `json:"org"`
	Stream      string `json:"stream"`
	Kind        string `json:"kind,omitempty"`
	SubjectID   string `json:"subjectId"`
	DigitalLink string `json:"digitalLink"`
	ProductName string `json:"productName,omitempty"`
	GTIN        string `json:"gtin,omitempty"`
	Lot         string `json:"lot,omitempty"`
	Serial      string `json:"serial,omitempty"`
	IssuedAt    string `json:"issuedAt,omitempty"`
	Digest      string `json:"digest,omitempty"`
}

// PassportNode is one Passport in the chain DAG. A Passport reachable by several
// paths is expanded once, at its first occurrence in render (depth-first) order;
// every other occurrence is a childless node with Seen set.
type PassportNode struct {
	Passport PassportSummary `json:"passport"`
	// Field is the input field on the consuming Passport that names this one.
	Field string `json:"field,omitempty"`
	// Seen marks a reference to a node already expanded elsewhere in the tree.
	Seen bool `json:"seen,omitempty"`
	// Missing marks a frozen input whose record no longer exists (reseeded upstream).
	Missing bool `json:"missing,omitempty"`
	// Truncated marks that the depth or node cap hid more of the chain below.
	Truncated bool            `json:"truncated,omitempty"`
	Children  []*PassportNode `json:"children,omitempty"`
}

// ClampTraceLimits fills defaults and bounds a caller-supplied limit.
func ClampTraceLimits(dir TraceDirection, lim TraceLimits) TraceLimits {
	maxDepth := defaultTraceUpDepth
	if dir == TraceDown {
		maxDepth = defaultTraceDownDepth
	}
	if lim.Depth <= 0 || lim.Depth > maxDepth {
		lim.Depth = maxDepth
	}
	if lim.Nodes <= 0 || lim.Nodes > maxTraceNodes {
		lim.Nodes = maxTraceNodes
	}
	return lim
}

// Label is the name shown for a Passport: product name, else its subject id.
func (s PassportSummary) Label() string {
	if name := strings.TrimSpace(s.ProductName); name != "" {
		return name
	}
	return strings.TrimSpace(s.SubjectID)
}

func summarizePassport(rec DPPRecord, digest string) PassportSummary {
	return PassportSummary{
		Org: rec.Org, Stream: rec.Stream, Kind: rec.Kind, SubjectID: rec.SubjectID,
		DigitalLink: rec.DigitalLink, ProductName: rec.ProductName,
		GTIN: rec.GTIN, Lot: rec.Lot, Serial: rec.Serial, IssuedAt: rec.IssuedAt, Digest: digest,
	}
}

func summarizeInput(in PassportInput) PassportSummary {
	return PassportSummary{
		Org: in.Org, Stream: in.Stream, Kind: in.Kind, SubjectID: in.SubjectID,
		DigitalLink: in.DigitalLink, ProductName: in.ProductName,
		GTIN: in.GTIN, Lot: in.Lot, Serial: in.Serial, IssuedAt: in.IssuedAt, Digest: in.Digest,
	}
}

// traceKey identifies a Passport across paths: by Digital Link, which is unique
// across streams, else by its stream-scoped subject.
func traceKey(s PassportSummary) string {
	if link := strings.TrimSpace(s.DigitalLink); link != "" {
		return link
	}
	return s.Org + "\x00" + s.Stream + "\x00" + s.SubjectID
}

type traceItem struct {
	node  *PassportNode
	rec   DPPRecord
	depth int
}

// TracePassports builds the chain DAG around root, breadth-first. Up follows the
// frozen Inputs; a missing upstream is a placeholder node, not an error. Down lists
// consumers through the store's reverse index, and only for Passports whose
// "Used in" the viewer may see (usedInVisible; nil shows none), so a deeper node
// never leaks another Organization's consumers. The visited set makes it terminate
// on cycles, which issue order should make impossible.
func TracePassports(ctx context.Context, store DPPStore, root DPPRecord, dir TraceDirection, lim TraceLimits, usedInVisible func(DPPRecord) bool) (PassportNode, error) {
	lim = ClampTraceLimits(dir, lim)
	rootDigest, err := passportDigest(root)
	if err != nil {
		return PassportNode{}, err
	}
	rootNode := &PassportNode{Passport: summarizePassport(root, rootDigest)}
	visited := map[string]struct{}{traceKey(rootNode.Passport): {}}
	queue := []traceItem{{node: rootNode, rec: root}}
	count := 1

	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]

		var edges []traceEdge
		switch dir {
		case TraceUp:
			for _, in := range item.rec.Inputs {
				edges = append(edges, traceEdge{summary: summarizeInput(in), field: in.Field, input: in})
			}
		default:
			if usedInVisible == nil || !usedInVisible(item.rec) {
				continue
			}
			consumers, err := store.ListConsumers(ctx, PassportKey{Org: item.rec.Org, Stream: item.rec.Stream, SubjectID: item.rec.SubjectID})
			if err != nil {
				return PassportNode{}, err
			}
			for _, c := range consumers {
				e := traceEdge{summary: summarizePassport(c, ""), rec: &c}
				for _, in := range c.Inputs {
					if in.names(PassportKey{Org: item.rec.Org, Stream: item.rec.Stream, SubjectID: item.rec.SubjectID}) {
						e.field = in.Field
						break
					}
				}
				edges = append(edges, e)
			}
		}
		if len(edges) == 0 {
			continue
		}
		if item.depth >= lim.Depth {
			item.node.Truncated = true
			continue
		}
		for _, e := range edges {
			key := traceKey(e.summary)
			if _, dup := visited[key]; dup {
				item.node.Children = append(item.node.Children, &PassportNode{Passport: e.summary, Field: e.field, Seen: true})
				continue
			}
			if count >= lim.Nodes {
				item.node.Truncated = true
				break
			}
			rec, found, err := e.resolve(ctx, store, dir)
			if err != nil {
				return PassportNode{}, err
			}
			child := &PassportNode{Passport: e.summary, Field: e.field}
			if dir == TraceUp {
				if !found {
					child.Missing = true
				} else {
					child.Passport = summarizePassport(rec, e.input.Digest)
				}
			}
			visited[key] = struct{}{}
			count++
			item.node.Children = append(item.node.Children, child)
			if found {
				queue = append(queue, traceItem{node: child, rec: rec, depth: item.depth + 1})
			}
		}
	}
	expandFirstInRenderOrder(rootNode)
	return *rootNode, nil
}

// expandFirstInRenderOrder moves each shared Passport's expansion to the
// occurrence a depth-first render meets first. The breadth-first build expands
// at the shallowest one, which a reader scrolling the tree may meet second and
// read as "shown above" while the detail sits further down.
func expandFirstInRenderOrder(root *PassportNode) {
	expanded := map[string]*PassportNode{}
	var index func(n *PassportNode)
	index = func(n *PassportNode) {
		if !n.Seen {
			expanded[traceKey(n.Passport)] = n
		}
		for _, c := range n.Children {
			index(c)
		}
	}
	index(root)

	met := map[string]bool{}
	var walk func(n *PassportNode)
	walk = func(n *PassportNode) {
		key := traceKey(n.Passport)
		if !met[key] {
			met[key] = true
			if home := expanded[key]; n.Seen && home != nil {
				ref := PassportNode{Passport: n.Passport, Field: home.Field, Seen: true}
				moved := *home
				moved.Field = n.Field
				*home = ref
				*n = moved
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

type traceEdge struct {
	summary PassportSummary
	field   string
	input   PassportInput
	rec     *DPPRecord
}

func (e traceEdge) resolve(ctx context.Context, store DPPStore, dir TraceDirection) (DPPRecord, bool, error) {
	if dir != TraceUp {
		return *e.rec, true, nil
	}
	scope, err := Scope{Org: e.input.Org, Stream: e.input.Stream}.Normalize()
	if err != nil {
		return DPPRecord{}, false, nil
	}
	rec, err := store.Get(ctx, scope, e.input.SubjectID)
	if errors.Is(err, ErrNotFound) {
		return DPPRecord{}, false, nil
	}
	if err != nil {
		return DPPRecord{}, false, err
	}
	return rec, true, nil
}
