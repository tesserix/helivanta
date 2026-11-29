package iam

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"gorm.io/gorm"
)

// Unlock asks the identity owner to clear a locked Staff account (#855). It
// uses the authenticator reset's authority unchanged. The intent binds the
// reviewed link and Staff version the administrator saw, so a swapped account
// is refused before any owner call.
//
// The intent (actor, target, reason) commits with its authorization and a
// staff_account_unlock_requested audit before the owner is called. An owner
// answer that is lost leaves the intent unsettled, and settleUnlock records
// its outcome later from a resend, a status read or the reconciler, so an
// unlock that happened natively is never left unattributed.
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
	if err := h.authorizeStaffRecovery(ctx, p, "", id, "staff_account_unlock_authorized", "iam_staff_account_unlocks", nil); err != nil {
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
	stage = "retain_intent"
	retain := func(tx *gorm.DB) error { return retainUnlockIntent(tx, p, intent, target) }
	if err = h.authorizeStaffRecovery(ctx, p, target.Subject, id, "staff_account_unlock_authorized", "iam_staff_account_unlocks", retain); err != nil {
		return empty, err
	}
	stage = "settle"
	return h.settleUnlock(ctx, p.TenantID, intent.CommandID, p.Subject, nil)
}

// retainUnlockIntent inserts the intent once. A resend must carry the same
// actor, target, Staff version and reason; anything else is a conflict.
func retainUnlockIntent(tx *gorm.DB, p authn.Principal, intent customercontract.StaffMFAResetInput, target customercontract.StaffMFARecoveryTarget) error {
	if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, p.Subject).Error; err != nil {
		return err
	}
	inserted := tx.Exec(`INSERT INTO iam_staff_account_unlocks(tenant_id,command_id,actor_subject,target_subject,employer_kind,employer_id,staff_id,staff_version,reason) VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(tenant_id,command_id) DO NOTHING`,
		p.TenantID, intent.CommandID, p.Subject, target.Subject, target.EmployerKind, target.EmployerID, target.StaffID, target.StaffVersion, intent.Reason)
	if inserted.Error != nil {
		return inserted.Error
	}
	if inserted.RowsAffected == 1 {
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,'staff_account_unlock_requested','iam_staff_account_unlocks',?,ARRAY['target_subject','reason'])`, p.TenantID, p.Subject, intent.CommandID).Error
	}
	var same bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM iam_staff_account_unlocks WHERE tenant_id=? AND command_id=? AND actor_subject=? AND target_subject=? AND employer_kind=? AND employer_id=? AND staff_id=? AND staff_version=? AND reason=?)`,
		p.TenantID, intent.CommandID, p.Subject, target.Subject, target.EmployerKind, target.EmployerID, target.StaffID, target.StaffVersion, intent.Reason).Scan(&same).Error; err != nil {
		return err
	}
	if !same {
		return staffclient.ErrConflict
	}
	return nil
}

