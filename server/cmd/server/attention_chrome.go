package main

import (
	"context"
	"log"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func (s *Server) populateAttention(ctx context.Context, base *PageBase, user *AccountUser) {
	if base == nil || user == nil || s == nil {
		return
	}
	identity := identityUserForAffiliation(user)

	// Platform-admin Organization-creation Attention does not require an Appwrite user id.
	// PA sessions stay org-creation-only — no stream Attention.
	if user.IsPlatformAdmin {
		items, err := s.affiliation.OrganizationCreationRequests(ctx)
		if err != nil {
			log.Printf("org-creation attention check failed for %s: %v", user.Email, err)
			return
		}
		base.HasOrgCreationAttention = len(items) > 0
		base.HasAttention = base.HasOrgCreationAttention
		return
	}

	// Invitation Attention lookups need an Appwrite user id; email fallback is not a membership key.
	if strings.TrimSpace(user.IdentityUserID) == "" {
		return
	}
	if affiliation.IsAffiliated(identity) {
		joins, err := s.affiliation.JoinRequests(ctx, identity)
		if err != nil {
			log.Printf("join attention check failed for %s: %v", user.Email, err)
			return
		}
		base.HasJoinRequestAttention = len(joins) > 0
		hasStreams, streamErr := s.HasYourTurn(ctx, user)
		if streamErr != nil {
			log.Printf("stream attention check failed for %s: %v", user.Email, streamErr)
			// Join Attention still applies when the stream catalog is unavailable.
			base.HasAttention = base.HasJoinRequestAttention
			return
		}
		base.HasAttention = base.HasJoinRequestAttention || hasStreams
		return
	}
	invitations, err := s.affiliation.Invitations(ctx, identity)
	if err != nil {
		log.Printf("attention check failed for %s: %v", user.Email, err)
		return
	}
	base.HasAttention = len(invitations) > 0
}
