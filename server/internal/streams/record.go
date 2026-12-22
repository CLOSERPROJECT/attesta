package streams

import (
	"slices"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

type Status string

const (
	Draft     Status = "draft"
	Published Status = "published"
)

// SubCategory is a discovery leaf. Its Slug is unique only within its Category.
type SubCategory struct {
	Category string `bson:"category"`
	Slug     string `bson:"slug"`
}

// Text is what the Platform Admin writes about a Stream.
type Text struct {
	Names        localized.Text `bson:"names"`
	Descriptions localized.Text `bson:"descriptions"`
	SubCategory  SubCategory    `bson:"subCategory"`
}

// Record is all that is stored about a Stream.
type Record struct {
	ID string `bson:"_id"`
	// Slug is the public address. It does not follow a later change of name.
	Slug      string `bson:"slug"`
	Text      `bson:",inline"`
	Status    Status `bson:"status"`
	Confirmed Map    `bson:"confirmed"`
	// Revision goes up by one on each write. Zero means not stored yet.
	Revision  int64     `bson:"revision"`
	UpdatedAt time.Time `bson:"updatedAt"`
}

// Map is a Stream as the admin confirmed it. It finds the Stream again after
// Configs change, and its Organizations are the ones that agreed to be shown.
type Map struct {
	Stages   []org.Scope        `bson:"stages"`
	Links    []org.PassportLink `bson:"links"`
	Material string             `bson:"material"`
}

func (s Stream) confirmed() Map {
	return Map{Stages: s.scopes(), Links: s.Links, Material: s.Material}
}

func (m Map) agreed(stage Stage) bool {
	return slices.ContainsFunc(m.Stages, func(s org.Scope) bool { return s.Org == stage.Scope.Org })
}

// ends is the final stages among those that ok accepts.
func (m Map) ends(ok func(org.Scope) bool) []org.Scope {
	return slices.Concat(ends(m.Links, keep(m.Stages, ok))...)
}
