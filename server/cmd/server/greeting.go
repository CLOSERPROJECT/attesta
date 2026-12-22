package main

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

// AccountMenu is what the menu behind the visitor's name offers.
type AccountMenu struct {
	ShowAdminLink       bool
	ShowMyOrgLink       bool
	ShowAccountSettings bool
	AccountOrgName      string
	LeavePath           string
	CanLeave            bool
	LeaveReason         string
	ShowLogout          bool
}

// Attention is what waits for the visitor. HasAttention is the mark for all of it together.
type Attention struct {
	HasAttention            bool
	HasJoinRequestAttention bool
	HasOrgCreationAttention bool
}

// Members knows where people belong and which requests wait for their answer.
type Members interface {
	AccountMenu(visitor identity.User) AccountMenu
	Attention(ctx context.Context, visitor identity.User) (Attention, error)
}

// Worklist knows whether a visitor has work to do in a Stage.
type Worklist interface {
	HasWork(ctx context.Context, visitor identity.User) (bool, error)
}

// Greet gives the site what it asks about a visitor. Without it, pages have an empty
// account menu and no marks.
func (s *Site) Greet(members Members, worklist Worklist) {
	s.members, s.worklist = members, worklist
}

// BaseFor is the frame of a page for somebody who is signed in. The visitor's ID stays
// empty when there is none, as for the Platform Admin.
func (s *Site) BaseFor(r *http.Request, visitor identity.User, body string) PageBase {
	base := s.Base(r, body)
	base.UserEmail = strings.TrimSpace(visitor.Email)
	base.IsPlatformAdmin = visitor.IsPlatformAdmin
	if s.members == nil || s.worklist == nil {
		return base
	}
	base.AccountMenu = s.members.AccountMenu(visitor)
	base.Attention = s.attention(r.Context(), visitor)
	return base
}

// attention leaves out the marks that fail to load: a page must not fail for them.
func (s *Site) attention(ctx context.Context, visitor identity.User) Attention {
	marks, err := s.members.Attention(ctx, visitor)
	if err != nil {
		log.Print(err)
		return Attention{}
	}
	hasWork, err := s.worklist.HasWork(ctx, visitor)
	if err != nil {
		log.Print(err)
		return marks
	}
	marks.HasAttention = marks.HasAttention || hasWork
	return marks
}
