package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

type activeErrConfigStore struct {
	org.ConfigStore
	err error
}

func (s activeErrConfigStore) ActiveVersion(context.Context, org.Scope) (string, error) {
	return "", s.err
}

func TestStagePagesTellAStoreFailureFromAMissingStage(t *testing.T) {
	cases := []struct {
		err  error
		code int
	}{
		{org.ErrNotFound, http.StatusNotFound},
		{errors.New("config store down"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		member := newMyOrgServer(t)
		member.orgConfigs = activeErrConfigStore{ConfigStore: member.orgConfigs, err: tc.err}
		for _, path := range []string{
			"/my/streams/pv-recovery/",
			"/my/streams/pv-recovery/instance/start",
			"/my/streams/pv-recovery/instance/x",
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: myOrgAdminSession})
			rec := httptest.NewRecorder()
			testMux(member).ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Errorf("GET %s with %v = %d, want %d", path, tc.err, rec.Code, tc.code)
			}
		}

		admin := newAdminOrgStreamServerAligned(t)
		admin.orgConfigs = activeErrConfigStore{ConfigStore: admin.orgConfigs, err: tc.err}
		for _, path := range []string{
			"/admin/streams/org/feragame/pv-recovery/",
			"/admin/streams/org/feragame/pv-recovery/x",
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
			rec := httptest.NewRecorder()
			testMux(admin).ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Errorf("GET %s with %v = %d, want %d", path, tc.err, rec.Code, tc.code)
			}
		}
	}
}
