package customeronboarding

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform"
)

// SessionParker parks a password-verified sign-in session for the account a
// setup step has just given a password (#1778). IAM implements it; this
// package only hands over the account and sets the returned cookie.
type SessionParker interface {
	ParkSetupSession(ctx context.Context, userID, orgID, password string) (*http.Cookie, error)
}

// SetSessionParker wires the parker after IAM's login handlers exist.
func (h *Handlers) SetSessionParker(p SessionParker) { h.parker = p }

// InvitationAdmitter admits the account behind a completed Workforce
// invitation (#1948 D4). IAM implements it.
type InvitationAdmitter interface {
	Admit(ctx context.Context, subject, organization string) (platform.StaffInvitationAdmission, error)
}

// SetInvitationAdmitter wires IAM's invitation ledger.
func (h *Handlers) SetInvitationAdmitter(a InvitationAdmitter) { h.admitter = a }

// workspaceAccessHeader tells the acceptance page that the invitation can no
// longer give access, without changing the owner's strict receipt.
const workspaceAccessHeader = "Helivanta-Workspace-Access"

// continueAfterSetup admits a completed invitation, then parks the sign-in
// session (#1778) only when the account can now sign in here. An account no
// invitation names keeps the previous behaviour. An invitation that cannot
// admit any more answers pending and parks nothing; anything not yet settled
// parks nothing either, and the page signs in the ordinary way.
func (h *Handlers) continueAfterSetup(c *gin.Context, userID, orgID, password string) {
	outcome := platform.StaffInvitationNone
	if h.admitter != nil && userID != "" && orgID != "" {
		var err error
		outcome, err = h.admitter.Admit(c.Request.Context(), userID, orgID)
		if err != nil {
			slog.WarnContext(c.Request.Context(), "setup invitation admission unavailable", "stage", "admit")
			return
		}
	}
	switch outcome {
	case platform.StaffInvitationPending:
		c.Header(workspaceAccessHeader, "pending")
	case platform.StaffInvitationNone, platform.StaffInvitationAdmitted:
		h.parkSetupSession(c, userID, orgID, password)
	}
}

// parkSetupSession is a shortcut, never a requirement (#1778 spec D5): any
// failure leaves setup successful, sets no cookie, and the page signs in the
// ordinary way. Only the stage is logged.
func (h *Handlers) parkSetupSession(c *gin.Context, userID, orgID, password string) {
	if h.parker == nil || password == "" || userID == "" || orgID == "" {
		return
	}
	cookie, err := h.parker.ParkSetupSession(c.Request.Context(), userID, orgID, password)
	if err != nil || cookie == nil {
		slog.WarnContext(c.Request.Context(), "setup sign-in continuation unavailable", "stage", "park")
		return
	}
	http.SetCookie(c.Writer, cookie)
}

// ownerOrganization is the native organisation of a signup owner, whose
// subject is always owner-<tenant> in helivanta-<tenant>.
func ownerOrganization(userID string) string {
	tenant, ok := strings.CutPrefix(userID, "owner-")
	if !ok || uuid.Validate(tenant) != nil {
		return ""
	}
	return "helivanta-" + tenant
}
