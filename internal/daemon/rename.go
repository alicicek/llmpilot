package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/alicicek/llmpilot/internal/switcher"
)

// handleAccountRename gives an account a new name. Display only: the ID,
// the email and the sign-in stay as they are, and an empty name puts the
// default back. The new name rides the state push, so every surface shows
// it at once.
func (d *Daemon) handleAccountRename(w http.ResponseWriter, r *http.Request) {
	if !d.requireAuth(w, r) {
		return
	}
	if d.Rename == nil {
		httpError(w, http.StatusNotImplemented, errors.New("renaming not wired"))
		return
	}
	if !requireJSON(w, r) {
		return
	}
	// label is a pointer so a body that forgot it is a 400, not a silent
	// reset to the default name; "" asks for that reset on purpose.
	var req struct {
		AccountID string  `json:"account_id"`
		Label     *string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.AccountID == "" || req.Label == nil {
		httpError(w, http.StatusBadRequest, errors.New(`body must be {"account_id": "<id>", "label": "<name>"}`))
		return
	}
	acct, err := d.Rename(r.Context(), req.AccountID, *req.Label)
	switch {
	case errors.Is(err, switcher.ErrLabelTaken):
		httpError(w, http.StatusConflict, sentence("That name is another account's email. Pick a different one."))
		return
	case errors.Is(err, switcher.ErrLabelTooLong):
		httpError(w, http.StatusBadRequest, sentence(fmt.Sprintf("That name is too long. Keep it to %d characters or fewer.", switcher.MaxLabelLen)))
		return
	case errors.Is(err, switcher.ErrBadLabel):
		httpError(w, http.StatusBadRequest, sentence("That name has a character llmpilot can't show. Take it out and try again."))
		return
	case errors.Is(err, switcher.ErrNoSuchAccount):
		httpError(w, http.StatusNotFound, sentence("That account is no longer in llmpilot."))
		return
	case err != nil:
		httpError(w, http.StatusInternalServerError, err)
		return
	}
	d.notify(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{"account_id": acct.ID, "label": acct.Label})
}
