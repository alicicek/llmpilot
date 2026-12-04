package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicicek/llmpilot/internal/store"
	"github.com/alicicek/llmpilot/internal/switcher"
)

func renameDaemon(t *testing.T) *Daemon {
	t.Helper()
	st := testStore(t)
	if err := st.SaveAccounts([]store.Account{
		{ID: "acct-ali_gmail.com", Label: "ali", Email: "ali@gmail.com"},
		{ID: "acct-ali_outlook.com", Label: "ali", Email: "ali@outlook.com"},
	}); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{Store: st, Rename: (&switcher.Switcher{Registry: st}).Rename}
	d.init()
	return d
}

// The rename lands in the registry and in the very next state answer.
func TestAccountRenameReachesState(t *testing.T) {
	d := renameDaemon(t)
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()

	resp := authedJSON(t, srv, d.authToken, "/v1/accounts/rename", `{"account_id":"acct-ali_outlook.com","label":" Work "}`)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rename status = %d", resp.StatusCode)
	}
	var got map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || got["label"] != "Work" {
		t.Fatalf("answer = %+v, %v", got, err)
	}
	labels := map[string]string{}
	state, err := d.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range state.Accounts {
		labels[a.Email] = a.Label
	}
	if labels["ali@outlook.com"] != "Work" || labels["ali@gmail.com"] != "ali" {
		t.Fatalf("state labels = %+v", labels)
	}
}

// The guard's failing cases over HTTP: a control character is a 400, an
// unknown account a 404, a missing id a 400 — and none of them renames
// (an empty name is allowed: it asks for the default, already in place).
func TestAccountRenameRefusals(t *testing.T) {
	d := renameDaemon(t)
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()
	cases := []struct {
		body string
		want int
	}{
		{`{"account_id":"acct-ali_gmail.com","label":"x\u001b[31m"}`, http.StatusBadRequest},
		{`{"account_id":"acct-ali_gmail.com","label":""}`, http.StatusOK}, // empty: the default, which it already has
		{`{"account_id":"acct-nobody","label":"Work"}`, http.StatusNotFound},
		{`{"account_id":"acct-ali_gmail.com","label":"ali@outlook.com"}`, http.StatusConflict},
		{`{"account_id":"acct-ali_gmail.com","label":"a name that runs well past the cap"}`, http.StatusBadRequest},
		{`{"account_id":"acct-ali_gmail.com"}`, http.StatusBadRequest}, // no label: never a silent reset
		{`{"label":"Work"}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	}
	for _, c := range cases {
		resp := authedJSON(t, srv, d.authToken, "/v1/accounts/rename", c.body)
		_ = resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s = %d, want %d", c.body, resp.StatusCode, c.want)
		}
	}
	accs, _ := d.Store.Accounts()
	for _, a := range accs {
		if a.Label != "ali" {
			t.Fatalf("a refused rename changed the registry: %+v", accs)
		}
	}
}
