package iam

import (
	"context"
	_ "embed"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

// #1948 slice 3: ADR-0044 ORG-D7 applied to account links.

//go:embed login_link_reviews.sql
var loginLinkReviewsSchema string

//go:embed independent_link_reviews.sql
var independentLinkReviewsSchema string

type loginLinkReviewRow struct {
	LoginLinkReviewNotice `gorm:"embedded"`
}

func (r loginLinkReviewRow) PageKey() (time.Time, uuid.UUID) { return r.CreatedAt, r.ID }

// WithGovernanceProvisionalLink retains review owed by a sole-owner employer.
func (g *governanceSourceGuard) WithGovernanceProvisionalLink(ctx context.Context, req authz.GovernanceSourceRequest, action func(context.Context, authz.GovernanceSourceEvidence, authz.ProvisionalLinkRecorder) error) error {
	if action == nil {
		return authz.ErrScopedAuthorizationUnavailable
	}
	if req.Capability != authz.GovernanceAccountLinkReview || (req.Scope.Kind != "hospital" && req.Scope.Kind != "pharmacy" && req.Scope.Kind != "supplier") || req.Scope.ID == nil || *req.Scope.ID == uuid.Nil {
		return authz.ErrScopedCommandDenied
	}
	hospital := *req.Scope.ID
	req.Scope.ID = &hospital
	return g.withGovernanceSource(ctx, req, false, func(commandCtx context.Context, source authz.GovernanceSourceEvidence) error {
		if source.Kind != authz.GovernanceOwnerSource || source.OwnerCount != 1 {
			return authz.ErrScopedCommandDenied
		}
		if req.Scope.Kind != "hospital" {
			if err := g.handlers.topology.WithGovernanceTopology(commandCtx, req.Scope, func(_ context.Context, ref authz.GovernanceTopologyReference) error {
				if ref.HospitalCount != 0 || ref.IndependentEmployerCount != 1 {
					return authz.ErrScopedCommandDenied
				}
				return nil
			}); err != nil {
				return err
			}
		}
		recorder := &provisionalLinkRecorder{db: g.handlers.db, principal: req.Principal, hospital: hospital, employerKind: req.Scope.Kind, command: commandCtx}
		defer func() { recorder.command = nil }()
		return action(commandCtx, source, recorder)
	})
}

var _ authz.GovernanceProvisionalLinkGuard = (*governanceSourceGuard)(nil)

type provisionalLinkRecorder struct {
	db           *tenantdb.DB
	principal    authn.Principal
	hospital     uuid.UUID
	employerKind string
	command      context.Context
	recorded     bool
}

// RecordProvisionalLink writes the owners' notice and review-queue entry in
// the link's transaction; the SQL guard rechecks the sole current owner.
func (r *provisionalLinkRecorder) RecordProvisionalLink(ctx context.Context, link authz.ProvisionalAccountLink) error {
	if r == nil || r.command == nil || ctx == nil || r.recorded || link.EmployerID != r.hospital || link.StaffID == uuid.Nil ||
		link.LinkID.Version() != 7 || link.LinkID.Variant() != uuid.RFC4122 || !proposalSubject(link.AccountSubject) || link.AccountSubject == r.principal.Subject {
		return authz.ErrScopedAuthorizationUnavailable
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	err = r.db.WithTenantCommand(ctx, r.principal.TenantID, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.iam_governance_access','owner',true),set_config('app.iam_governance_command','provisional_link',true)`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO iam_login_link_reviews(tenant_id,id,employer_kind,employer_id,staff_id,link_id,proposer_subject,account_subject,owner_count)VALUES(?,?,?,?,?,?,?,?,1)`, r.principal.TenantID, id, r.employerKind, link.EmployerID, link.StaffID, link.LinkID, r.principal.Subject, link.AccountSubject).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,?,'iam.login_link_review.recorded','iam_login_link_reviews',?)`, r.principal.TenantID, r.principal.Subject, id).Error; err != nil {
			return err
		}
		return tx.Exec(`SELECT set_config('app.iam_governance_access','',true),set_config('app.iam_governance_command','',true)`).Error
	})
	r.recorded = err == nil
	return err
}

// linkReviews lists the queue for any current owner or the tenant governance
// auditor. Entries record that review is owed; the link's current state is
// read from Workforce.
func (h *governanceHandlers) linkReviews(c *gin.Context, page pagination.Params) ([]loginLinkReviewRow, error) {
	p, ok := governancePrincipal(c, PermGovernanceRead)
	if !ok {
		return nil, nil
	}
	var rows []loginLinkReviewRow
	read := func(tx *gorm.DB) error {
		query := tx.Table("iam_login_link_reviews").Select("id,tenant_id,employer_kind,employer_id,staff_id,link_id,proposer_subject,account_subject,created_at").Where("tenant_id=?", p.TenantID)
		if err := tenantdb.ApplyKeyset(query, page).Find(&rows).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,?,'iam.login_link_reviews.read','iam_login_link_reviews',?)`, p.TenantID, p.Subject, p.TenantID).Error
	}
	err := h.withActor(c.Request.Context(), p, func(commandCtx context.Context, tx *gorm.DB, owners []string) error {
		if slices.Contains(owners, p.Subject) {
			if err := tx.Exec(`SELECT set_config('app.iam_governance_access','owner',true)`).Error; err != nil {
				return err
			}
			return read(tx)
		}
		return h.withCurrentGovernanceSource(commandCtx, tx, p, owners, "iam.governance_auditor.v1", authz.GovernanceEstablishmentScope{TenantID: p.TenantID, Kind: "tenant"}, nil, false, func(_ context.Context, tx *gorm.DB, _ []string, _ governanceReviewAuthority) error {
			if err := tx.Exec(`SELECT set_config('app.iam_governance_access','audit',true)`).Error; err != nil {
				return err
			}
			return read(tx)
		})
	})
	if err != nil {
		governanceError(c, err)
		return nil, nil
	}
	return rows, nil
}