// UnlockStatus is the initiator's read of one unlock command under its
// original employer and Staff route. It settles an unsettled intent.
func (h *staffMFAResetService) UnlockStatus(ctx context.Context, p authn.Principal, command string, scope platform.StaffMFARecoveryScope) (customercontract.StaffAccountUnlockReceipt, error) {
	var empty customercontract.StaffAccountUnlockReceipt
	if err := h.validate(p); err != nil {
		return empty, err
	}
	id, ok := staffAccountID(command)
	if !ok || !validStaffMFAScope(scope) {
		return empty, staffclient.ErrInvalid
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	if err := h.authorizeStaffRecovery(ctx, p, "", id, "staff_account_unlock_status_read", "iam_staff_account_unlocks", nil); err != nil {
		return empty, err
	}
	return h.settleUnlock(ctx, p.TenantID, command, p.Subject, &scope)
}

type unlockIntent struct {
	ActorSubject, TargetSubject, StaffID, Reason, EmployerKind string
	EmployerID                                                 uuid.UUID
	StaffVersion                                               int64
	Result                                                     string
}

// settleUnlock answers a retained intent. A recorded outcome is returned
// without owner I/O. Otherwise the target is rechecked as ordinary (fail
// closed: a since-promoted target is not unlocked by an old intent), the same
// command is resent, and a final owner answer is recorded. Only completed
// writes staff_account_unlocked, once per command, attributed to the original
// actor. actor and scope narrow the lookup for request paths; the reconciler
// passes neither.
func (h *staffMFAResetService) settleUnlock(ctx context.Context, tenant, command, actor string, scope *platform.StaffMFARecoveryScope) (customercontract.StaffAccountUnlockReceipt, error) {
	var empty customercontract.StaffAccountUnlockReceipt
	var held unlockIntent
	err := h.db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		q := tx.Table("iam_staff_account_unlocks u").Select("u.actor_subject,u.target_subject,u.staff_id::text AS staff_id,u.reason,u.employer_kind,u.employer_id,u.staff_version,COALESCE(o.result,'') AS result").
			Joins("LEFT JOIN iam_staff_account_unlock_outcomes o ON o.tenant_id=u.tenant_id AND o.command_id=u.command_id").
			Where("u.tenant_id=? AND u.command_id=?", tenant, command)
		if actor != "" {
			q = q.Where("u.actor_subject=?", actor)
		}
		if scope != nil {
			q = q.Where("u.employer_kind=? AND u.employer_id=? AND u.staff_id=?", scope.EmployerKind, scope.EmployerID, scope.StaffID)
		}
		if err := q.Take(&held).Error; err != nil {
			return err
		}
		if held.Result != "" {
			return nil
		}
		return ordinaryMFATarget(tx, authn.Principal{TenantID: tenant, Subject: held.ActorSubject}, held.TargetSubject)
	})
	if err != nil {
		return empty, mfaAuthorityError(err)
	}
	if held.Result != "" {
		return customercontract.StaffAccountUnlockReceipt{CommandID: command, Result: held.Result}, nil
	}
	receipt, err := h.owner.UnlockAccount(ctx, staffclient.Scope{TenantID: uuid.MustParse(tenant), CommandID: uuid.MustParse(command), ActorSubject: held.ActorSubject}, customercontract.StaffAccountUnlockInput{
		ActorSubject: held.ActorSubject, Subject: held.TargetSubject, StaffID: held.StaffID,
		ExpectedStaffVersion: held.StaffVersion, Reason: held.Reason,
	})
	if err != nil {
		// ErrProtocol (an unverifiable answer) falls to the 503 default, never success.
		return empty, err
	}
	return h.recordUnlockOutcome(ctx, tenant, command, held.ActorSubject, receipt)
}

