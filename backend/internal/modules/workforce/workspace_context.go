package workforce

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"gorm.io/gorm"
)

func (h *handlers) workspaceContext(c *gin.Context) {
	p, _, ok := staffPrincipal(c)
	if !ok {
		return
	}
	if len(c.Request.URL.Query()) != 0 {
		respond.Error(c, 400, "invalid_request", "Workspace context uses the signed-in tenant.")
		return
	}
	unavailable := func() {
		// Unknown registration must not turn an independent pharmacy into a hospital workspace.
		respond.Error(c, 503, "workspace_context_unavailable", "Your workspace type could not be verified. Try again.")
	}
	if h.db == nil {
		unavailable()
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	var registrations []struct{ Kind customercontract.Kind }
	err := h.db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		return tx.Table("workforce_hospitals h").Select("h.establishment_kind AS kind").
			Where(`h.tenant_id=? AND EXISTS (SELECT 1 FROM audit_events a
			WHERE a.tenant_id=h.tenant_id AND a.resource_id=h.id
			AND a.resource_type='workforce_workspace_onboarding' AND a.action='workspace_initialized'
			AND a.actor_subject='system:serviceaccount:onboarding:onboarding-api')`, p.TenantID).
			Limit(2).Scan(&registrations).Error
	})
	if err != nil || len(registrations) != 1 || (registrations[0].Kind != customercontract.Hospital && registrations[0].Kind != customercontract.Pharmacy) {
		unavailable()
		return
	}
	respond.OK(c, gin.H{"tenant_id": p.TenantID, "subject": p.Subject, "kind": registrations[0].Kind})
}
