package streams

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

type State string

const (
	// New is a Stream that no record continues.
	New State = "new"
	// Matched is one record and one Stream, whatever stages came or went.
	Matched State = "matched"
	// Split is a record that several Streams continue, also when one of them is
	// merged: the split has to be settled first.
	Split State = "split"
	// Merged is a record whose one Stream continues other records too.
	Merged State = "merged"
	// Gone is a record that no Stream continues.
	Gone State = "gone"
)

// Review is a record next to the Streams that continue it now, or a new Stream.
type Review struct {
	State State
	// Record is zero for a new Stream.
	Record  Record
	Streams []Stream
	// MergedWith is set only when State is Merged.
	MergedWith []Record
	// SplitFirst means that one of MergedWith is also split, which has to be settled
	// before this merge.
	SplitFirst bool

	// Replaced means that the confirmed final product is gone and the Stream now ends
	// at a stage that nobody confirmed. It could be another product, so until the admin
	// confirms the public sees only confirmed stages. Set only when State is Matched.
	Replaced bool

	// Added stages belong to Organizations that already agreed: they are public at
	// once, except in a split, in a merge and when Replaced. Hidden stages belong to other ones. Lost
	// stages are confirmed but in none of Streams. All are empty for a new Stream.
	Added  []Stage
	Hidden []Stage
	Lost   []org.Scope

	public PublicStream
}

// PublicStream is all that may be shown to people who are not Platform Admins.
type PublicStream struct {
	Slug string
	Text
	Stages []Stage
	Links  []org.PassportLink
	// Products are the stages whose Passports are the finished products. There are none
	// while the admin has not confirmed what took the place of a lost final product.
	Products []org.Scope
}

// Public is false for a Stream that nobody but the Platform Admin may know about.
func (r Review) Public() (PublicStream, bool) {
	if r.Record.Status != Published || r.State == Gone {
		return PublicStream{}, false
	}
	return r.public, true
}

// Ref names the review in Catalog calls: the record, or the Stream while it has none.
func (r Review) Ref() string {
	if r.State == New {
		return r.Streams[0].Key()
	}
	return r.Record.ID
}

// NeedsReview is false for a draft that only grew or shrank, because publishing
// confirms its map anyway, and for one that is gone, because nobody saw it.
func (r Review) NeedsReview() bool {
	switch r.State {
	case Split, Merged:
		return true
	case Gone:
		return r.Record.Status == Published
	case Matched:
		return r.Record.Status == Published && len(r.Added)+len(r.Hidden)+len(r.Lost) > 0
	}
	return false
}

// Seen proves which text and which map an admin had on screen.
type Seen struct {
	Revision    int64
	Fingerprint string
}

func (r Review) Seen() Seen {
	var shown struct {
		Maps       []Map
		MergedWith []string
	}
	for _, s := range r.Streams {
		shown.Maps = append(shown.Maps, s.confirmed())
	}
	for _, other := range r.MergedWith {
		shown.MergedWith = append(shown.MergedWith, other.ID)
	}
	// Strings only, so encoding cannot fail.
	encoded, _ := json.Marshal(shown)
	sum := sha256.Sum256(encoded)
	return Seen{Revision: r.Record.Revision, Fingerprint: hex.EncodeToString(sum[:])}
}

// Compare gives one Review per record, in their order, then one per new Stream.
func Compare(calculated Result, records []Record) []Review {
	live := calculated.stages()
	claims := matchStreams(calculated.Streams, records, live)
	claimsOf := func(record int) []claim {
		return keep(claims, func(c claim) bool { return c.record == record })
	}
	var out []Review
	for i, record := range records {
		own := claimsOf(i)
		r := Review{Record: record}
		for _, c := range own {
			r.Streams = append(r.Streams, calculated.Streams[c.stream])
		}
		switch len(own) {
		case 0:
			r.State = Gone
		case 1:
			r.State = Matched
			for _, c := range claims {
				if c.stream == own[0].stream && c.record != i {
					r.State = Merged
					r.MergedWith = append(r.MergedWith, records[c.record])
					r.SplitFirst = r.SplitFirst || len(claimsOf(c.record)) > 1
				}
			}
		default:
			r.State = Split
		}
		r.compareStages()
		switch r.State {
		case Matched:
			r.showStream(r.Streams[0], own[0])
		case Split, Merged:
			r.showConfirmed(live)
		}
		out = append(out, r)
	}
	for i, s := range calculated.Streams {
		if !slices.ContainsFunc(claims, func(c claim) bool { return c.stream == i }) {
			out = append(out, Review{State: New, Streams: []Stream{s}})
		}
	}
	return out
}

// claim says that a Stream continues a record, both by index.
type claim struct {
	record, stream int
	// through is what ties them: confirmed stages that the Stream still holds.
	through []org.Scope
	// byProduct means that through holds a final stage of the confirmed map, not
	// only one that became final because the stages after it left.
	byProduct bool
}

