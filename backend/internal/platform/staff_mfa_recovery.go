package platform

import (
	"context"
	"github.com/google/uuid"

	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

// StaffMFATargetReader returns after Workforce's scoped transaction has closed.
type StaffMFATargetReader func(context.Context, customercontract.StaffMFAResetInput) (customercontract.StaffMFARecoveryTarget, error)

// StaffMFARecoveryScope identifies the route selected under the verified tenant.
type StaffMFARecoveryScope struct {
	EmployerKind        string
	EmployerID, StaffID uuid.UUID
}

// StaffMFARecoveryService owns administrator authorization and application revocation.
type StaffMFARecoveryService interface {
	Reset(context.Context, authn.Principal, customercontract.StaffMFAResetInput, StaffMFATargetReader) (customercontract.StaffMFARecoveryReceipt, error)
	Cancel(context.Context, authn.Principal, string, StaffMFARecoveryScope) (customercontract.StaffMFARecoveryReceipt, error)
	Read(context.Context, authn.Principal, string, StaffMFARecoveryScope, StaffMFATargetReader) (customercontract.StaffMFARecoveryReceipt, error)
	// Unlock clears a locked account under the same authority and reviewed-link binding (#855).
	Unlock(context.Context, authn.Principal, customercontract.StaffMFAResetInput, StaffMFATargetReader) (customercontract.StaffAccountUnlockReceipt, error)
	// UnlockStatus is the initiator's read of one unlock command; it settles an unsettled intent.
	UnlockStatus(context.Context, authn.Principal, string, StaffMFARecoveryScope) (customercontract.StaffAccountUnlockReceipt, error)
}

type staffMFARecoveryProvider interface {
	StaffMFARecovery(Deps) StaffMFARecoveryService
}

// StaffMFARecovery resolves the IAM owner without sharing its repositories.
func StaffMFARecovery(modules []Module, deps Deps) StaffMFARecoveryService {
	for _, module := range modules {
		if module.Name() == "iam" {
			if owner, ok := module.(staffMFARecoveryProvider); ok {
				return owner.StaffMFARecovery(deps)
			}
		}
	}
	return nil
}
