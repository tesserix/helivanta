package workforce

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"github.com/tesserix/onboarding-service/api/staffcontract"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Sign-in invitations (#1948). Workforce owns the Staff record and the
// routes; IAM owns the ledger, the identity-owner calls and membership.
func registerStaffLoginInvitations(root *platform.Router, kind string, permission authz.Permission, h *handlers) {
	base := "/:" + kind + "/staff/:id/login-invitations"
	root.PUT(base+"/:invitation", permission, h.inviteStaff)
	platform.ListRoute(root, base, permission, h.staffInvitations)
	root.PUT(base+"/:invitation/deliveries/:delivery", permission, h.resendStaffInvitation)
	root.POST(base+"/:invitation/cancellation", permission, h.cancelStaffInvitation)
	root.POST(base+"/:invitation/admission", permission, h.giveStaffInvitationAccess)
}

// StaffInvitationTargets reads an invitation's Staff record for IAM under one
// actor's manager access, the same scoped checks as the reset's target read.
func (m *Module) StaffInvitationTargets(db *tenantdb.DB) platform.StaffInvitationTargets {
	return &handlers{db: db}
}

func (h *handlers) InvitationTarget(ctx context.Context, tenant, actor string, scope platform.StaffMFARecoveryScope, action string) (platform.StaffInvitationTarget, error) {
	var target platform.StaffInvitationTarget
	if h.db == nil || scope.EmployerID == uuid.Nil || scope.StaffID == uuid.Nil || !validLoginSubject(actor) || action == "" {
		return target, staffclient.ErrUnavailable
	}
	p := authn.Principal{TenantID: tenant, Subject: actor}
	root := establishment{kind: scope.EmployerKind, id: scope.EmployerID}
	err := h.transaction(ctx, p, root.id, func(tx *gorm.DB) error {
		if err := root.requireKind(tx, tenant); err != nil {
			return err
		}
		if err := lockDirectoryManager(tx, p, root.id); err != nil {
			return err
		}
		if err := tx.Exec(`SELECT set_config('app.workforce_login_link_access','authorized',true)`).Error; err != nil {
			return err
		}
		var person struct {
			Version          int64
			EmploymentStatus string
		}
		if err := tx.Table("workforce_staff").Clauses(clause.Locking{Strength: "SHARE"}).Select("version,employment_status").Where("tenant_id=? AND hospital_id=? AND id=?", tenant, root.id, scope.StaffID).Take(&person).Error; err != nil {
			return err
		}
		var held bool
		if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM workforce_login_links WHERE tenant_id=? AND hospital_id=? AND staff_id=? AND status IN('pending','active'))`, tenant, root.id, scope.StaffID).Scan(&held).Error; err != nil {
			return err
		}
		target = platform.StaffInvitationTarget{StaffVersion: person.Version, Active: person.EmploymentStatus == "active", LinkHeld: held}
		return tx.Exec(`INSERT INTO workforce_audit(tenant_id,hospital_id,actor_subject,action,resource_id,changes) VALUES(?,?,?,?,?,'{}'::jsonb)`, tenant, root.id, actor, action, scope.StaffID).Error
	})
	return target, err
}

// staffInvitationRoute is the verified actor and Staff route shared with the
// authenticator reset: a fresh session, the exact expected tenant and
// subject, and canonical identifiers. Anything else is 404.
func staffInvitationRoute(c *gin.Context) (authn.Principal, platform.StaffMFARecoveryScope, uuid.UUID, uuid.UUID, bool) {
	var scope platform.StaffMFARecoveryScope
	p, root, staff, ok := staffRouteScope(c)
	if !ok {
		return p, scope, uuid.Nil, uuid.Nil, false
	}
	scope = platform.StaffMFARecoveryScope{EmployerKind: root.kind, EmployerID: root.id, StaffID: staff}
	invitation, delivery := uuid.Nil, uuid.Nil
	for name, target := range map[string]*uuid.UUID{"invitation": &invitation, "delivery": &delivery} {
		raw := c.Param(name)
		if raw == "" {
			continue
		}
		id, err := uuid.Parse(raw)
		if err != nil || id.Version() != 7 || id.Variant() != uuid.RFC4122 || id.String() != raw {
			respond.Error(c, 404, "not_found", "You can't invite this staff member")
			return p, scope, uuid.Nil, uuid.Nil, false
		}
		*target = id
	}
	return p, scope, invitation, delivery, true
}

type staffInvitationBody struct {
	Email                string `json:"email"`
	GivenName            string `json:"given_name"`
	FamilyName           string `json:"family_name"`
	ExpectedStaffVersion *int64 `json:"expected_staff_version"`
}

type staffResendBody struct {
	ExpectedVersion *int64 `json:"expected_version"`
}

// strictBody reads one bounded JSON object with no unknown fields and no query.
func strictBody(c *gin.Context, into any) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		respond.Error(c, 415, "invalid_request", "You can't invite this staff member")
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil || c.Request.URL.RawQuery != "" || c.Request.URL.ForceQuery {
		respond.Error(c, 400, "invalid_request", "You can't invite this staff member")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(into) != nil || decoder.Decode(new(any)) != io.EOF {
		respond.Error(c, 400, "invalid_request", "You can't invite this staff member")
		return false
	}
	return true
}

func (h *handlers) inviteStaff(c *gin.Context) {
	p, scope, invitation, _, ok := staffInvitationRoute(c)
	if !ok {
		return
	}
	var body staffInvitationBody
	if !strictBody(c, &body) {
		return
	}
	// The identity owner's own contact decoder: Helivanta invents no rules.
	contact, err := json.Marshal(map[string]string{"email": body.Email, "given_name": body.GivenName, "family_name": body.FamilyName, "reason": "x"})
	if err != nil || body.ExpectedStaffVersion == nil || *body.ExpectedStaffVersion < 1 {
		respond.Error(c, 400, "invalid_request", "You can't invite this staff member")
		return
	}
	if _, err = staffcontract.DecodeStaffContact(contact); err != nil {
		respond.Error(c, 400, "invalid_request", "You can't invite this staff member")
		return
	}
	if h.staffLoginInvitations == nil {
		staffInvitationError(c, platform.ErrStaffInvitationNotRetained)
		return
	}
	view, err := h.staffLoginInvitations.Invite(c.Request.Context(), p, scope, invitation, platform.StaffLoginInvitationInput{Email: body.Email, GivenName: body.GivenName, FamilyName: body.FamilyName, ExpectedStaffVersion: *body.ExpectedStaffVersion})
	if err != nil {
		staffInvitationError(c, err)
		return
	}
	respond.Accepted(c, view)
}

func (h *handlers) resendStaffInvitation(c *gin.Context) {
	p, scope, invitation, delivery, ok := staffInvitationRoute(c)
	if !ok {
		return
	}
	var body staffResendBody
	if !strictBody(c, &body) {
		return
	}
	if body.ExpectedVersion == nil || *body.ExpectedVersion < 1 {
		respond.Error(c, 400, "invalid_request", "You can't invite this staff member")
		return
	}
	if h.staffLoginInvitations == nil {
		staffInvitationError(c, platform.ErrStaffInvitationNotRetained)
		return
	}
	view, err := h.staffLoginInvitations.Resend(c.Request.Context(), p, scope, invitation, delivery, *body.ExpectedVersion)
	if err != nil {
		staffInvitationError(c, err)
		return
	}
	respond.OK(c, view)
}

// followUpStaffInvitation runs one expected-version command on an invitation:
// cancellation and admission share the strict body and the answer.
func (h *handlers) followUpStaffInvitation(c *gin.Context, fail func(*gin.Context, error), run func(p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, version int64) (platform.StaffLoginInvitation, error)) {
	p, scope, invitation, _, ok := staffInvitationRoute(c)
	if !ok {
		return
	}
	var body staffResendBody
	if !strictBody(c, &body) {
		return
	}
	if body.ExpectedVersion == nil || *body.ExpectedVersion < 1 {
		respond.Error(c, 400, "invalid_request", "You can't invite this staff member")
		return
	}
	if h.staffLoginInvitations == nil {
		fail(c, platform.ErrStaffInvitationNotRetained)
		return
	}
	view, err := run(p, scope, invitation, *body.ExpectedVersion)
	if err != nil {
		fail(c, err)
		return
	}
	respond.OK(c, view)
}

func (h *handlers) cancelStaffInvitation(c *gin.Context) {
	h.followUpStaffInvitation(c, staffInvitationError, func(p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, version int64) (platform.StaffLoginInvitation, error) {
		return h.staffLoginInvitations.Cancel(c.Request.Context(), p, scope, id, version)
	})
}

func (h *handlers) giveStaffInvitationAccess(c *gin.Context) {
	h.followUpStaffInvitation(c, staffInvitationAccessError, func(p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, version int64) (platform.StaffLoginInvitation, error) {
		return h.staffLoginInvitations.GiveAccess(c.Request.Context(), p, scope, id, version)
	})
}

func (h *handlers) staffInvitations(c *gin.Context, page pagination.Params) ([]platform.StaffLoginInvitation, error) {
	p, scope, _, _, ok := staffInvitationRoute(c)
	if !ok {
		return nil, nil
	}
	if h.staffLoginInvitations == nil {
		staffInvitationError(c, platform.ErrStaffInvitationNotRetained)
		return nil, nil
	}
	rows, err := h.staffLoginInvitations.List(c.Request.Context(), p, scope, page)
	if err != nil {
		staffInvitationError(c, err)
		return nil, nil
	}
	return rows, nil
}

// staffInvitationAccessError is Give access's answer: a refusal says it is the
// giving of access that is refused (#1948 §10). Every other answer is the
// invitation's.
func staffInvitationAccessError(c *gin.Context, err error) {
	if p, ok := authn.PrincipalFrom(c); ok && !time.Now().Before(p.IdleDeadline) {
		err = authz.ErrScopedCredentialRevoked
	}
	switch {
	case errors.Is(err, authz.ErrScopedCommandDenied):
		c.Header("Cache-Control", "no-store")
		respond.Error(c, 403, "forbidden", "You can't give this person access")
	case errors.Is(err, staffclient.ErrNotFound), errors.Is(err, gorm.ErrRecordNotFound):
		c.Header("Cache-Control", "no-store")
		respond.Error(c, 404, "not_found", "You can't give this person access")
	default:
		staffInvitationError(c, err)
	}
}

// staffInvitationError uses the copy approved for Workforce (#1948 §10). A
// 404 never says whether the Staff record or invitation exists.
func staffInvitationError(c *gin.Context, err error) {
	if p, ok := authn.PrincipalFrom(c); ok && !time.Now().Before(p.IdleDeadline) {
		err = authz.ErrScopedCredentialRevoked
	}
	c.Header("Cache-Control", "no-store")
	var limited platform.StaffInvitationLimited
	var ownerLimited staffclient.RateLimitError
	switch {
	case errors.Is(err, authz.ErrScopedCredentialRevoked):
		respond.Error(c, 401, "fresh_auth_required", "Sign in again to invite staff")
	case errors.Is(err, authz.ErrScopedCommandDenied):
		respond.Error(c, 403, "forbidden", "You can't invite this staff member")
	case errors.Is(err, staffclient.ErrNotFound), errors.Is(err, gorm.ErrRecordNotFound):
		respond.Error(c, 404, "not_found", "You can't invite this staff member")
	case errors.Is(err, staffclient.ErrContactInUse):
		respond.Error(c, 409, "contact_in_use", "This email already has an account or invitation in this workspace")
	case errors.Is(err, platform.ErrStaffInvitationStaffChanged):
		respond.Error(c, 409, "staff_changed", "Staff changed since you opened this form. Reload before saving.")
	case errors.Is(err, platform.ErrStaffInvitationExists), errors.Is(err, staffclient.ErrConflict):
		respond.Error(c, 409, "invitation_exists", "This staff member already has an invitation or account link")
	case errors.As(err, &limited):
		c.Header("Retry-After", strconv.Itoa(int(limited.RetryAfter.Seconds())))
		respond.Error(c, 429, "rate_limited", "Too many invitations. Try again later")
	case errors.As(err, &ownerLimited):
		c.Header("Retry-After", strconv.Itoa(ownerLimited.RetryAfterSeconds))
		respond.Error(c, 429, "resend_limited", "Wait before sending another invitation")
	case errors.Is(err, staffclient.ErrInvalid):
		respond.Error(c, 400, "invalid_request", "You can't invite this staff member")
	case errors.Is(err, platform.ErrStaffInvitationNotRetained):
		// Nothing was stored, so nothing is on its way (#1948 review L2). The
		// product's existing generic retry copy, not the uncertain message.
		respond.Error(c, 503, "invitation_unavailable", "Something went wrong. Try again.")
	default:
		respond.Error(c, 503, "invitation_unconfirmed", "We couldn't confirm the invitation was sent. We'll keep checking. Don't invite them again.")
	}
}
