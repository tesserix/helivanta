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
// staff_account_unlock_requested audit before the owner is called. Only this
// path ever sends the owner's unlock: it runs inside the administrator's own
// five-minute fresh-auth window, after the actor's membership and credential
// were just re-proved. A lost answer leaves the intent unsettled; the status
// read and the reconciler then only read the owner's stored receipt (#855 I2).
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
	if err := h.authorizeStaffRecovery(ctx, p, "", id, "staff_account_unlock_actor_authorized", "iam_staff_account_unlocks", nil); err != nil {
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
	stage = "load_intent"
	held, err := h.loadUnlock(ctx, p.TenantID, intent.CommandID, p.Subject, nil)
	if err != nil {
		return empty, err
	}
	if held.Result != "" {
		return held.receipt(intent.CommandID), nil
	}
	stage = "unlock_owner"
	receipt, err := h.owner.UnlockAccount(ctx, held.scope(p.TenantID, intent.CommandID), held.input())
	if err != nil {
		// ErrProtocol (an unverifiable answer) falls to the 503 default, never success.
		return empty, err
	}
	return h.recordUnlockOutcome(ctx, p.TenantID, intent.CommandID, held.ActorSubject, receipt.Result)
}

// retainUnlockIntent inserts the intent and its reconcile schedule once. A
// resend must carry the same actor, target, Staff version and reason.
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
		// The first reconcile waits a minute so the request in flight can finish.
		if err := tx.Exec(`INSERT INTO iam_staff_account_unlock_attempts(tenant_id,command_id,next_attempt_at,expires_at) VALUES(?,?,clock_timestamp()+make_interval(secs=>?),clock_timestamp()+make_interval(secs=>?))`,
			p.TenantID, intent.CommandID, unlockReconcileDelay.Seconds(), unlockReconcileHorizon.Seconds()).Error; err != nil {
			return err
		}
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
// original employer and Staff route. It settles read-only, never resending.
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
	held, err := h.loadUnlock(ctx, p.TenantID, command, p.Subject, &scope)
	if err != nil {
		return empty, err
	}
	return h.settleFromReceipt(ctx, p.TenantID, command, held)
}

type unlockIntent struct {
	ActorSubject, TargetSubject, StaffID, Reason string
	StaffVersion                                 int64
	Result                                       string
	Expired                                      bool
}

func (held unlockIntent) receipt(command string) customercontract.StaffAccountUnlockReceipt {
	return customercontract.StaffAccountUnlockReceipt{CommandID: command, Result: held.Result}
}

func (held unlockIntent) scope(tenant, command string) staffclient.Scope {
	return staffclient.Scope{TenantID: uuid.MustParse(tenant), CommandID: uuid.MustParse(command), ActorSubject: held.ActorSubject}
}

func (held unlockIntent) input() customercontract.StaffAccountUnlockInput {
	return customercontract.StaffAccountUnlockInput{ActorSubject: held.ActorSubject, Subject: held.TargetSubject, StaffID: held.StaffID, ExpectedStaffVersion: held.StaffVersion, Reason: held.Reason}
}

// loadUnlock reads one retained intent with its outcome. actor and scope
// narrow the lookup for request paths; the reconciler passes neither.
func (h *staffMFAResetService) loadUnlock(ctx context.Context, tenant, command, actor string, scope *platform.StaffMFARecoveryScope) (unlockIntent, error) {
	var held unlockIntent
	err := h.db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		q := tx.Table("iam_staff_account_unlocks u").Select("u.actor_subject,u.target_subject,u.staff_id::text AS staff_id,u.reason,u.staff_version,COALESCE(o.result,'') AS result,a.expires_at<=clock_timestamp() AS expired").
			Joins("LEFT JOIN iam_staff_account_unlock_outcomes o ON o.tenant_id=u.tenant_id AND o.command_id=u.command_id").
			Joins("JOIN iam_staff_account_unlock_attempts a ON a.tenant_id=u.tenant_id AND a.command_id=u.command_id").
			Where("u.tenant_id=? AND u.command_id=?", tenant, command)
		if actor != "" {
			q = q.Where("u.actor_subject=?", actor)
		}
		if scope != nil {
			q = q.Where("u.employer_kind=? AND u.employer_id=? AND u.staff_id=?", scope.EmployerKind, scope.EmployerID, scope.StaffID)
		}
		return q.Take(&held).Error
	})
	return held, mfaAuthorityError(err)
}

