package public

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

const (
	chainTestGTIN = "09506000134352"
	memberSession = "chain-member"
	otherSession  = "chain-other"
)

func chainTestRecord(orgSlug, stream, kind, id string, inputs ...org.DPPRecord) org.DPPRecord {
	rec := org.DPPRecord{
		Org: orgSlug, Stream: stream, Kind: kind, SubjectID: id,
		GTIN: chainTestGTIN, Lot: id, Serial: id, ProductName: kind + " " + id,
		Snapshot: map[string]any{"id": id}, IssuedAt: "2026-12-19T09:00:00Z",
		DigitalLink: untp.URL(chainTestGTIN, id, id),
	}
	for _, up := range inputs {
		rec.Inputs = append(rec.Inputs, org.PassportInput{
			Field: "in", Org: up.Org, Stream: up.Stream, Kind: up.Kind, SubjectID: up.SubjectID,
			DigitalLink: up.DigitalLink, GTIN: up.GTIN, Lot: up.Lot, Serial: up.Serial,
			ProductName: up.ProductName, IssuedAt: up.IssuedAt, Digest: "d-" + up.SubjectID,
		})
	}
	return rec
}

// chainTestServer holds a diamond: entry E (org lab-a) feeds requests R1 and R2
// (lab-b), which merge into M (lab-c).
func chainTestServer(t *testing.T) (*testArea, map[string]org.DPPRecord) {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "root@example.com")
	t.Setenv("ADMIN_PASSWORD", "pw")
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	e := chainTestRecord("lab-a", "register", "entry", "E")
	r1 := chainTestRecord("lab-b", "requests", "request", "R1", e)
	r2 := chainTestRecord("lab-b", "requests", "request", "R2", e)
	m := chainTestRecord("lab-c", "output", "batch", "M", r1, r2)
	store := org.NewMemoryDPPStore()
	for _, r := range []org.DPPRecord{e, r1, r2, m} {
		if err := store.Create(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	server := &testArea{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		site:       pagetest.Site(t),
		orgDPPs:    store,
		now:        func() time.Time { return now },
	}
	server.identity = accesstest.People(now, map[string]access.User{
		memberSession: {Email: "m@lab-a.test", OrgSlug: "lab-a", Status: "active"},
		otherSession:  {Email: "o@elsewhere.test", OrgSlug: "elsewhere", Status: "active"},
	})
	return server, map[string]org.DPPRecord{"E": e, "R1": r1, "R2": r2, "M": m}
}

func getChainPage(server *testArea, path, session string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	}
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)
	return rr
}

func TestOrgDPPPageShowsInputsToAnonymousButNotUsedIn(t *testing.T) {
	server, recs := chainTestServer(t)
	body := getChainPage(server, recs["M"].DigitalLink, "").Body.String()
	for _, want := range []string{`id="dpp-inputs"`, recs["R1"].DigitalLink, recs["R2"].DigitalLink, recs["E"].DigitalLink, "lab-a/register", "already shown above"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in inputs section:\n%s", want, body)
		}
	}
	if strings.Count(body, "already shown above") != 1 {
		t.Fatalf("shared ancestor must be expanded once and referenced once:\n%s", body)
	}

	upstream := `<time class="js-local-datetime" datetime="2026-12-19T09:00:00Z">2026-12-19</time>`
	if !strings.Contains(body, upstream) {
		t.Fatalf("an input must be dated for the reader, missing %q:\n%s", upstream, body)
	}

	body = getChainPage(server, recs["E"].DigitalLink, "").Body.String()
	if strings.Contains(body, `id="dpp-used-in"`) || strings.Contains(body, recs["R1"].DigitalLink) {
		t.Fatalf("anonymous viewer must not see consumers:\n%s", body)
	}
	if strings.Contains(body, `id="dpp-inputs"`) {
		t.Fatal("a Passport without inputs has no Inputs section")
	}
}

func TestOrgDPPPageUsedInVisibleToOrgMemberAndPlatformAdmin(t *testing.T) {
	server, recs := chainTestServer(t)
	for name, session := range map[string]string{"member": memberSession, "platform admin": accesstest.PlatformAdminSession()} {
		body := getChainPage(server, recs["E"].DigitalLink, session).Body.String()
		if !strings.Contains(body, `id="dpp-used-in"`) || !strings.Contains(body, recs["R1"].DigitalLink) || !strings.Contains(body, recs["R2"].DigitalLink) {
			t.Fatalf("%s must see consumers:\n%s", name, body)
		}
	}
	for name, session := range map[string]string{"other org": otherSession, "unknown session": "nope"} {
		body := getChainPage(server, recs["E"].DigitalLink, session).Body.String()
		if strings.Contains(body, `id="dpp-used-in"`) || strings.Contains(body, recs["R1"].DigitalLink) {
			t.Fatalf("%s must not see consumers:\n%s", name, body)
		}
	}
	empty := getChainPage(server, recs["M"].DigitalLink, memberSession)
	if strings.Contains(empty.Body.String(), `id="dpp-used-in"`) {
		t.Fatal("a member of another org must not see Used in on M")
	}
}

