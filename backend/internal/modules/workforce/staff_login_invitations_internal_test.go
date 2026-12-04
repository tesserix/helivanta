package workforce

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"gorm.io/gorm"
)

// Every refusal uses the copy approved in #1948 §10, and a foreign record
// answers 404 exactly like a missing one.
func TestStaffInvitationErrorsUseApprovedCopy(t *testing.T) {
	for _, tc := range []struct {
		name          string
		err           error
		status        int
		code, message string
		retryAfter    string
	}{
		{"stale sign-in", authz.ErrScopedCredentialRevoked, 401, "fresh_auth_required", "Sign in again to invite staff", ""},
		{"not an administrator", authz.ErrScopedCommandDenied, 403, "forbidden", "You can't invite this staff member", ""},
		{"foreign record", gorm.ErrRecordNotFound, 404, "not_found", "You can't invite this staff member", ""},
		{"missing invitation", staffclient.ErrNotFound, 404, "not_found", "You can't invite this staff member", ""},
		{"email in use", staffclient.ErrContactInUse, 409, "contact_in_use", "This email already has an account or invitation in this workspace", ""},
		{"live invitation or link", platform.ErrStaffInvitationExists, 409, "invitation_exists", "This staff member already has an invitation or account link", ""},
		// L1: a stale staff version is not "already has an invitation".
		{"staff changed", fmt.Errorf("%w: %w", platform.ErrStaffInvitationStaffChanged, staffclient.ErrConflict), 409, "staff_changed", "Staff changed since you opened this form. Reload before saving.", ""},
		{"Helivanta budget", platform.StaffInvitationLimited{RetryAfter: 90 * time.Second}, 429, "rate_limited", "Too many invitations. Try again later", "90"},
		{"owner resend limit", staffclient.RateLimitError{RetryAfterSeconds: 60}, 429, "resend_limited", "Wait before sending another invitation", "60"},
		{"uncertain", errors.Join(staffclient.ErrUnavailable, errors.New("timeout")), 503, "invitation_unconfirmed", "We couldn't confirm the invitation was sent. We'll keep checking. Don't invite them again.", ""},
		// L2: before anything is stored, the answer is not the uncertain one.
		{"nothing retained", fmt.Errorf("%w: %w", platform.ErrStaffInvitationNotRetained, staffclient.ErrUnavailable), 503, "invitation_unavailable", "Something went wrong. Try again.", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			staffInvitationError(c, tc.err)
			require.Equal(t, tc.status, w.Code)
			var body struct{ Error, Message string }
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, tc.code, body.Error)
			require.Equal(t, tc.message, body.Message)
			require.Equal(t, tc.retryAfter, w.Header().Get("Retry-After"))
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		})
	}
}

// L5: Give access refusals say so; the other copy is the invitation's.
func TestStaffInvitationAdmissionRefusalsUseGiveAccessCopy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"not an administrator or a failed condition", authz.ErrScopedCommandDenied, 403, "forbidden"},
		{"foreign or inactive record", gorm.ErrRecordNotFound, 404, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			staffInvitationAccessError(c, tc.err)
			require.Equal(t, tc.status, w.Code)
			var body struct{ Error, Message string }
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, tc.code, body.Error)
			require.Equal(t, "You can't give this person access", body.Message)
		})
	}
	// Other answers keep the invitation copy.
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	staffInvitationAccessError(c, authz.ErrScopedCredentialRevoked)
	require.Equal(t, 401, w.Code)
	require.Contains(t, w.Body.String(), "Sign in again to invite staff")
}
