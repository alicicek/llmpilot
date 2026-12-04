package switcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicicek/llmpilot/internal/claudecfg"
	"github.com/alicicek/llmpilot/internal/store"
)

func renameFixture(t *testing.T) (*Switcher, *store.Store) {
	t.Helper()
	st := store.At(t.TempDir())
	if err := st.SaveAccounts([]store.Account{
		{ID: "acct-ali_gmail.com", Label: "ali", Email: "ali@gmail.com", ConfigDir: "/c", KeychainService: "svc"},
		{ID: "acct-ali_outlook.com", Label: "ali", Email: "ali@outlook.com", ConfigDir: "/c", KeychainService: "svc"},
	}); err != nil {
		t.Fatal(err)
	}
	return &Switcher{Registry: st}, st
}

// A rename changes the name and nothing else, on that account only.
func TestRenameChangesOnlyTheLabel(t *testing.T) {
	s, st := renameFixture(t)
	got, err := s.Rename(context.Background(), "acct-ali_outlook.com", "  Work   laptop ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Label != "Work laptop" {
		t.Fatalf("label = %q, want the trimmed, single-spaced name", got.Label)
	}
	accs, _ := st.Accounts()
	want := []store.Account{
		{ID: "acct-ali_gmail.com", Label: "ali", Email: "ali@gmail.com", ConfigDir: "/c", KeychainService: "svc"},
		{ID: "acct-ali_outlook.com", Label: "Work laptop", Email: "ali@outlook.com", ConfigDir: "/c", KeychainService: "svc"},
	}
	if len(accs) != 2 || accs[0] != want[0] || accs[1] != want[1] {
		t.Fatalf("registry = %+v, want %+v", accs, want)
	}
}

// An empty name asks for the default back.
func TestRenameToEmptyRestoresTheDefault(t *testing.T) {
	s, _ := renameFixture(t)
	if _, err := s.Rename(context.Background(), "acct-ali_gmail.com", "Personal"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Rename(context.Background(), "acct-ali_gmail.com", "   ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Label != "ali" {
		t.Fatalf("label = %q, want the email's first part", got.Label)
	}
}

// The guard's failing cases: a name that would put an escape sequence in a
// terminal, an over-long one, and an account that isn't there — each
// refused, the registry untouched.
func TestRenameRefusals(t *testing.T) {
	cases := []struct {
		name, id, label string
		want            error
	}{
		{"escape sequence", "acct-ali_gmail.com", "work\x1b[31m", ErrBadLabel},
		{"bell", "acct-ali_gmail.com", "work\a", ErrBadLabel},
		{"right-to-left override", "acct-ali_gmail.com", "work\u202egnp", ErrBadLabel},
		{"invalid utf-8", "acct-ali_gmail.com", "work\xff", ErrBadLabel},
		{"too long", "acct-ali_gmail.com", strings.Repeat("a", MaxLabelLen+1), ErrBadLabel},
		{"another account's email", "acct-ali_gmail.com", "Ali@Outlook.com", ErrLabelTaken},
		{"another account's id", "acct-ali_gmail.com", "acct-ali_outlook.com", ErrLabelTaken},
		{"unknown account", "acct-nobody", "Work", ErrNoSuchAccount},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, st := renameFixture(t)
			if _, err := s.Rename(context.Background(), c.id, c.label); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			accs, _ := st.Accounts()
			for _, a := range accs {
				if a.Label != "ali" {
					t.Fatalf("a refused rename changed the registry: %+v", accs)
				}
			}
		})
	}
}

// A newline is whitespace, not a second line: it folds to a space.
func TestCleanLabelFoldsWhitespace(t *testing.T) {
	got, err := CleanLabel("Work\n\tlaptop")
	if err != nil || got != "Work laptop" {
		t.Fatalf("CleanLabel = %q, %v", got, err)
	}
	if _, err := CleanLabel(strings.Repeat("é", MaxLabelLen)); err != nil {
		t.Fatalf("the cap counts characters, not bytes: %v", err)
	}
	// An emoji built with a joiner is a name, not an attack.
	if got, err := CleanLabel("Work \U0001F468\u200d\U0001F4BB"); err != nil || got != "Work \U0001F468\u200d\U0001F4BB" {
		t.Fatalf("joined emoji = %q, %v", got, err)
	}
}

// An account's own email is a fine name for it, and two accounts may share
// a name: the email under each tells them apart.
func TestRenameAllowsItsOwnEmailAndASharedName(t *testing.T) {
	s, _ := renameFixture(t)
	if _, err := s.Rename(context.Background(), "acct-ali_gmail.com", "ali@gmail.com"); err != nil {
		t.Fatalf("own email: %v", err)
	}
	if _, err := s.Rename(context.Background(), "acct-ali_gmail.com", "ali"); err != nil {
		t.Fatalf("shared name: %v", err)
	}
}

// Adding an account again without naming it (a fresh sign-in) keeps the
// name it was given; only an account llmpilot hasn't met gets the default.
func TestAddingAnAccountAgainKeepsItsName(t *testing.T) {
	t.Setenv("LLMPILOT_TEST", "1")
	root := t.TempDir()
	cfgDir := filepath.Join(root, "claude-a")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := claudecfg.DirAt(cfgDir)
	if err := os.WriteFile(dir.ConfigJSONPath(),
		[]byte(`{"oauthAccount":{"emailAddress":"here@example.dev"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fk := newFakeKeychain()
	if err := fk.keychain().Set(context.Background(), dir.KeychainService(), "tester", credJSON("token-a")); err != nil {
		t.Fatal(err)
	}
	st := store.At(filepath.Join(root, "llmpilot"))
	sw := &Switcher{Dir: dir, Keychain: fk.keychain(), Registry: st, KeychainAccount: "tester"}
	noLogin := func(context.Context, []string, string, ...string) error {
		t.Fatal("an existing session must not log in again")
		return nil
	}

	first, err := sw.AddAccount(context.Background(), dir, "", noLogin, "")
	if err != nil {
		t.Fatal(err)
	}
	if first.Account.Label != "here" {
		t.Fatalf("first add label = %q, want the default", first.Account.Label)
	}
	if _, err := sw.Rename(context.Background(), first.Account.ID, "Work"); err != nil {
		t.Fatal(err)
	}
	again, err := sw.AddAccount(context.Background(), dir, "", noLogin, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Account.Label != "Work" {
		t.Fatalf("re-add label = %q, want the name it was given", again.Account.Label)
	}
	named, err := sw.AddAccount(context.Background(), dir, "Side", noLogin, "")
	if err != nil {
		t.Fatal(err)
	}
	if named.Account.Label != "Side" {
		t.Fatalf("an explicit name must still win: %q", named.Account.Label)
	}
}