func TestOrgDPPPageShowsEmptyUsedInToMember(t *testing.T) {
	server, recs := chainTestServer(t)
	body := getChainPage(server, recs["M"].DigitalLink, accesstest.PlatformAdminSession()).Body.String()
	if !strings.Contains(body, `id="dpp-used-in"`) || !strings.Contains(body, "No Passport uses this one yet.") {
		t.Fatalf("platform admin sees the empty Used in state:\n%s", body)
	}
}

func TestUsedInIsHiddenFromAMemberWhoHasNotConfirmedTheirEmail(t *testing.T) {
	server, recs := chainTestServer(t)
	server.identity = accesstest.PeopleAsGiven(server.now(), map[string]access.User{
		"unconfirmed": {Email: "new@lab-a.test", OrgSlug: "lab-a", Status: "active"},
	})
	body := getChainPage(server, recs["E"].DigitalLink, "unconfirmed").Body.String()
	if strings.Contains(body, `id="dpp-used-in"`) || strings.Contains(body, recs["R1"].DigitalLink) {
		t.Fatalf("consumers shown:\n%s", body)
	}
	if rr := getChainPage(server, recs["E"].DigitalLink+"/chain?direction=down", "unconfirmed"); rr.Code != http.StatusForbidden {
		t.Fatalf("down status = %d", rr.Code)
	}
}

func decodeChain(t *testing.T, rr *httptest.ResponseRecorder) chainResponse {
	t.Helper()
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	var out chainResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOrgDPPChainJSONUpIsPublicDownIsGated(t *testing.T) {
	server, recs := chainTestServer(t)
	up := decodeChain(t, getChainPage(server, "http://dl.example.com"+recs["M"].DigitalLink+"/chain", ""))
	if up.Direction != org.TraceUp || len(up.Root.Children) != 2 {
		t.Fatalf("up = %#v", up)
	}
	if got := up.Root.Children[0].Passport.DigitalLink; got != "http://dl.example.com"+recs["R1"].DigitalLink {
		t.Fatalf("link not absolute: %q", got)
	}
	if !up.Root.Children[1].Children[0].Seen {
		t.Fatal("second path to the shared ancestor must be a reference")
	}

	down := recs["E"].DigitalLink + "/chain?direction=down"
	if rr := getChainPage(server, down, ""); rr.Code != http.StatusForbidden {
		t.Fatalf("anonymous down status = %d", rr.Code)
	}
	if rr := getChainPage(server, down, otherSession); rr.Code != http.StatusForbidden {
		t.Fatalf("other org down status = %d", rr.Code)
	}
	// lab-a owns E only: its member sees E's consumers R1 and R2, but not what
	// consumes them (M belongs to lab-c). Platform Admin sees every level.
	got := decodeChain(t, getChainPage(server, down+"&depth=2", memberSession))
	if got.Direction != org.TraceDown || len(got.Root.Children) != 2 {
		t.Fatalf("down = %#v", got)
	}
	for _, c := range got.Root.Children {
		if len(c.Children) != 0 {
			t.Fatalf("member of lab-a must not see lab-b's consumers: %#v", c)
		}
	}
	got = decodeChain(t, getChainPage(server, down+"&depth=2", accesstest.PlatformAdminSession()))
	if len(got.Root.Children) != 2 || len(got.Root.Children[0].Children)+len(got.Root.Children[1].Children) != 2 {
		t.Fatalf("platform admin must see both levels: %#v", got)
	}
}

func TestOrgDPPChainDownShowsConsumersOnlyOfNodesTheViewerMaySee(t *testing.T) {
	server, recs := chainTestServer(t)
	x := chainTestRecord("lab-d", "reports", "report", "X", recs["M"])
	if err := server.orgDPPs.Create(t.Context(), x); err != nil {
		t.Fatal(err)
	}
	now := server.now()
	server.identity = accesstest.People(now, map[string]access.User{
		"b-member": {Email: "b@lab-b.test", OrgSlug: "lab-b", Status: "active"},
		"c-member": {Email: "c@lab-c.test", OrgSlug: "lab-c", Status: "active"},
	})
	r1 := recs["R1"].DigitalLink + "/chain?direction=down&depth=2"
	got := decodeChain(t, getChainPage(server, r1, "b-member"))
	if len(got.Root.Children) != 1 || got.Root.Children[0].Passport.SubjectID != "M" {
		t.Fatalf("lab-b member sees R1's consumer M: %#v", got)
	}
	if kids := got.Root.Children[0].Children; len(kids) != 0 {
		t.Fatalf("lab-b member must not see lab-c's consumers of M: %#v", kids)
	}
	got = decodeChain(t, getChainPage(server, recs["M"].DigitalLink+"/chain?direction=down&depth=2", "c-member"))
	if len(got.Root.Children) != 1 || got.Root.Children[0].Passport.SubjectID != "X" {
		t.Fatalf("lab-c member sees M's consumer X: %#v", got)
	}
	if rr := getChainPage(server, r1, "c-member"); rr.Code != http.StatusForbidden {
		t.Fatalf("lab-c member must not trace lab-b's R1: %d", rr.Code)
	}
}

func TestOrgDPPChainRejectsBadParamsAndUnknownPassports(t *testing.T) {
	server, recs := chainTestServer(t)
	for _, q := range []string{"?direction=sideways", "?depth=0", "?depth=x"} {
		if rr := getChainPage(server, recs["M"].DigitalLink+"/chain"+q, ""); rr.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d", q, rr.Code)
		}
	}
	missing := untp.URL(chainTestGTIN, "NOPE", "NOPE") + "/chain"
	if rr := getChainPage(server, missing, ""); rr.Code != http.StatusNotFound {
		t.Fatalf("unknown passport status = %d", rr.Code)
	}
}

