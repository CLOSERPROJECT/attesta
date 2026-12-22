package access_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func requestWith(url string, cookies ...*http.Cookie) *http.Request {
	r := httptest.NewRequest(http.MethodGet, url, nil)
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	return r
}

func session(value string) *http.Cookie {
	return &http.Cookie{Name: "attesta_session", Value: value}
}

// Checkouts on one machine share the host localhost, and browsers do not keep the cookies
// of two ports apart.
func TestASessionBelongsToThePortItStartedOn(t *testing.T) {
	guards := guardsWith(t, nil)
	for _, tc := range []struct {
		name, email string
		start       func(http.ResponseWriter, *http.Request) error
	}{
		{"member", "member@acme.test", func(w http.ResponseWriter, r *http.Request) error {
			return guards.StartSession(w, r, identitytest.Session("member", "u", now.Add(time.Hour)))
		}},
		{"Platform Admin", "admin@example.com", guards.StartPlatformAdminSession},
	} {
		for url, name := range map[string]string{
			"http://localhost:3000/":   "attesta_session_3000",
			"http://localhost:15383/":  "attesta_session_15383",
			"https://attesta.example/": "attesta_session",
		} {
			t.Run(tc.name+" at "+url, func(t *testing.T) {
				w := httptest.NewRecorder()
				if err := tc.start(w, requestWith(url)); err != nil {
					t.Fatal(err)
				}
				var kept []*http.Cookie
				for _, cookie := range w.Result().Cookies() {
					if cookie.MaxAge >= 0 {
						kept = append(kept, cookie)
					} else if cookie.Name != "attesta_session" || name == "attesta_session" {
						t.Errorf("clears %q", cookie.Name)
					}
				}
				if len(kept) != 1 || kept[0].Name != name {
					t.Fatalf("cookies = %v, want only %q", kept, name)
				}
				visitor, err := guards.Visitor(requestWith(url, kept...))
				if err != nil || visitor.User.Email != tc.email {
					t.Fatalf("back as %+v, %v", visitor.User, err)
				}
				if visitor, err := guards.Visitor(requestWith("http://localhost:4000/", kept...)); err == nil {
					t.Fatalf("another port knows %+v", visitor.User)
				}
			})
		}
	}
}

// A cookie from before the port was in the name would go to every checkout on the machine.
func TestSigningInAtAPortClearsTheCookieWithoutOne(t *testing.T) {
	guards := guardsWith(t, nil)
	for url, clears := range map[string]bool{"http://localhost:3000/": true, "https://attesta.example/": false} {
		w := httptest.NewRecorder()
		if err := guards.StartSession(w, requestWith(url, session("old")), identitytest.Session("member", "u", now.Add(time.Hour))); err != nil {
			t.Fatal(err)
		}
		cleared := slices.ContainsFunc(w.Result().Cookies(), func(c *http.Cookie) bool {
			return c.Name == "attesta_session" && c.Value == "" && c.Path == "/" && c.MaxAge < 0
		})
		if cleared != clears {
			t.Errorf("%s: cookies %v, cleared the old one: %v", url, w.Result().Cookies(), cleared)
		}
	}
}

func TestSessionCookie(t *testing.T) {
	guards := guardsWith(t, nil)
	ends := now.Add(9 * time.Hour)
	behindProxy := requestWith("http://attesta.example/")
	behindProxy.Header.Set("X-Forwarded-Proto", "https")
	for r, secure := range map[*http.Request]bool{
		requestWith("http://attesta.example/"): false, requestWith("https://attesta.example/"): true, behindProxy: true,
	} {
		w := httptest.NewRecorder()
		if err := guards.StartSession(w, r, identitytest.Session("member", "u", ends)); err != nil {
			t.Fatal(err)
		}
		got := w.Result().Cookies()[0]
		if got.Value != "member" || got.Path != "/" || !got.HttpOnly || got.SameSite != http.SameSiteLaxMode || got.Secure != secure || !got.Expires.Equal(ends) {
			t.Errorf("%s %v: %+v", r.URL, r.Header, got)
		}
	}
	w := httptest.NewRecorder()
	if err := guards.StartSession(w, requestWith("/"), identity.Session{UserID: "u"}); err == nil || len(w.Result().Cookies()) > 0 {
		t.Errorf("a session without a secret: %v, cookies %v", err, w.Result().Cookies())
	}
}

func TestPlatformAdminSessionLength(t *testing.T) {
	guards := guardsWith(t, nil)
	for value, days := range map[string]int{"": 30, "45": 45, "0": 30, "-5": 30, "soon": 30} {
		t.Setenv("SESSION_TTL_DAYS", value)
		w := httptest.NewRecorder()
		if err := guards.StartPlatformAdminSession(w, requestWith("/")); err != nil {
			t.Fatal(err)
		}
		if got, want := w.Result().Cookies()[0].Expires, now.AddDate(0, 0, days); !got.Equal(want) {
			t.Errorf("SESSION_TTL_DAYS=%q: ends %v, want %v", value, got, want)
		}
	}
}

func TestVisitorIsNobodyWithATamperedCookie(t *testing.T) {
	guards := guardsWith(t, nil)
	platformAdmin := accesstest.PlatformAdminSession()
	last := platformAdmin[len(platformAdmin)-1:]
	other := "0"
	if last == other {
		other = "1"
	}
	for _, value := range []string{
		"", "   ", "Member", "member2", "membe", "unknown",
		platformAdmin + "0", strings.TrimSuffix(platformAdmin, last), strings.TrimSuffix(platformAdmin, last) + other,
		strings.ToUpper(platformAdmin), "platform-admin:", "platform-admin:admin@example.com",
	} {
		if visitor, err := guards.Visitor(requestWith("/", session(value))); err == nil {
			t.Errorf("%q signs in %+v", value, visitor.User)
		}
	}
	if _, err := guards.Visitor(requestWith("/", session("   "))); !errors.Is(err, identity.ErrUnauthorized) {
		t.Errorf("an empty cookie: %v", err)
	}
	if visitor, err := guards.Visitor(requestWith("/")); err == nil {
		t.Errorf("no cookie signs in %+v", visitor.User)
	}
}

