package workforce

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	workforcecontract "github.com/tesserix/helivanta/internal/modules/workforce/contract"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A sole owner's admitted link (ADR-0044 ORG-D7) is stored `active` at version 2, so
// every effect consumer treats it as current; it reads as provisional_active until a
// different reviewer decides it (version 3).
const loginLinkColumns = "id,staff_id,subject,CASE WHEN status='active' AND authorization_mode='single_owner_provisional' AND version=2 THEN 'provisional_active' ELSE status END AS status,version,proposed_by_subject,proposal_reason,actor_subject,reason,created_at,updated_at"

const provisionalLinkStatus = "provisional_active"

var errLoginLinkConflict = errors.New("login link state changed or command was reused")

func (l loginLink) PageKey() (time.Time, uuid.UUID)        { return l.CreatedAt, l.ID }
func (l loginLinkHistory) PageKey() (time.Time, uuid.UUID) { return l.CreatedAt, l.ID }

func loginLinkScope(c *gin.Context) (authn.Principal, uuid.UUID, uuid.UUID, bool) {
	p, hospital, ok := scope(c)
	if !ok {
		return p, hospital, uuid.Nil, false
	}
	set, _ := authz.PermissionsFrom(c)
	if !set.Has(PermLoginLinkManage) && !set.Has(PermLoginLinkReview) {
		respond.Forbidden(c, "Account link access is required")
		return p, hospital, uuid.Nil, false
	}
	if expected := c.Request.Header.Values("X-Helivanta-Expected-Tenant"); len(expected) > 0 {
		if len(expected) != 1 || expected[0] != p.TenantID {
			respond.NotFound(c, "staff account link")
			return p, hospital, uuid.Nil, false
		}
	}
	staff, err := uuid.Parse(c.Param("id"))
	if err != nil || staff == uuid.Nil {
		respond.NotFound(c, "staff")
		return p, hospital, uuid.Nil, false
	}
	return p, hospital, staff, true
}

func loginLinkID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("link"))
	if err != nil || id.Version() != 7 {
		respond.NotFound(c, "staff account link")
		return uuid.Nil, false
	}
	return id, true
}

func validLoginSubject(subject string) bool {
	return validBenefitText(subject, 1, 200) && !strings.ContainsAny(subject, "*#:") && strings.IndexFunc(subject, unicode.IsSpace) < 0
}

func (h *handlers) loginCandidate(c *gin.Context, p authn.Principal, subject string) bool {
	if h.roles == nil {
		respond.Error(c, 503, "identity_unavailable", "Account membership is temporarily unavailable")
		return false
	}
	roles, err := h.roles.ListRoles(c.Request.Context(), subject)
	if err != nil {
		respond.Error(c, 503, "identity_unavailable", "Account membership is temporarily unavailable")
		return false
	}
	for _, role := range roles {
		if role.TenantID == p.TenantID {
			return true
		}
	}
	respond.NotFound(c, "account")
	return false
}

func (h *handlers) loginLinkTransaction(c *gin.Context, p authn.Principal, hospital, staffID uuid.UUID, command string, fn func(*gorm.DB, staff) error) error {
	root := establishment{kind: hospitalEstablishmentKind, id: hospital}
	return h.withAccountLinkAuthority(c, p, root, staffID, command, func(commandCtx context.Context, source *authz.GovernanceSourceEvidence) error {
		return h.transaction(commandCtx, p, hospital, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.workforce_login_link_access','authorized',true),set_config('app.workforce_login_link_command',?,true)`, command).Error; err != nil {
				return err
			}
			if source == nil {
				if err := requireStaffAccess(tx, p.TenantID, hospital, true); err != nil {
					return err
				}
			} else if err := prepareLoginReviewPurpose(c, tx, p, root, staffID, command, *source); err != nil {
				return err
			}
			if command != "" {
				if err := tx.Exec(`SELECT workforce_lock_supervision(?::uuid,?::uuid)`, p.TenantID, hospital).Error; err != nil {
					return err
				}
			}
			query := tx.Table("workforce_staff").Select(staffColumns).Where("tenant_id=? AND hospital_id=? AND id=?", p.TenantID, hospital, staffID)
			if source != nil {
				query = query.Select("id,employment_status,version").Clauses(clause.Locking{Strength: "SHARE"})
			} else if command != "" {
				query = query.Clauses(clause.Locking{Strength: "UPDATE"})
			}
			var person staff
			if err := query.Take(&person).Error; err != nil {
				return err
			}
			return fn(tx, person)
		})
	})
}

