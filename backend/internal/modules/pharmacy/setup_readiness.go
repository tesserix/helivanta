package pharmacy

import (
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authz"
	"gorm.io/gorm"
)

func (h *catalogueHandlers) setupReadiness(c *gin.Context) {
	p, outlet, ok := stockCommandScope(c)
	if !ok {
		return
	}
	if len(c.Request.URL.Query()) != 0 {
		respond.Error(c, 400, "invalid_request", "This checklist does not accept filters.")
		return
	}
	result := OutletSetupReadiness{TenantID: uuid.MustParse(p.TenantID), OutletID: outlet, NextSteps: []string{}}
	permissions, _ := authz.PermissionsFrom(c)
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var row pharmacyOutlet
		if err := tx.Select(outletColumns).Where("tenant_id=? AND id=?", p.TenantID, outlet).First(&row).Error; err != nil {
			return err
		}
		profile, err := currentPharmacyProfile(tx, p.TenantID, row.PharmacyID)
		if err != nil {
			return err
		}
		result.BusinessProfileVersion = profile.Version
		business := OutletSetupCheck{Code: "business_setup", Status: "blocked", Reason: "business_profile_missing"}
		if profile.Profile != nil {
			business.Status, business.Reason = "ready", "business_profile_recorded"
		} else {
			step := "contact_setup_manager"
			if registryManager(c) {
				step = "complete_business_profile"
			}
			result.NextSteps = append(result.NextSteps, step)
		}
		today, err := outletToday(row.Timezone)
		if err != nil {
			return err
		}
		var eligible bool
		if err := tx.Raw(`SELECT pharmacy_outlet_retail_licence_in_force(?,?,?::date)`, p.TenantID, outlet, today).Scan(&eligible).Error; err != nil {
			return err
		}
		licence := OutletSetupCheck{Code: "retail_licence", Status: "blocked", Reason: "retail_licence_missing"}
		if eligible {
			licence.Status, licence.Reason = "ready", "retail_licence_in_force"
		} else {
			step := "contact_setup_manager"
			if permissions.Has(PermLicenceManage) || permissions.Has(PermLicenceReview) {
				step = "review_licence_evidence"
			}
			if len(result.NextSteps) == 0 || result.NextSteps[0] != step {
				result.NextSteps = append(result.NextSteps, step)
			}
		}
		result.Checks = []OutletSetupCheck{business, licence, {Code: "professional_authority", Status: "unknown", Reason: "professional_source_unverified"}}
		result.NextSteps = append(result.NextSteps, "obtain_current_professional_authority")
		result.EvaluatedAt = clock().UTC().Format(time.RFC3339Nano)
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'pharmacy.setup_readiness.read','pharmacy_outlet',?)`, p.TenantID, p.Subject, outlet).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			catalogueError(c, err)
		} else {
			respond.Error(c, 503, "readiness_unavailable", "Current setup evidence is unavailable. Refresh before continuing.")
		}
		return
	}
	respond.OK(c, result)
}
