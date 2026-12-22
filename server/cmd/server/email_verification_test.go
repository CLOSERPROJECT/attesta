package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func TestFlashCodeFromURLNoticeUsesCatalogKeysOnly(t *testing.T) {
	server := &Server{catalogs: loadTestCatalogs(t)}
	req := httptest.NewRequest(http.MethodGet, "/onboarding?notice=home_notice_email_verified", nil)
	if got := server.flashCodeFromURL(req, "notice"); got != "home_notice_email_verified" {
		t.Fatalf("known notice = %q", got)
	}
	opaque := httptest.NewRequest(http.MethodGet, "/login?notice=password_reset_success", nil)
	if got := server.flashCodeFromURL(opaque, "notice"); got != "" {
		t.Fatalf("opaque notice = %q, want empty", got)
	}
}

func TestEmailVerificationAllowsAppAccess(t *testing.T) {
	ev := NewEmailVerification(&identitytest.Store{})

	cases := []struct {
		name string
		user AccountUser
		want bool
	}{
		{name: "platform admin unverified", user: AccountUser{IsPlatformAdmin: true, EmailVerified: false}, want: true},
		{name: "platform admin default", user: AccountUser{IsPlatformAdmin: true}, want: true},
		{name: "verified", user: AccountUser{EmailVerified: true}, want: true},
		{name: "unverified", user: AccountUser{EmailVerified: false}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ev.AllowsAppAccess(tc.user); got != tc.want {
				t.Fatalf("AllowsAppAccess = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEmailVerificationComplete(t *testing.T) {
	cases := []struct {
		name             string
		emailVerified    bool
		wantCompleteCall bool
		getUserErr       error
		completeErr      error
		wantErr          error
	}{
		{
			name:             "already verified skips complete",
			emailVerified:    true,
			wantCompleteCall: false,
		},
		{
			name:             "not verified calls complete",
			emailVerified:    false,
			wantCompleteCall: true,
		},
		{
			name:       "get user error",
			getUserErr: identity.ErrNotFound,
			wantErr:    identity.ErrNotFound,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			completeCalled := false
			identity := &identitytest.Store{
				GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
					if tc.getUserErr != nil {
						return identity.User{}, tc.getUserErr
					}
					return identity.User{ID: userID, EmailVerified: tc.emailVerified}, nil
				},
				CompleteEmailVerificationFunc: func(_ context.Context, userID, secret string) error {
					completeCalled = true
					if userID != "user-1" || secret != "secret-1" {
						t.Fatalf("CompleteEmailVerification args = %q %q", userID, secret)
					}
					return tc.completeErr
				},
			}
			err := NewEmailVerification(identity).Complete(context.Background(), "user-1", "secret-1")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Complete error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Complete error: %v", err)
			}
			if completeCalled != tc.wantCompleteCall {
				t.Fatalf("CompleteEmailVerification called = %v, want %v", completeCalled, tc.wantCompleteCall)
			}
		})
	}
}
