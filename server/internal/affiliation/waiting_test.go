package affiliation_test

import (
	"testing"

	"go.mongodb.org/mongo-driver/mongo"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

func TestIsAffiliated(t *testing.T) {
	for slug, want := range map[string]bool{"acme": true, "": false, " ": false} {
		if got := affiliation.IsAffiliated(identity.User{OrgSlug: slug}); got != want {
			t.Errorf("%q: %v", slug, got)
		}
	}
}

func TestWithdraw(t *testing.T) {
	asks := map[string]func(*testing.T, *world){
		"join acme":      func(t *testing.T, w *world) { adaAsks(t, w) },
		"create new-org": func(t *testing.T, w *world) { adaFounds(t, w) },
	}
	for waits, ask := range asks {
		t.Run(waits, func(t *testing.T) {
			w := newWorld(t)
			ask(t, w)
			w.store.fails["delete"] = errDown
			err := w.Withdraw(t.Context(), w.user("ada"))
			refused(t, err, affiliation.ErrWithdrawFailed)
			refused(t, err, errDown)
			w.store.fails["delete"] = mongo.ErrNoDocuments
			refused(t, w.Withdraw(t.Context(), w.user("ada")), affiliation.ErrNotFound)
			clear(w.store.fails)
			w.waits(t, "ada", waits)

			must(t, w.Withdraw(t.Context(), w.user("ada")))
			w.waits(t, "ada", "")
			w.mailed(t)
			must(t, w.Withdraw(t.Context(), w.user("ada")))
			ask(t, w)
		})
	}
}

func TestWithdrawTellsAFailedSearchApart(t *testing.T) {
	for _, call := range []string{"find join", "find organization"} {
		w := newWorld(t)
		w.store.fails[call] = errDown
		if _, err := w.Waiting(t.Context(), w.user("ada")); err != errDown {
			t.Errorf("%s: Waiting = %v", call, err)
		}
		if err := w.Withdraw(t.Context(), w.user("ada")); err != errDown {
			t.Errorf("%s: Withdraw = %v", call, err)
		}
	}
}

func TestNobodyWaits(t *testing.T) {
	w := newWorld(t)
	adaAsks(t, w)
	w.waits(t, " ", "")
	must(t, w.Withdraw(t.Context(), identity.User{}))
	w.waits(t, "ada", "join acme")
}
