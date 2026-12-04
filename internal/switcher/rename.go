package switcher

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alicicek/llmpilot/internal/store"
)

// MaxLabelLen caps an account's name, in characters (code points): a menu
// bar row has room for about this much beside the account's status, and
// the status line cuts its whole phrase at 40.
const MaxLabelLen = 24

// ErrNoSuchAccount marks a rename of an account the registry doesn't hold.
var ErrNoSuchAccount = errors.New("no such account")

// ErrBadLabel marks a name the registry refuses to store; the two below
// say why, and both match it.
var (
	ErrBadLabel         = errors.New("name not allowed")
	ErrLabelTooLong     = fmt.Errorf("%w: longer than %d characters", ErrBadLabel, MaxLabelLen)
	ErrLabelUnprintable = fmt.Errorf("%w: it has a character that can't be shown", ErrBadLabel)
	ErrLabelTaken       = fmt.Errorf("%w: it is another account's email or ID", ErrBadLabel)
)

// CleanLabel trims a name the user typed and refuses what must never reach
// a terminal: a label is printed raw into the status line, so a control
// character there is an escape sequence in someone's shell. Empty is
// allowed — it asks for the default name back.
func CleanLabel(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", ErrLabelUnprintable
	}
	s = strings.Join(strings.Fields(s), " ")
	for _, r := range s {
		// The two joiners are format characters too, but emoji and several
		// scripts are built with them and neither can move a cursor or
		// reorder text.
		if r == '\u200c' || r == '\u200d' {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError {
			return "", ErrLabelUnprintable
		}
	}
	if utf8.RuneCountInString(s) > MaxLabelLen {
		return "", ErrLabelTooLong
	}
	return s, nil
}

// Rename gives a registered account a new name. The name is display only:
// the account's ID, email and sign-in are untouched, and an empty name puts
// the default (the email's first part) back. A name that is another
// account's email or ID is refused: `llmpilot switch <name>` matches all
// three, and the wrong account would answer. It holds the backups lock, as
// the add, move and adopt paths do around their registry writes.
func (s *Switcher) Rename(ctx context.Context, id, label string) (store.Account, error) {
	label, err := CleanLabel(label)
	if err != nil {
		return store.Account{}, err
	}
	if s.Registry == nil {
		return store.Account{}, ErrNoSuchAccount
	}
	bl, err := s.acquireBackupsLock(ctx)
	if err != nil {
		return store.Account{}, err
	}
	defer releaseLock(bl)

	accs, err := s.Registry.Accounts()
	if err != nil {
		return store.Account{}, err
	}
	for _, other := range accs {
		if other.ID != id && label != "" && (strings.EqualFold(label, other.Email) || strings.EqualFold(label, other.ID)) {
			return store.Account{}, ErrLabelTaken
		}
	}
	for i := range accs {
		if accs[i].ID != id {
			continue
		}
		if label == "" {
			label = labelFromEmail(accs[i].Email)
		}
		if accs[i].Label == label {
			return accs[i], nil
		}
		accs[i].Label = label
		if err := s.Registry.SaveAccounts(accs); err != nil {
			return store.Account{}, err
		}
		return accs[i], nil
	}
	return store.Account{}, ErrNoSuchAccount
}