func loadLoginLink(tx *gorm.DB, p authn.Principal, hospital, staffID, id uuid.UUID) (loginLink, error) {
	var row loginLink
	err := tx.Table("workforce_login_links").Select(loginLinkColumns).Where("tenant_id=? AND hospital_id=? AND staff_id=? AND id=?", p.TenantID, hospital, staffID, id).Take(&row).Error
	return row, err
}

func (h *handlers) publishLoginLink(tx *gorm.DB, p authn.Principal, hospital uuid.UUID, row loginLink) error {
	var kind string
	if err := tx.Table("workforce_hospitals").Select("establishment_kind").Where("tenant_id=? AND id=?", p.TenantID, hospital).Take(&kind).Error; err != nil {
		return err
	}
	if kind == pharmacyEstablishmentKind || kind == supplierEstablishmentKind {
		data, err := json.Marshal(workforcecontract.IndependentLoginLinkChangedData{EmployerKind: kind, EmployerID: hospital.String(), StaffID: row.StaffID.String(), LinkID: row.ID.String(), Version: row.Version, Status: row.Status})
		if err != nil {
			return err
		}
		return h.bus.Publish(tx, workforcecontract.SubjectIndependentLoginLinkChanged, events.Event{Type: workforcecontract.SubjectIndependentLoginLinkChanged, Version: 1, TenantID: p.TenantID, Data: data})
	}
	if kind != hospitalEstablishmentKind {
		return gorm.ErrRecordNotFound
	}

	status := row.Status
	if status == provisionalLinkStatus {
		// The event carries the stored status: a provisional link is in effect.
		status = "active"
	}
	data, err := json.Marshal(workforcecontract.LoginLinkChangedData{HospitalID: hospital.String(), StaffID: row.StaffID.String(), LinkID: row.ID.String(), Version: row.Version, Status: status})
	if err != nil {
		return err
	}
	return h.bus.Publish(tx, LoginLinkChanged, events.Event{Type: LoginLinkChanged, Version: 1, TenantID: p.TenantID, Data: data})
}

func respondLoginLinkError(c *gin.Context, err error) {
	if errors.Is(err, authz.ErrScopedCommandDenied) {
		respond.Forbidden(c, "A current owner or account-link review source is required")
		return
	}
	if errors.Is(err, authz.ErrScopedCredentialRevoked) {
		respond.Error(c, 401, "session_expired", "Sign in again before continuing.")
		return
	}
	if errors.Is(err, authz.ErrScopedAuthorizationUnavailable) {
		respond.Error(c, 503, "authority_unavailable", "Account-link authority is temporarily unavailable.")
		return
	}
	if errors.Is(err, authz.ErrGovernanceScopeHidden) {
		respond.NotFound(c, "staff account link")
		return
	}

	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23514" && pg.ConstraintName == "workforce_login_review_independent" {
		respond.Forbidden(c, "A different independent person must review this account link")
		return
	}
	if errors.As(err, &pg) && pg.Code == "23514" && pg.ConstraintName == "workforce_login_generation" {
		respond.Error(c, 409, "employment_generation_changed", "Review the current digital employment generation before creating or approving a new login link.")
		return
	}
	if errors.Is(err, errLoginLinkConflict) || (errors.As(err, &pg) && pg.Code == "23505") {
		respond.Error(c, 409, "link_conflict", "The account link changed. Refresh its history before continuing.")
		return
	}
	respondError(c, err)
}