// settleFromReceipt settles an intent without any native write: it reads the
// owner's stored receipt for the command (#855 I2). A final receipt is
// recorded; an owner that never claimed the command (404) means nothing
// happened natively, recorded as abandoned; a deterministic owner refusal or
// the seven-day horizon is unconfirmed, for support. An owner still
// processing or unavailable is left for a later, backed-off pass.
func (h *staffMFAResetService) settleFromReceipt(ctx context.Context, tenant, command string, held unlockIntent) (customercontract.StaffAccountUnlockReceipt, error) {
	if held.Result != "" {
		return held.receipt(command), nil
	}
	if held.Expired {
		return h.recordUnlockOutcome(ctx, tenant, command, held.ActorSubject, "unconfirmed")
	}
	receipt, err := h.owner.GetAccountUnlock(ctx, held.scope(tenant, command))
	switch {
	case err == nil && receipt.Result != "unavailable":
		return h.recordUnlockOutcome(ctx, tenant, command, held.ActorSubject, receipt.Result)
	case errors.Is(err, staffclient.ErrNotFound):
		return h.recordUnlockOutcome(ctx, tenant, command, held.ActorSubject, "abandoned")
	case errors.Is(err, staffclient.ErrInvalid), errors.Is(err, staffclient.ErrConflict):
		return h.recordUnlockOutcome(ctx, tenant, command, held.ActorSubject, "unconfirmed")
	}
	if backoff := h.deferUnlock(ctx, tenant, command); backoff != nil {
		return customercontract.StaffAccountUnlockReceipt{}, backoff
	}
	return customercontract.StaffAccountUnlockReceipt{}, fmt.Errorf("unlock outcome not yet known: %w", staffclient.ErrUnavailable)
}

// deferUnlock backs the next reconcile off exponentially, capped at an hour.
func (h *staffMFAResetService) deferUnlock(ctx context.Context, tenant, command string) error {
	err := h.db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE iam_staff_account_unlock_attempts SET attempts=attempts+1,next_attempt_at=clock_timestamp()+LEAST(make_interval(secs=>60*power(2,LEAST(attempts,6))),interval '1 hour') WHERE tenant_id=? AND command_id=?`, tenant, command).Error
	})
	if err != nil {
		return fmt.Errorf("defer staff account unlock: %w: %w", staffclient.ErrUnavailable, err)
	}
	return nil
}

var unlockOutcomeAudit = map[string]string{"completed": "staff_account_unlocked", "abandoned": "staff_account_unlock_abandoned", "unconfirmed": "staff_account_unlock_unconfirmed"}

// recordUnlockOutcome records the final answer once, attributed to the
// original actor. completed, abandoned and unconfirmed each write their own
// audit; not_locked and rejected need none, because nothing was unlocked.
func (h *staffMFAResetService) recordUnlockOutcome(ctx context.Context, tenant, command, actor, result string) (customercontract.StaffAccountUnlockReceipt, error) {
	stored := result
	err := h.db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, actor).Error; err != nil {
			return err
		}
		inserted := tx.Exec(`INSERT INTO iam_staff_account_unlock_outcomes(tenant_id,command_id,result) VALUES(?,?,?) ON CONFLICT(tenant_id,command_id) DO NOTHING`, tenant, command, result)
		if inserted.Error != nil {
			return inserted.Error
		}
		if inserted.RowsAffected == 0 {
			// A concurrent settle recorded first; its answer stands.
			return tx.Raw(`SELECT result FROM iam_staff_account_unlock_outcomes WHERE tenant_id=? AND command_id=?`, tenant, command).Scan(&stored).Error
		}
		action, audited := unlockOutcomeAudit[result]
		if !audited {
			return nil
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,?,'iam_staff_account_unlocks',?,ARRAY['target_subject','reason'])`, tenant, actor, action, command).Error
	})
	if err != nil {
		return customercontract.StaffAccountUnlockReceipt{}, fmt.Errorf("record staff account unlock: %w: %w", staffclient.ErrUnavailable, err)
	}
	return customercontract.StaffAccountUnlockReceipt{CommandID: command, Result: stored}, nil
}