// matchStreams is the rule for finding a record's Stream again. A Stream continues
// a record when it holds the last confirmed stages that still exist, or when it
// now ends at a confirmed stage, because the rest broke off.
func matchStreams(streams []Stream, records []Record, live map[org.Scope]Stage) []claim {
	exists := func(s org.Scope) bool { _, ok := live[s]; return ok }
	var claims []claim
	for i, record := range records {
		confirmed := record.Confirmed
		products, last := confirmed.ends(anyStage), confirmed.ends(exists)
		for j, stream := range streams {
			if confirmed.Material != "" && stream.Material != "" && confirmed.Material != stream.Material {
				continue
			}
			through := keep(stream.scopes(), func(s org.Scope) bool {
				return slices.Contains(last, s) || slices.Contains(stream.Finals, s) && slices.Contains(confirmed.Stages, s)
			})
			if len(through) > 0 {
				claims = append(claims, claim{i, j, through, containsAny(through, products)})
			}
		}
	}
	// A record that lost its product must not disturb one that shares its suppliers
	// and still has its own.
	return keep(claims, func(c claim) bool {
		return c.byProduct || !slices.ContainsFunc(claims, func(other claim) bool {
			return other.byProduct && other.record != c.record && other.stream == c.stream &&
				containsAll(records[other.record].Confirmed.Stages, c.through)
		})
	})
}

func (r *Review) compareStages() {
	confirmed := r.Record.Confirmed
	seen := scopeSet{}
	for _, stream := range r.Streams {
		for _, stage := range stream.Stages {
			if seen[stage.Scope] {
				continue
			}
			seen[stage.Scope] = true
			switch {
			case slices.Contains(confirmed.Stages, stage.Scope):
			case confirmed.agreed(stage):
				r.Added = append(r.Added, stage)
			default:
				r.Hidden = append(r.Hidden, stage)
			}
		}
	}
	r.Lost = keep(confirmed.Stages, func(s org.Scope) bool { return !seen[s] })
}

func (r *Review) showStream(stream Stream, tie claim) {
	confirmed := r.Record.Confirmed
	r.Replaced = !tie.byProduct && !containsAll(confirmed.Stages, stream.Finals)
	if r.Replaced {
		isConfirmed := func(s org.Scope) bool { return slices.Contains(confirmed.Stages, s) }
		stages := keep(stream.Stages, func(s Stage) bool { return isConfirmed(s.Scope) })
		r.show(stages, stream.Links, keep(stream.Finals, isConfirmed))
		return
	}
	stages := keep(stream.Stages, confirmed.agreed)
	visible := scopesOf(stages)
	products := keep(visible, func(s org.Scope) bool { return slices.Contains(stream.Finals, s) })
	if len(products) == 0 {
		// The final stage is hidden. What the confirmed stages became is the product, but
		// not a stage that only supplies a hidden one. Links of hidden stages count here.
		up := upstream(stream.Links, visible)
		products = keep(slices.Concat(ends(stream.Links, visible)...), func(s org.Scope) bool {
			return slices.ContainsFunc(tie.through, func(t org.Scope) bool { return up[s][t] })
		})
	}
	r.show(stages, stream.Links, products)
}

func (r *Review) showConfirmed(live map[org.Scope]Stage) {
	exists := func(s org.Scope) bool { _, ok := live[s]; return ok }
	confirmed := r.Record.Confirmed
	var stages []Stage
	for _, s := range keep(confirmed.Stages, exists) {
		stages = append(stages, live[s])
	}
	products := confirmed.ends(exists)
	if !slices.ContainsFunc(confirmed.ends(anyStage), exists) {
		// A stage that supplied the lost product is one itself only where a Stream ends.
		products = keep(products, func(s org.Scope) bool {
			return slices.ContainsFunc(r.Streams, func(stream Stream) bool { return slices.Contains(stream.Finals, s) })
		})
	}
	r.show(stages, confirmed.Links, products)
}

func (r *Review) show(stages []Stage, links []org.PassportLink, products []org.Scope) {
	visible := scopesOf(stages)
	r.public = PublicStream{
		Slug: r.Record.Slug, Text: r.Record.Text,
		Stages: stages,
		Links: keep(links, func(l org.PassportLink) bool {
			return slices.Contains(visible, l.From) && slices.Contains(visible, l.To)
		}),
		Products: products,
	}
}

func (r Result) stages() map[org.Scope]Stage {
	out := map[org.Scope]Stage{}
	for _, s := range r.Unplaced {
		out[s.Scope] = s
	}
	for _, stream := range r.Streams {
		for _, s := range stream.Stages {
			out[s.Scope] = s
		}
	}
	return out
}

func (s Stream) scopes() []org.Scope { return scopesOf(s.Stages) }

func scopesOf(stages []Stage) []org.Scope {
	out := make([]org.Scope, len(stages))
	for i, s := range stages {
		out[i] = s.Scope
	}
	return out
}

func containsAny(in, some []org.Scope) bool {
	return slices.ContainsFunc(some, func(s org.Scope) bool { return slices.Contains(in, s) })
}

func containsAll(in, all []org.Scope) bool {
	return !slices.ContainsFunc(all, func(s org.Scope) bool { return !slices.Contains(in, s) })
}