func (h *handlers) proposeLoginLink(c *gin.Context) {
	p, hospital, staffID, ok := loginLinkScope(c)
	if !ok {
		return
	}
	id, ok := loginLinkID(c)
	if !ok {
		return
	}
	var in loginLinkInput
	if !decode(c, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !validLoginSubject(in.Subject) || !validBenefitText(in.Reason, 1, 500) {
		respond.Error(c, 400, "invalid_request", "Enter a valid account ID and reason")
		return
	}
	if !h.loginCandidate(c, p, in.Subject) {
		return
	}
	var result loginLink
	create := func(tx *gorm.DB, person staff, admission *provisionalAdmission) error {
		current, err := loadLoginLink(tx, p, hospital, staffID, id)
		if err == nil {
			if current.Subject != in.Subject || current.ProposalReason != in.Reason || current.ProposedBySubject != p.Subject {
				return errLoginLinkConflict
			}
			result = current
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if person.EmploymentStatus != "active" {
			return errLoginLinkConflict
		}
		mode := "independent_review"
		if admission != nil {
			mode = "single_owner_provisional"
			if err := tx.Exec(`SELECT set_config('app.workforce_login_provisional_authority',?,true)`, admission.proof).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`INSERT INTO workforce_login_links(tenant_id,hospital_id,staff_id,id,subject,status,version,proposed_by_subject,proposal_reason,actor_subject,reason,authorization_mode) VALUES(?,?,?,?,?,'pending',1,?,?,?,?,?)`, p.TenantID, hospital, staffID, id, in.Subject, p.Subject, in.Reason, p.Subject, in.Reason, mode).Error; err != nil {
			return err
		}
		if admission != nil {
			admitted := tx.Exec(`SELECT set_config('app.workforce_login_link_command','provisional',true)`)
			if admitted.Error == nil {
				admitted = tx.Exec(`UPDATE workforce_login_links SET status='active',version=2,actor_subject=?,reason=? WHERE tenant_id=? AND hospital_id=? AND staff_id=? AND id=? AND status='pending' AND version=1`, p.Subject, in.Reason, p.TenantID, hospital, staffID, id)
			}
			if admitted.Error != nil {
				return admitted.Error
			}
			if admitted.RowsAffected != 1 {
				return errLoginLinkConflict
			}
			if err := admission.record(); err != nil {
				return err
			}
		}
		result, err = loadLoginLink(tx, p, hospital, staffID, id)
		if err != nil {
			return err
		}
		return h.publishLoginLink(tx, p, hospital, result)
	}
	handled, err := h.proposeProvisionalLoginLink(c, p, hospital, staffID, id, in.Subject, create)
	if !handled {
		err = h.loginLinkTransaction(c, p, hospital, staffID, "manage", func(tx *gorm.DB, person staff) error { return create(tx, person, nil) })
	}
	if err != nil {
		respondLoginLinkError(c, err)
		return
	}
	respond.OK(c, result)
}

func (h *handlers) decideLoginLink(c *gin.Context) {
	p, hospital, staffID, ok := loginLinkScope(c)
	if !ok {
		return
	}
	id, ok := loginLinkID(c)
	if !ok {
		return
	}
	var in loginLinkDecisionInput
	if !decode(c, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !validBenefitText(in.Reason, 1, 500) {
		respond.Error(c, 400, "invalid_request", "Enter a reason")
		return
	}
	command := "manage"
	permission := PermLoginLinkManage
	if in.Decision == "approve" || in.Decision == "reject" {
		command = "review"
		permission = PermLoginLinkReview
	}
	set, _ := authz.PermissionsFrom(c)
	if !set.Has(permission) {
		respond.Forbidden(c, "Account link action is not permitted")
		return
	}
	var current loginLink
	err := h.loginLinkTransaction(c, p, hospital, staffID, "", func(tx *gorm.DB, _ staff) error {
		var err error
		current, err = loadLoginLink(tx, p, hospital, staffID, id)
		return err
	})
	if err != nil {
		respondLoginLinkError(c, err)
		return
	}
	if (command == "review" && (current.ProposedBySubject == p.Subject || current.Subject == p.Subject)) || (in.Decision == "withdraw" && current.ProposedBySubject != p.Subject) {
		respond.Forbidden(c, "This action requires a different authorized person")
		return
	}
	if in.Decision == "approve" && !h.loginCandidate(c, p, current.Subject) {
		return
	}
	next := map[string]string{"approve": "active", "reject": "rejected", "withdraw": "withdrawn", "revoke": "revoked"}[in.Decision]
	var result loginLink
	err = h.loginLinkTransaction(c, p, hospital, staffID, command, func(tx *gorm.DB, person staff) error {
		row, err := loadLoginLink(tx, p, hospital, staffID, id)
		if err != nil {
			return err
		}
		if row.Version == *in.ExpectedVersion+1 && row.Status == next && row.ActorSubject == p.Subject && row.Reason == in.Reason {
			result = row
			return nil
		}
		if row.Version != *in.ExpectedVersion || !loginLinkTransition(row.Status, next) {
			return errLoginLinkConflict
		}
		if next == "active" && person.EmploymentStatus != "active" {
			return errLoginLinkConflict
		}
		if err := tx.Exec(`UPDATE workforce_login_links SET status=?,version=version+1,actor_subject=?,reason=? WHERE tenant_id=? AND hospital_id=? AND staff_id=? AND id=?`, next, p.Subject, in.Reason, p.TenantID, hospital, staffID, id).Error; err != nil {
			return err
		}
		result, err = loadLoginLink(tx, p, hospital, staffID, id)
		if err != nil {
			return err
		}
		return h.publishLoginLink(tx, p, hospital, result)
	})
	if err != nil {
		respondLoginLinkError(c, err)
		return
	}
	respond.OK(c, result)
}

func (h *handlers) listLoginLinks(c *gin.Context, params pagination.Params) ([]loginLink, error) {
	p, hospital, staffID, ok := loginLinkScope(c)
	if !ok {
		return nil, nil
	}
	var rows []loginLink
	err := h.loginLinkTransaction(c, p, hospital, staffID, "", func(tx *gorm.DB, _ staff) error {
		if err := tenantdb.ApplyKeyset(tx, params).Table("workforce_login_links").Select(loginLinkColumns).Where("tenant_id=? AND hospital_id=? AND staff_id=?", p.TenantID, hospital, staffID).Find(&rows).Error; err != nil {
			return err
		}
		return loginLinkReadAudit(tx, p, hospital, staffID, "list")
	})
	if err != nil {
		respondLoginLinkError(c, err)
		return nil, nil
	}
	return rows, nil
}

func (h *handlers) loginLinkHistory(c *gin.Context, params pagination.Params) ([]loginLinkHistory, error) {
	p, hospital, staffID, ok := loginLinkScope(c)
	if !ok {
		return nil, nil
	}
	id, ok := loginLinkID(c)
	if !ok {
		return nil, nil
	}
	var rows []loginLinkHistory
	err := h.loginLinkTransaction(c, p, hospital, staffID, "", func(tx *gorm.DB, _ staff) error {
		if _, err := loadLoginLink(tx, p, hospital, staffID, id); err != nil {
			return err
		}
		var mode string
		if err := tx.Table("workforce_login_links").Select("authorization_mode").Where("tenant_id=? AND hospital_id=? AND staff_id=? AND id=?", p.TenantID, hospital, staffID, id).Take(&mode).Error; err != nil {
			return err
		}
		if err := tenantdb.ApplyKeyset(tx, params).Table("workforce_login_link_history").Select("id,version,status,actor_subject,reason,created_at").Where("tenant_id=? AND hospital_id=? AND id=?", p.TenantID, hospital, id).Find(&rows).Error; err != nil {
			return err
		}
		for i := range rows {
			if mode == "single_owner_provisional" && rows[i].Version == 2 && rows[i].Status == "active" {
				rows[i].Status = provisionalLinkStatus
			}
		}
		return loginLinkReadAudit(tx, p, hospital, id, "history")
	})
	if err != nil {
		respondLoginLinkError(c, err)
		return nil, nil
	}
	return rows, nil
}

func loginLinkReadAudit(tx *gorm.DB, p authn.Principal, hospital, id uuid.UUID, kind string) error {
	return tx.Exec(`INSERT INTO workforce_audit(tenant_id,hospital_id,actor_subject,action,resource_id,changes) VALUES(?,?,?,'workforce.login_link.read',?,jsonb_build_object('view',?::text))`, p.TenantID, hospital, p.Subject, id, kind).Error
}

func (h *handlers) revokeInactiveStaffLinks(tx *gorm.DB, p authn.Principal, hospital, staffID uuid.UUID) error {
	if err := tx.Exec(`SELECT set_config('app.workforce_login_link_access','authorized',true),set_config('app.workforce_login_link_command','inactivate',true)`).Error; err != nil {
		return err
	}
	var rows []loginLink
	if err := tx.Raw(`UPDATE workforce_login_links SET status='revoked',version=version+1,actor_subject=?,reason='Staff made inactive'
 WHERE tenant_id=? AND hospital_id=? AND staff_id=? AND status IN ('pending','active') RETURNING `+loginLinkColumns,
		p.Subject, p.TenantID, hospital, staffID).Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := h.publishLoginLink(tx, p, hospital, row); err != nil {
			return err
		}
	}
	return nil
}

// loginLinkTransition mirrors workforce_login_link_guard, which decides.
func loginLinkTransition(from, to string) bool {
	switch to {
	case "active", "rejected":
		return from == "pending" || from == provisionalLinkStatus
	case "withdrawn":
		return from == "pending"
	case "revoked":
		return from == "pending" || from == "active" || from == provisionalLinkStatus
	}
	return false
}

// provisionalAdmission is the sole-owner evidence and queue recorder, valid only
// inside IAM's guarded owner-source callback.
type provisionalAdmission struct {
	proof  string
	record func() error
}

// proposeProvisionalLoginLink applies ADR-0044 ORG-D7 to account links (#1948
// D3 option B). It reports false when the proposal must take the strict
// two-person path instead. That is the fail-closed direction: `pending` grants
// nothing, so whenever IAM cannot prove a sole current owner on a tenant that
// passes the governance-bootstrap topology test (no guard, another owner, more
// than one hospital without two owners, an unavailable owner list or
// topology), the link waits for an independent reviewer as before. An owner's
// proposal for their own account is never admitted provisionally.
func (h *handlers) proposeProvisionalLoginLink(c *gin.Context, p authn.Principal, hospital, staffID, link uuid.UUID, subject string, create func(*gorm.DB, staff, *provisionalAdmission) error) (bool, error) {
	return h.proposeProvisionalAccountLink(c, p, establishment{kind: hospitalEstablishmentKind, id: hospital}, staffID, link, subject, create)
}

func (h *handlers) proposeProvisionalAccountLink(c *gin.Context, p authn.Principal, root establishment, staffID, link uuid.UUID, subject string, create func(*gorm.DB, staff, *provisionalAdmission) error) (bool, error) {
	hospital := root.id
	guard, supported := h.governanceSources.(authz.GovernanceProvisionalLinkGuard)
	if !supported || subject == p.Subject {
		return false, nil
	}
	called := false
	err := guard.WithGovernanceProvisionalLink(c.Request.Context(), authz.GovernanceSourceRequest{
		Principal: p, Capability: authz.GovernanceAccountLinkReview,
		Scope: authz.GovernanceEstablishmentScope{TenantID: p.TenantID, Kind: root.kind, ID: &hospital},
	}, func(commandCtx context.Context, source authz.GovernanceSourceEvidence, recorder authz.ProvisionalLinkRecorder) error {
		called = true
		if source.Kind != authz.GovernanceOwnerSource || source.OwnerCount != 1 || recorder == nil || !validLoginReviewSource(p, root, source) {
			return authz.ErrScopedAuthorizationUnavailable
		}
		proof, err := json.Marshal(map[string]any{"capability": "workforce.account_link.provisional", "kind": source.Kind, "owner_count": source.OwnerCount, "owner_membership_id": source.OwnerMembershipID, "tenant_id": p.TenantID, "employer_kind": root.kind, "employer_id": hospital, "staff_id": staffID, "link_id": link, "actor_subject": p.Subject, "expires_at": source.ExpiresAt})
		if err != nil {
			return err
		}
		admission := &provisionalAdmission{proof: string(proof), record: func() error {
			return recorder.RecordProvisionalLink(commandCtx, authz.ProvisionalAccountLink{EmployerID: hospital, StaffID: staffID, LinkID: link, AccountSubject: subject})
		}}
		return h.transaction(commandCtx, p, hospital, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.workforce_login_link_access','authorized',true),set_config('app.workforce_login_link_command','manage',true)`).Error; err != nil {
				return err
			}
			if root.kind != hospitalEstablishmentKind {
				if err := root.requireKind(tx, p.TenantID); err != nil {
					return err
				}
				if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "workforce.independent_identity:"+p.TenantID+":"+hospital.String()).Error; err != nil {
					return err
				}
				if err := lockDirectoryManager(tx, p, hospital); err != nil {
					return err
				}
			} else if err := requireStaffAccess(tx, p.TenantID, hospital, true); err != nil {
				return err
			}
			var person staff
			columns := staffColumns
			if root.kind != hospitalEstablishmentKind {
				columns += ",version"
			}
			if err := tx.Table("workforce_staff").Select(columns).Where("tenant_id=? AND hospital_id=? AND id=?", p.TenantID, hospital, staffID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&person).Error; err != nil {
				return err
			}
			return create(tx, person, admission)
		})
	})
	if called {
		return true, err
	}
	if errors.Is(err, authz.ErrScopedCommandDenied) || errors.Is(err, authz.ErrScopedAuthorizationUnavailable) {
		return false, nil
	}
	return true, err
}