const (
	unlockReconcileInterval = time.Minute
	// unlockReconcileDelay leaves a new intent to its own request first.
	unlockReconcileDelay = time.Minute
	// unlockReconcileBatch bounds one pass; the most overdue intents go first.
	unlockReconcileBatch = 20
	// unlockReconcileHorizon ends reconciliation as unconfirmed, for support.
	unlockReconcileHorizon = 7 * 24 * time.Hour
)

// RunStaffAccountUnlockReconciler settles due unlock intents at boot and
// every minute until ctx ends, beside the other reconcilers in
// cmd/api/main.go. Every replica may run it: it only reads the owner and the
// outcome insert is idempotent. Without an owner client there is nothing to
// read, so it returns at once rather than failing every minute.
func RunStaffAccountUnlockReconciler(ctx context.Context, deps platform.Deps) {
	if deps.DB == nil || deps.StaffAccounts == nil {
		slog.WarnContext(ctx, "staff account unlock reconciler not started: identity owner client absent")
		return
	}
	pass := func() {
		if err := ReconcileStaffAccountUnlocks(ctx, deps.DB, deps.StaffAccounts); err != nil {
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

// ReconcileStaffAccountUnlocks runs one bounded pass over due, unsettled
// intents, most overdue first; tests drive it.
func ReconcileStaffAccountUnlocks(ctx context.Context, db *tenantdb.DB, owner *staffclient.Client) error {
	if db == nil || owner == nil {
		return staffclient.ErrUnavailable
	}
	var due []struct {
		TenantID, CommandID uuid.UUID
	}
	if err := db.WithAllTenants(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT a.tenant_id,a.command_id FROM iam_staff_account_unlock_attempts a
WHERE a.next_attempt_at<=clock_timestamp()
AND NOT EXISTS(SELECT 1 FROM iam_staff_account_unlock_outcomes o WHERE o.tenant_id=a.tenant_id AND o.command_id=a.command_id)
ORDER BY a.next_attempt_at,a.command_id LIMIT ?`, unlockReconcileBatch).Scan(&due).Error
	}); err != nil {
		return err
	}
	svc := &staffMFAResetService{db: db, owner: owner}
	for _, d := range due {
		settle, cancel := context.WithTimeout(ctx, 30*time.Second)
		tenant, command := d.TenantID.String(), d.CommandID.String()
		held, err := svc.loadUnlock(settle, tenant, command, "", nil)
		var receipt customercontract.StaffAccountUnlockReceipt
		if err == nil {
			receipt, err = svc.settleFromReceipt(settle, tenant, command, held)
		}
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
// discloses only a lock flag and changes nothing. The proofs run in a
// read-only transaction that takes no locks (#855 I4); the disclosure audit
// commits before the owner is read. Unlockable applies the unlock's own
// target rule, so a locked owner shows the badge without the action. Any
// owner or authority failure is an error; Workforce then shows neither.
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
	err = h.db.WithTenantSnapshot(ctx, p.TenantID, func(tx *gorm.DB) error {
		if err := membershipActorProof(tx, p, subject, false); err != nil {
			return err
		}
		switch err := ordinaryTarget(tx, p, subject, false); {
		case err == nil:
			unlockable = true
		case errors.Is(err, authz.ErrScopedCommandDenied), errors.Is(err, gorm.ErrRecordNotFound):
		default:
			return err
		}
		return nil
	})
	if err != nil {
		return view, mfaAuthorityError(err)
	}
	err = h.db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		// audit_events.resource_id is a uuid; a name-based id stands for the account.
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,?,'staff_account_lock_state_read','staff_account',?)`, p.TenantID, p.Subject, uuid.NewSHA1(tenant, []byte(subject))).Error
	})
	if err != nil {
		return view, fmt.Errorf("audit staff account lock state read: %w: %w", staffclient.ErrUnavailable, err)
	}
	locked, err := h.owner.AccountLockState(ctx, tenant, p.Subject, subject)
	if err != nil {
		return view, err
	}
	return platform.StaffAccountLockView{Locked: locked, Unlockable: locked && unlockable}, nil
}
