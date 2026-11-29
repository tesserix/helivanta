package iam

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"gorm.io/gorm"
)

// Unlock asks the identity owner to clear a locked Staff account (#855). It
// uses the authenticator reset's authority unchanged. The intent binds the
// reviewed link and Staff version the administrator saw, so a swapped account
// is refused before any owner call. Only an owner "completed" result is
// recorded as an unlock; not_locked and rejected change nothing here, and an
// unconfirmed owner answer is ErrUnavailable so the same command id is retried.
func (h *staffMFAResetService) Unlock(ctx context.Context, p authn.Principal, intent customercontract.StaffMFAResetInput, source platform.StaffMFATargetReader) (result customercontract.StaffAccountUnlockReceipt, resultErr error) {
	stage := "validate"
	defer func() {
		if errors.Is(resultErr, staffclient.ErrUnavailable) {
			slog.WarnContext(ctx, "Staff account unlock dependency unavailable", "stage", stage)
		}
	}()
	var empty customercontract.StaffAccountUnlockReceipt
	if err := h.validate(p); err != nil {
		return empty, err
	}
	if intent.Validate() != nil {
		return empty, staffclient.ErrInvalid
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	id := uuid.MustParse(intent.CommandID)
	stage = "authorize_actor"
	if err := h.authorizeStaffRecovery(ctx, p, "", id, "staff_account_unlock_authorized", "iam_staff_account_unlocks"); err != nil {
		return empty, err
	}
	if source == nil {
		return empty, staffclient.ErrUnavailable
	}
	stage = "read_staff"
	target, err := source(ctx, intent)
	if err != nil {
		return empty, mfaAuthorityError(err)
	}
	if target.Subject == p.Subject {
		return empty, authz.ErrScopedCommandDenied
	}
	if target.TenantID != p.TenantID {
		return empty, staffclient.ErrNotFound
	}
	if target.Validate() != nil {
		return empty, staffclient.ErrUnavailable
	}
	stage = "authorize_target"
	if err = h.authorizeStaffRecovery(ctx, p, target.Subject, id, "staff_account_unlock_authorized", "iam_staff_account_unlocks"); err != nil {
		return empty, err
	}
	stage = "unlock_owner"
	scope := staffclient.Scope{TenantID: uuid.MustParse(p.TenantID), CommandID: id, ActorSubject: p.Subject}
	receipt, err := h.owner.UnlockAccount(ctx, scope, customercontract.StaffAccountUnlockInput{
		ActorSubject: p.Subject, Subject: target.Subject, StaffID: target.StaffID,
		ExpectedStaffVersion: target.StaffVersion, Reason: intent.Reason,
	})
	if err != nil {
		// ErrProtocol (an unverifiable answer) falls to the 503 default, never success.
		return empty, err
	}
	if receipt.Result == "completed" {
		stage = "record_unlock"
		if err = h.recordUnlock(ctx, p, intent, target); err != nil {
			return empty, err
		}
	}
	return receipt, nil
}

// recordUnlock commits the attributed unlock once per command. A retry after a
// lost acknowledgement replays the owner's completed receipt; the primary key
// keeps that replay from writing a second record or audit event.
func (h *staffMFAResetService) recordUnlock(ctx context.Context, p authn.Principal, intent customercontract.StaffMFAResetInput, target customercontract.StaffMFARecoveryTarget) error {
	err := h.db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, p.Subject).Error; err != nil {
			return err
		}
		inserted := tx.Exec(`INSERT INTO iam_staff_account_unlocks(tenant_id,command_id,actor_subject,target_subject,employer_kind,employer_id,staff_id,reason) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(tenant_id,command_id) DO NOTHING`,
			p.TenantID, intent.CommandID, p.Subject, target.Subject, target.EmployerKind, target.EmployerID, target.StaffID, intent.Reason)
		if inserted.Error != nil {
			return inserted.Error
		}
		if inserted.RowsAffected == 0 {
			var actor string
			if err := tx.Raw(`SELECT actor_subject FROM iam_staff_account_unlocks WHERE tenant_id=? AND command_id=? AND target_subject=?`, p.TenantID, intent.CommandID, target.Subject).Scan(&actor).Error; err != nil {
				return err
			}
			if actor != p.Subject {
				return staffclient.ErrConflict
			}
			return nil
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,'staff_account_unlocked','iam_staff_account_unlocks',?,ARRAY['target_subject','reason'])`, p.TenantID, p.Subject, intent.CommandID).Error
	})
	if err != nil && !errors.Is(err, staffclient.ErrConflict) {
		return fmt.Errorf("record staff account unlock: %w: %w", staffclient.ErrUnavailable, err)
	}
	return err
}
