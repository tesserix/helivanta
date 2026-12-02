package iam

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"gorm.io/gorm"
)

// RunReconciler settles due invitations at boot and every minute until ctx
// ends, beside the unlock reconciler. Every replica may run it: it sends no
// owner mutation, and every transition is guarded by the state it was read in.
func (s *staffLoginInvitations) RunReconciler(ctx context.Context) {
	if s == nil || s.staffMFAResetService == nil || s.db == nil || s.owner == nil {
		slog.WarnContext(ctx, "staff invitation reconciler not started: identity owner client absent")
		return
	}
	pass := func() {
		if err := s.Reconcile(ctx); err != nil {
			slog.WarnContext(ctx, "staff invitation reconcile pass failed", "error", err)
		}
	}
	pass()
	tick := time.NewTicker(time.Minute)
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

// Reconcile runs one bounded pass over due invitations, most overdue first.
// The sweep is the only cross-tenant read: the system role holds SELECT on
// just (tenant_id, id, state, next_attempt_at), and each invitation is then
// settled under its own WithTenant.
func (s *staffLoginInvitations) Reconcile(ctx context.Context) error {
	var due []struct{ TenantID, ID uuid.UUID }
	if err := s.db.WithAllTenants(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT tenant_id,id FROM iam_staff_login_invitations WHERE state IN('sending','unresolved','account_created','sent') AND next_attempt_at<=clock_timestamp() ORDER BY next_attempt_at,id LIMIT ?`, invitationReconcileBatch).Scan(&due).Error
	}); err != nil {
		return err
	}
	for _, d := range due {
		settle, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := s.settle(settle, d.TenantID.String(), d.ID)
		cancel()
		if err != nil {
			// Identifiers only; never the contact.
			slog.InfoContext(ctx, "staff invitation still unsettled", "tenant_id", d.TenantID, "invitation_id", d.ID, "unavailable", errors.Is(err, staffclient.ErrUnavailable))
		}
	}
	return nil
}