// unreadableChain answers for the Passport on the page and fails for the ones around it.
type unreadableChain struct{ org.DPPStore }

func (unreadableChain) Get(context.Context, org.Scope, string) (org.DPPRecord, error) {
	return org.DPPRecord{}, errors.New("upstream read failed")
}

func (unreadableChain) ListConsumers(context.Context, org.PassportKey) ([]org.DPPRecord, error) {
	return nil, errors.New("consumer read failed")
}

func TestPassportPageSaysWhenItsChainCannotBeLoaded(t *testing.T) {
	server, recs := chainTestServer(t)
	server.orgDPPs = unreadableChain{server.orgDPPs}

	for _, tc := range []struct{ language, inputs, usedIn string }{
		{"en", "Inputs could not be loaded. Try again later.", "The Passports that use this one could not be loaded. Try again later."},
		{"it", "Non è stato possibile caricare gli ingressi. Riprova più tardi.", "Non è stato possibile caricare i passaporti che usano questo. Riprova più tardi."},
	} {
		logs := capturePublicLog(t)
		view := func(rec org.DPPRecord, session string) string {
			req := httptest.NewRequest(http.MethodGet, rec.DigitalLink, nil)
			req.Header.Set("Accept-Language", tc.language)
			if session != "" {
				req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
			}
			rr := httptest.NewRecorder()
			server.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d", rr.Code)
			}
			return html.UnescapeString(rr.Body.String())
		}

		body := view(recs["M"], "")
		if !strings.Contains(body, `id="dpp-inputs"`) || !strings.Contains(body, tc.inputs) {
			t.Errorf("%s: the inputs are not said to be unavailable:\n%s", tc.language, body)
		}
		body = view(recs["E"], "")
		if strings.Contains(body, `id="dpp-used-in"`) || strings.Contains(body, tc.usedIn) {
			t.Errorf("%s: a stranger is told about Used in:\n%s", tc.language, body)
		}
		body = view(recs["E"], memberSession)
		if !strings.Contains(body, `id="dpp-used-in"`) || !strings.Contains(body, tc.usedIn) || strings.Contains(body, "No Passport uses this one yet.") || strings.Contains(body, "Nessun passaporto usa ancora questo.") {
			t.Errorf("%s: Used in is not said to be unavailable:\n%s", tc.language, body)
		}
		for _, cause := range []string{"upstream read failed", "consumer read failed"} {
			if !strings.Contains(logs.String(), cause) {
				t.Errorf("%s: %q is not logged:\n%s", tc.language, cause, logs)
			}
		}
	}

	logs := capturePublicLog(t)
	rr := getChainPage(server, recs["M"].DigitalLink+"/chain", "")
	if rr.Code != http.StatusInternalServerError || !strings.Contains(logs.String(), "upstream read failed") {
		t.Fatalf("status = %d, log:\n%s", rr.Code, logs)
	}
}