func TestPlatformAdminCookieFollowsTheSettings(t *testing.T) {
	guards := guardsWith(t, nil)
	t.Setenv("ADMIN_EMAIL", "ADMIN@EXAMPLE.COM")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	r := requestWith("/", session(accesstest.PlatformAdminSession()))
	visitor, err := guards.Visitor(r)
	if err != nil || visitor.User.Email != "admin@example.com" || !visitor.User.IsPlatformAdmin || visitor.Session.UserID != "platform-admin:admin@example.com" {
		t.Fatalf("visitor = %+v %+v, %v", visitor.User, visitor.Session, err)
	}

	t.Setenv("ADMIN_PASSWORD", "changed")
	if visitor, err := guards.Visitor(r); !errors.Is(err, identity.ErrUnauthorized) {
		t.Errorf("the cookie of the old password: %+v, %v", visitor.User, err)
	}

	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")
	for _, value := range []string{"", "platform-admin:"} {
		if visitor, err := guards.Visitor(requestWith("/", session(value))); err == nil {
			t.Errorf("%q signs in %+v on a server without a Platform Admin", value, visitor.User)
		}
	}
	w := httptest.NewRecorder()
	if err := guards.StartPlatformAdminSession(w, requestWith("/")); err == nil || len(w.Result().Cookies()) > 0 {
		t.Errorf("StartPlatformAdminSession = %v, cookies %v", err, w.Result().Cookies())
	}
}

func TestSessionsEnd(t *testing.T) {
	var forgotten []string
	ends := map[string]time.Time{"over": now.Add(-time.Second), "ends now": now, "open": now.Add(time.Second)}
	guards := access.New(&identitytest.Store{
		GetSessionFunc: func(_ context.Context, secret string) (identity.Session, error) {
			return identitytest.Session(secret, "u", ends[secret]), nil
		},
		GetCurrentUserFunc: func(context.Context, string) (identity.User, error) {
			return identity.User{ID: "u", Email: "m@acme.test"}, nil
		},
		DeleteSessionFunc: func(_ context.Context, secret string) error {
			forgotten = append(forgotten, secret)
			return nil
		},
	}, nil, nil, clock)
	for secret, open := range map[string]bool{"over": false, "ends now": true, "open": true} {
		visitor, err := guards.Visitor(requestWith("/", session(secret)))
		if !open && !errors.Is(err, identity.ErrUnauthorized) {
			t.Errorf("%s: %+v, %v", secret, visitor.User, err)
		}
		if open && (err != nil || visitor.Session.Secret != secret) {
			t.Errorf("%s: %+v, %v", secret, visitor.Session, err)
		}
	}
	if !slices.Equal(forgotten, []string{"over"}) {
		t.Errorf("identity was told to forget %q, want only the session that is over", forgotten)
	}
}

func TestVisitorIsNobodyWhileIdentityFails(t *testing.T) {
	boom := errors.New("boom")
	noUser := &identitytest.Store{
		GetSessionFunc: func(_ context.Context, secret string) (identity.Session, error) {
			return identitytest.Session(secret, "u", now.Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(context.Context, string) (identity.User, error) { return identity.User{}, boom },
	}
	noSession := &identitytest.Store{
		GetSessionFunc: func(context.Context, string) (identity.Session, error) { return identity.Session{}, boom },
	}
	for _, people := range []identity.Store{noUser, noSession} {
		visitor, err := access.New(people, nil, nil, clock).Visitor(requestWith("/", session("member")))
		if !errors.Is(err, boom) || visitor.User != nil {
			t.Errorf("visitor = %+v, %v, want %v", visitor.User, err, boom)
		}
	}
}

func TestEndSessionSignsOutEvenWhenIdentityFails(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	const port, plain = "http://localhost:3000/logout", "http://attesta.example/logout"
	for _, tc := range []struct {
		name, url, value string
		forgotten        []string
		cleared          []string
	}{
		{"signed in", port, "session-1", []string{"session-1"}, []string{"attesta_session_3000", "attesta_session"}},
		{"signed in, no port", plain, "session-1", []string{"session-1"}, []string{"attesta_session"}},
		{"Platform Admin, unknown to identity", port, accesstest.PlatformAdminSession(), nil, []string{"attesta_session_3000", "attesta_session"}},
		{"signed out", port, "", nil, []string{"attesta_session_3000", "attesta_session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var forgotten []string
			guards := access.New(&identitytest.Store{DeleteSessionFunc: func(_ context.Context, secret string) error {
				forgotten = append(forgotten, secret)
				return errors.New("down")
			}}, nil, nil, clock)
			r := requestWith(tc.url)
			if tc.value != "" {
				r.AddCookie(&http.Cookie{Name: tc.cleared[0], Value: tc.value})
			}
			w := httptest.NewRecorder()
			guards.EndSession(w, r)
			if !slices.Equal(forgotten, tc.forgotten) {
				t.Errorf("identity was told to forget %q, want %q", forgotten, tc.forgotten)
			}
			var cleared []string
			for _, cookie := range w.Result().Cookies() {
				if cookie.Value == "" && cookie.MaxAge < 0 {
					cleared = append(cleared, cookie.Name)
				}
			}
			if !slices.Equal(cleared, tc.cleared) {
				t.Errorf("cleared %q, want %q", cleared, tc.cleared)
			}
		})
	}
}
