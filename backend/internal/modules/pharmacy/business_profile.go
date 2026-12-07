package pharmacy

import (
	_ "embed"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"gorm.io/gorm"
)

//go:embed business_profile.sql
var businessProfileSchema string

//go:embed business_profiles.sql
var businessProfilesSchema string

type currentProfileRow struct {
	Profile customercontract.OrganizationProfile `gorm:"column:profile;serializer:json"`
	Version int64
}

var errBusinessProfileVersion = errors.New("business profile version changed")

// currentPharmacyProfile reads the pharmacy's current details; no row is version 0.
func currentPharmacyProfile(tx *gorm.DB, tenant string, pharmacy uuid.UUID) (customercontract.BusinessProfileView, error) {
	var rows []currentProfileRow
	if err := tx.Table("pharmacy_business_profiles").Select("profile,version").Where("tenant_id=? AND pharmacy_id=?", tenant, pharmacy).Limit(1).Find(&rows).Error; err != nil {
		return customercontract.BusinessProfileView{}, err
	}
	if len(rows) == 0 {
		return customercontract.BusinessProfileView{}, nil
	}
	view := customercontract.BusinessProfileView{Profile: &rows[0].Profile, Version: rows[0].Version}
	if view.Validate() != nil {
		return view, errors.New("stored organisation profile is invalid")
	}
	return view, nil
}

func (h *catalogueHandlers) getBusinessProfile(c *gin.Context) {
	p, _, ok := pharmacyPrincipal(c)
	if !ok {
		return
	}
	id, ok := registryID(c, "pharmacy")
	if !ok {
		return
	}
	var view customercontract.BusinessProfileView
	err := h.db.WithTenant(c.Request.Context(), p.TenantID, func(tx *gorm.DB) error {
		if err := pharmacyVisible(tx, p, id, registryManager(c)); err != nil {
			return err
		}
		var err error
		if view, err = currentPharmacyProfile(tx, p.TenantID, id); err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,?,'business_profile_read','pharmacy_organization',?)`, p.TenantID, p.Subject, id).Error
	})
	if err != nil {
		catalogueError(c, err)
		return
	}
	respond.OK(c, view)
}

func (h *catalogueHandlers) putBusinessProfile(c *gin.Context) {
	p, _, ok := pharmacyPrincipal(c)
	if !ok {
		return
	}
	id, ok := registryID(c, "pharmacy")
	if !ok {
		return
	}
	var in customercontract.BusinessProfileUpdate
	if !decodeCatalogue(c, &in) {
		return
	}
	if in.Validate() != nil {
		respond.Error(c, 400, "invalid_request", "invalid organisation details")
		return
	}
	var view customercontract.BusinessProfileView
	err := h.db.WithTenant(c.Request.Context(), p.TenantID, func(tx *gorm.DB) error {
		if err := pharmacyVisible(tx, p, id, registryManager(c)); err != nil {
			return err
		}
		// Serialises writers, so a racing first save reads the winner's row instead of colliding on insert.
		if err := stockLock(tx, "pharmacy-business-profile:"+p.TenantID+":"+id.String()); err != nil {
			return err
		}
		current, err := currentPharmacyProfile(tx, p.TenantID, id)
		if err != nil {
			return err
		}
		write, err := businessProfileDecision(current, in)
		if err != nil || !write {
			view = current
			return err
		}
		raw, err := json.Marshal(in.Profile)
		if err != nil {
			return err
		}
		if in.ExpectedVersion == 0 {
			err = tx.Exec(`INSERT INTO pharmacy_business_profiles(tenant_id,pharmacy_id,profile,version) VALUES(?,?,?::jsonb,1)`, p.TenantID, id, string(raw)).Error
		} else {
			res := tx.Exec(`UPDATE pharmacy_business_profiles SET profile=?::jsonb,version=version+1 WHERE tenant_id=? AND pharmacy_id=? AND version=?`, string(raw), p.TenantID, id, in.ExpectedVersion)
			if err = res.Error; err == nil && res.RowsAffected != 1 {
				err = errBusinessProfileVersion
			}
		}
		if err != nil {
			return err
		}
		view = customercontract.BusinessProfileView{Profile: &in.Profile, Version: in.ExpectedVersion + 1}
		// Field names only: the values are commercial contact data and never enter the audit store.
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,'business_profile_updated','pharmacy_organization',?,string_to_array(?,','))`, p.TenantID, p.Subject, id, strings.Join(businessProfileChanges(current.Profile, in.Profile), ",")).Error
	})
	if errors.Is(err, errBusinessProfileVersion) {
		respond.Conflict(c, "organisation details changed; reload before saving")
		return
	}
	if err != nil {
		catalogueError(c, err)
		return
	}
	respond.OK(c, view)
}

// businessProfileDecision says whether a save writes. Equal content at the expected version, or at the
// next one (the committed first attempt of an ambiguous retry), is a no-op; any other version is stale.
// Workforce holds the same rule for hospitals; modules share no code.
func businessProfileDecision(current customercontract.BusinessProfileView, in customercontract.BusinessProfileUpdate) (bool, error) {
	if current.Profile != nil && reflect.DeepEqual(*current.Profile, in.Profile) && (current.Version == in.ExpectedVersion || current.Version == in.ExpectedVersion+1) {
		return false, nil
	}
	if current.Version != in.ExpectedVersion {
		return false, errBusinessProfileVersion
	}
	return true, nil
}

// businessProfileChanges names the changed parts of a profile, in a fixed order.
func businessProfileChanges(old *customercontract.OrganizationProfile, next customercontract.OrganizationProfile) []string {
	var before customercontract.OrganizationProfile
	if old != nil {
		before = *old
	}
	var changed []string
	for _, part := range []struct {
		name string
		same bool
	}{
		{"contact.phone", old != nil && before.Contact.Phone == next.Contact.Phone},
		{"contact.email", old != nil && before.Contact.Email == next.Contact.Email},
		{"headOffice", old != nil && before.HeadOffice == next.HeadOffice},
		{"mainBranch.name", old != nil && before.MainBranch.Name == next.MainBranch.Name},
		{"mainBranch.address", old != nil && before.MainBranch.Address == next.MainBranch.Address},
	} {
		if !part.same {
			changed = append(changed, part.name)
		}
	}
	return changed
}
