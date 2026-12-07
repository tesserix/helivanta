package authz

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/authn"
)

type GovernanceCapability string

const (
	GovernanceOperatingManage  GovernanceCapability = "iam.governance.operating.manage"
	GovernanceOperatingReview  GovernanceCapability = "iam.governance.operating.review"
	GovernanceAssignmentManage GovernanceCapability = "iam.governance.assignment.manage"
	GovernanceAssignmentReview GovernanceCapability = "iam.governance.assignment.review"
)

const (
	GovernanceAccountLinkReview  GovernanceCapability = "workforce.account_link.review"
	GovernancePersonPrepare      GovernanceCapability = "workforce.person.prepare"
	GovernancePersonReview       GovernanceCapability = "workforce.person.review"
	GovernanceEmploymentPrepare  GovernanceCapability = "workforce.employment.prepare"
	GovernanceEmploymentReview   GovernanceCapability = "workforce.employment.review"
	GovernanceEmploymentActivate GovernanceCapability = "workforce.employment.activate"
)

type GovernanceSourceKind string

const (
	GovernanceOwnerSource GovernanceSourceKind = "owner"
	GovernanceGrantSource GovernanceSourceKind = "grant"
)

// GovernanceSourceRequest is built by a product from its authenticated principal and canonical employer.
type GovernanceSourceRequest struct {
	Principal  authn.Principal
	Capability GovernanceCapability
	Scope      GovernanceEstablishmentScope
}

// GovernanceSourceEvidence is attributable evidence, with authority retained only during the callback.
type GovernanceSourceEvidence struct {
	Kind                     GovernanceSourceKind
	OwnerMembershipID        uuid.UUID
	OwnerCount               int64
	GrantID                  uuid.UUID
	Version, MembershipEpoch int64
	TemplateKey              string
	Scope                    GovernanceEstablishmentScope
	ExpiresAt                time.Time
}

type CurrentGovernanceSourceGuard interface {
	WithGovernanceSource(context.Context, GovernanceSourceRequest, func(context.Context, GovernanceSourceEvidence) error) error
}

// ProvisionalAccountLink names the one hospital account link a sole owner admits
// under ADR-0044 ORG-D7. It is a review-queue reference, never authority.
type ProvisionalAccountLink struct {
	EmployerID, StaffID, LinkID uuid.UUID
	AccountSubject              string
}

// ProvisionalLinkRecorder records the owners' notice and review-queue entry.
// It is usable only inside its guarded callback, in the link's transaction.
type ProvisionalLinkRecorder interface {
	RecordProvisionalLink(context.Context, ProvisionalAccountLink) error
}

// GovernanceProvisionalLinkGuard calls action only for the sole current owner of
// a tenant that passes the governance-bootstrap topology test. Any other
// answer, including an unavailable one, is ErrScopedCommandDenied or
// ErrScopedAuthorizationUnavailable and the caller keeps strict review.
type GovernanceProvisionalLinkGuard interface {
	WithGovernanceProvisionalLink(context.Context, GovernanceSourceRequest, func(context.Context, GovernanceSourceEvidence, ProvisionalLinkRecorder) error) error
}