func (h *staffMFAResetService) recordUnlockOutcome(ctx context.Context, tenant, command, actor string, receipt customercontract.StaffAccountUnlockReceipt) (customercontract.StaffAccountUnlockReceipt, error) {
	stored := receipt.Result
	err := h.db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, actor).Error; err != nil {
			return err
		}
		inserted := tx.Exec(`INSERT INTO iam_staff_account_unlock_outcomes(tenant_id,command_id,result) VALUES(?,?,?) ON CONFLICT(tenant_id,command_id) DO NOTHING`, tenant, command, receipt.Result)
		if inserted.Error != nil {
			return inserted.Error
		}
		if inserted.RowsAffected == 0 {
			// A concurrent settle recorded first; its answer stands.
			return tx.Raw(`SELECT result FROM iam_staff_account_unlock_outcomes WHERE tenant_id=? AND command_id=?`, tenant, command).Scan(&stored).Error
		}
		if receipt.Result != "completed" {
			return nil
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,'staff_account_unlocked','iam_staff_account_unlocks',?,ARRAY['target_subject','reason'])`, tenant, actor, command).Error
	})
	if err != nil {
		return customercontract.StaffAccountUnlockReceipt{}, fmt.Errorf("record staff account unlock: %w: %w", staffclient.ErrUnavailable, err)
	}
	return customercontract.StaffAccountUnlockReceipt{CommandID: command, Result: stored}, nil
}

const (
	unlockReconcileInterval = time.Minute
	// unlockReconcileBatch bounds one pass; the oldest unsettled intents go first.
	unlockReconcileBatch = 20
	// unlockReconcileHorizon stops resending an intent the owner never
	// accepted (404, a deleted account); the owner's own record remains.
	unlockReconcileHorizon = 7 * 24 * time.Hour
)

// RunStaffAccountUnlockReconciler settles unsettled unlock intents at boot
// and every minute until ctx ends, beside the other reconcilers in
// cmd/api/main.go. Every replica may run it: the owner claims each command
// once and the outcome insert is idempotent.
func RunStaffAccountUnlockReconciler(ctx context.Context, deps platform.Deps) {
	pass := func() {
		if err := ReconcileStaffAccountUnlocks(ctx, deps.DB, deps.StaffAccounts, unlockReconcileInterval); err != nil {
			slog.WarnContext(ctx, "staff account unlock reconcile pass failed", "error", err)
		}
	}
	pass()
	tick := time.NewTicker(unlockReconcileInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			pass()
		}
	}
}

// ReconcileStaffAccountUnlocks runs one bounded pass over intents older than
// minAge (so a request still in flight is left to finish); tests drive it.
func ReconcileStaffAccountUnlocks(ctx context.Context, db *tenantdb.DB, owner *staffclient.Client, minAge time.Duration) error {
	if db == nil || owner == nil {
		return staffclient.ErrUnavailable
	}
	var due []struct {
		TenantID, CommandID uuid.UUID
	}
	if err := db.WithAllTenants(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT u.tenant_id,u.command_id FROM iam_staff_account_unlocks u
WHERE NOT EXISTS(SELECT 1 FROM iam_staff_account_unlock_outcomes o WHERE o.tenant_id=u.tenant_id AND o.command_id=u.command_id)
AND u.requested_at<=clock_timestamp()-make_interval(secs=>?) AND u.requested_at>clock_timestamp()-make_interval(secs=>?)
ORDER BY u.requested_at LIMIT ?`, minAge.Seconds(), unlockReconcileHorizon.Seconds(), unlockReconcileBatch).Scan(&due).Error
	}); err != nil {
		return err
	}
	svc := &staffMFAResetService{db: db, owner: owner}
	for _, d := range due {
		settle, cancel := context.WithTimeout(ctx, 30*time.Second)
		receipt, err := svc.settleUnlock(settle, d.TenantID.String(), d.CommandID.String(), "", nil)
		cancel()
		if err != nil {
			// Identifiers only; never the actor, target or reason.
			slog.WarnContext(ctx, "staff account unlock still unsettled", "tenant_id", d.TenantID, "command_id", d.CommandID, "unavailable", errors.Is(err, staffclient.ErrUnavailable))
			continue
		}
		slog.InfoContext(ctx, "staff account unlock settled", "tenant_id", d.TenantID, "command_id", d.CommandID, "result", receipt.Result)
	}
	return nil
}

// AccountLockState reads whether a reviewed account is locked now (#855 D5).
// It needs a current tenant administrator but not a fresh sign-in, because it
// discloses only a lock flag and changes nothing. Unlockable applies the
// unlock's own target rule, so a locked owner shows the badge without the
// action. Any owner or authority failure is an error; Workforce then shows
// neither, never an unlock it cannot confirm is needed.
func (h *staffMFAResetService) AccountLockState(ctx context.Context, p authn.Principal, subject string) (platform.StaffAccountLockView, error) {
	var view platform.StaffAccountLockView
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil || tenant == uuid.Nil || tenant.String() != p.TenantID || !identitySubjectValid(p.Subject) || !identitySubjectValid(subject) {
		return view, staffclient.ErrInvalid
	}
	if h == nil || h.db == nil || h.owner == nil {
		return view, staffclient.ErrUnavailable
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	unlockable := false
	err = h.db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		if err := membershipActor(tx, p, subject); err != nil {
			return err
		}
		switch err := ordinaryMFATarget(tx, p, subject); {
		case err == nil:
			unlockable = true
		case errors.Is(err, authz.ErrScopedCommandDenied), errors.Is(err, gorm.ErrRecordNotFound):
		default:
			return err
		}
		// audit_events.resource_id is a uuid; a name-based id stands for the account.
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,?,'staff_account_lock_state_read','iam_staff_account_unlocks',?)`, p.TenantID, p.Subject, uuid.NewSHA1(tenant, []byte(subject))).Error
	})
	if err != nil {
		return view, mfaAuthorityError(err)
	}
	locked, err := h.owner.AccountLockState(ctx, tenant, p.Subject, subject)
	if err != nil {
		return view, err
	}
	return platform.StaffAccountLockView{Locked: locked, Unlockable: locked && unlockable}, nil
}
