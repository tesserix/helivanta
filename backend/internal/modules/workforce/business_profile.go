package workforce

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

// businessProfileRow is the write-once signup intake that workspace replays compare against.
type businessProfileRow struct {
	Profile *customercontract.OrganizationProfile `gorm:"column:onboarding_profile;serializer:json"`
}

type currentProfileRow struct {
	Profile *customercontract.OrganizationProfile `gorm:"column:business_profile;serializer:json"`
	Version int64                                 `gorm:"column:business_profile_version"`
}

var errBusinessProfileVersion = errors.New("business profile version changed")

// currentHospitalProfile reads the hospital's current details (version 0 when none); a missing or
// pharmacy-kind row is not found. It takes no row lock: writers rely on the version-guarded UPDATE,
// whose statement trigger takes the tenant topology lock before any row lock, as governance
// sources do, so a save can never hold the row while waiting for the topology (#1767 review I1).
func currentHospitalProfile(tx *gorm.DB, tenant string, hospital uuid.UUID) (customercontract.BusinessProfileView, error) {
	var row currentProfileRow
	if err := tx.Table("workforce_hospitals").Select("business_profile,business_profile_version").Where("tenant_id=? AND id=? AND establishment_kind='hospital'", tenant, hospital).Take(&row).Error; err != nil {
		return customercontract.BusinessProfileView{}, err
	}
	view := customercontract.BusinessProfileView{Profile: row.Profile, Version: row.Version}
	if view.Validate() != nil {
		return view, errors.New("stored organisation profile is invalid")
	}
	return view, nil
}

func (h *handlers) getBusinessProfile(c *gin.Context) {
	p, id, ok := profileScope(c)
	if !ok {
		return
	}
	var view customercontract.BusinessProfileView
	err := h.transaction(c.Request.Context(), p, id, func(tx *gorm.DB) error {
		if err := requireStaffAccess(tx, p.TenantID, id, true); err != nil {
			return err
		}
		var err error
		if view, err = currentHospitalProfile(tx, p.TenantID, id); err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,?,'business_profile_read','workforce_hospital',?)`, p.TenantID, p.Subject, id).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	respond.OK(c, view)
}

func (h *handlers) putBusinessProfile(c *gin.Context) {
	p, id, ok := profileScope(c)
	if !ok {
		return
	}
	var in customercontract.BusinessProfileUpdate
	if !decode(c, &in) {
		return
	}
	if in.Validate() != nil {
		respond.Error(c, 400, "invalid_request", "invalid organisation details")
		return
	}
	var view customercontract.BusinessProfileView
	err := h.transaction(c.Request.Context(), p, id, func(tx *gorm.DB) error {
		if err := requireStaffAccess(tx, p.TenantID, id, true); err != nil {
			return err
		}
		current, err := currentHospitalProfile(tx, p.TenantID, id)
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
		res := tx.Exec(`UPDATE workforce_hospitals SET business_profile=?::jsonb,business_profile_version=business_profile_version+1,updated_at=now() WHERE tenant_id=? AND id=? AND establishment_kind='hospital' AND business_profile_version=?`, string(raw), p.TenantID, id, in.ExpectedVersion)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			// Another save committed between the read and the UPDATE. Re-read under the topology
			// lock the UPDATE took: the committed first attempt of this very save is a replay.
			latest, err := currentHospitalProfile(tx, p.TenantID, id)
			if err != nil {
				return err
			}
			if write, err := businessProfileDecision(latest, in); err != nil || write {
				return errBusinessProfileVersion
			}
			view = latest
			return nil
		}
		view = customercontract.BusinessProfileView{Profile: &in.Profile, Version: in.ExpectedVersion + 1}
		// Field names only: the values are commercial contact data and never enter the audit store.
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,'business_profile_updated','workforce_hospital',?,string_to_array(?,','))`, p.TenantID, p.Subject, id, strings.Join(businessProfileChanges(current.Profile, in.Profile), ",")).Error
	})
	if errors.Is(err, errBusinessProfileVersion) {
		respond.Conflict(c, "organisation details changed; reload before saving")
		return
	}
	if err != nil {
		respondError(c, err)
		return
	}
	respond.OK(c, view)
}

// businessProfileDecision says whether a save writes. Equal content at the expected version, or at the
// next one (the committed first attempt of an ambiguous retry), is a no-op; any other version is stale.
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
