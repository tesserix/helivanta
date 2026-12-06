package supply

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated profile identifier.
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"gorm.io/gorm"
)

//go:embed supplier_reference_connections.sql
var supplierReferenceConnectionsSchema string

type referenceSupplierConnectionInput struct {
	Name                 string
	Endpoint             string `json:"-"`
	CredentialReference  string `json:"-"`
	Status               string
	Reason               string `json:"-"`
	ValidFrom, ExpiresAt time.Time
}

type referenceSupplierConnection struct {
	TenantID, ID                           uuid.UUID
	SourceProduct                          string
	SourceOrganizationID, SourceLocationID uuid.UUID
	SourceHospitalID, SourceDepartmentID   *uuid.UUID
	Version                                int64
	Name, Profile, Status                  string
	Endpoint                               string `json:"-"`
	CredentialReference                    string `json:"-"`
	Reason                                 string `json:"-"`
	ConfigurationSha256                    string `json:"-"`
	ValidFrom, ExpiresAt, RecordedAt       time.Time
	ActorSubject                           string    `json:"-"`
	ActorStaffID                           uuid.UUID `json:"-"`
}

func normalizeReferenceConnectionInput(tenant, id uuid.UUID, input referenceSupplierConnectionInput) (referenceSupplierConnectionInput, error) {
	empty := referenceSupplierConnectionInput{}
	endpoint, err := referenceSupplierEndpoint(input.Endpoint)
	if err != nil || !suppliertrade.Text(input.Name, 100) || !strings.HasPrefix(input.Name, "TEST ") || len(input.Name) <= 5 || !suppliertrade.Text(input.Reason, 500) || input.CredentialReference != "synthetic-test/"+tenant.String()+"/"+id.String() || (input.Status != "active" && input.Status != "disabled") || input.ValidFrom.IsZero() || input.ExpiresAt.IsZero() {
		return empty, errSupplierExchangeInvalid
	}
	input.Endpoint = endpoint
	input.ValidFrom = input.ValidFrom.UTC().Truncate(time.Microsecond)
	input.ExpiresAt = input.ExpiresAt.UTC().Truncate(time.Microsecond)
	if !input.ExpiresAt.After(input.ValidFrom) {
		return empty, errSupplierExchangeInvalid
	}
	return input, nil
}

func referenceConnectionFingerprint(c referenceSupplierConnection) (string, error) {
	raw, err := json.Marshal([]any{c.TenantID, c.ID, c.Version, c.SourceProduct, c.SourceOrganizationID, c.SourceLocationID, c.SourceHospitalID, c.SourceDepartmentID, c.Name, c.Profile, c.Endpoint, c.CredentialReference, c.Status, c.Reason, c.ValidFrom.UTC(), c.ExpiresAt.UTC(), c.ActorSubject, c.ActorStaffID})
	if err != nil {
		return "", errSupplierExchangeInvalid
	}
	hash := sha256.Sum256(append([]byte("helivanta.supplier-reference-connection.v1\x00"), raw...))
	return hex.EncodeToString(hash[:]), nil
}

func referenceConnectionSourceValid(tenant uuid.UUID, s sellerOrderScope) bool {
	record := func(id uuid.UUID) bool { return id.Version() == 7 && id.Variant() == uuid.RFC4122 }
	if tenant == uuid.Nil || (s.product != "pharmacy" && s.product != "supply") || !record(s.organization) || !record(s.location) {
		return false
	}
	if s.hospital == uuid.Nil {
		return s.department == uuid.Nil
	}
	return s.product == "pharmacy" && s.hospital.Variant() == uuid.RFC4122 && record(s.department)
}

const referenceConnectionColumns = "tenant_id,id,version,source_product,source_organization_id,source_location_id,source_hospital_id,source_department_id,name,profile,endpoint,credential_reference,status,reason,valid_from,expires_at,recorded_at,actor_subject,actor_staff_id,configuration_sha256"

func loadReferenceSupplierConnection(tx *gorm.DB, tenant uuid.UUID, s sellerOrderScope, id uuid.UUID) (referenceSupplierConnection, error) {
	return readReferenceSupplierConnectionRevision(tx, tenant, s, id, 0)
}

func readReferenceSupplierConnectionRevision(tx *gorm.DB, tenant uuid.UUID, s sellerOrderScope, id uuid.UUID, version int64) (referenceSupplierConnection, error) {
	empty := referenceSupplierConnection{}
	q := tx.Table("supply_supplier_reference_connections").Select(referenceConnectionColumns).Where("tenant_id=? AND id=? AND source_product=? AND source_organization_id=? AND source_location_id=?", tenant, id, s.product, s.organization, s.location)
	if s.hospital == uuid.Nil {
		q = q.Where("source_hospital_id IS NULL AND source_department_id IS NULL")
	} else {
		q = q.Where("source_hospital_id=? AND source_department_id=?", s.hospital, s.department)
	}
	if version > 0 {
		q = q.Where("version=?", version)
	}
	var row referenceSupplierConnection
	if err := q.Order("version DESC").Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return empty, gorm.ErrRecordNotFound
		}
		return empty, errSupplierExchangeUnavailable
	}
	row.ValidFrom = row.ValidFrom.UTC()
	row.ExpiresAt = row.ExpiresAt.UTC()
	row.RecordedAt = row.RecordedAt.UTC()
	if !referenceConnectionMatchesSource(row, tenant, s) || row.ID != id || !validReferenceSupplierConnectionRecord(row) {
		return empty, errSupplierExchangeUnavailable
	}
	return row, nil
}

// writeReferenceSupplierConnection preserves configuration history; the caller must first admit the exact current source configuration operator.
func writeReferenceSupplierConnection(tx *gorm.DB, tenant uuid.UUID, s sellerOrderScope, id uuid.UUID, expected int64, actor supplierorder.Actor, input referenceSupplierConnectionInput, at time.Time) (referenceSupplierConnection, bool, error) {
	empty := referenceSupplierConnection{}
	input, err := normalizeReferenceConnectionInput(tenant, id, input)
	if err != nil || !referenceConnectionSourceValid(tenant, s) || id.Version() != 7 || id.Variant() != uuid.RFC4122 || expected < 0 || expected >= 9007199254740991 || !suppliertrade.Text(actor.Subject, 200) || actor.StaffID == uuid.Nil || actor.StaffID.Variant() != uuid.RFC4122 || at.IsZero() {
		return empty, false, errSupplierExchangeInvalid
	}
	candidate := referenceSupplierConnection{TenantID: tenant, ID: id, Version: expected + 1, SourceProduct: s.product, SourceOrganizationID: s.organization, SourceLocationID: s.location, Name: input.Name, Profile: supplycontract.ReferenceSupplierProfile, Endpoint: input.Endpoint, CredentialReference: input.CredentialReference, Status: input.Status, Reason: input.Reason, ValidFrom: input.ValidFrom, ExpiresAt: input.ExpiresAt, RecordedAt: at.UTC().Truncate(time.Microsecond), ActorSubject: actor.Subject, ActorStaffID: actor.StaffID}
	if s.hospital != uuid.Nil {
		candidate.SourceHospitalID, candidate.SourceDepartmentID = &s.hospital, &s.department
	}
	candidate.ConfigurationSha256, err = referenceConnectionFingerprint(candidate)
	if err != nil {
		return empty, false, err
	}
	if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, tenant.String()+":supplier-reference-connection:"+id.String()).Error; err != nil {
		return empty, false, errSupplierExchangeUnavailable
	}
	retained, err := readReferenceSupplierConnectionRevision(tx, tenant, s, id, candidate.Version)
	if err == nil {
		if retained.ConfigurationSha256 == candidate.ConfigurationSha256 {
			return retained, true, nil
		}
		return empty, false, errSupplierExchangeConflict
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, false, err
	}
	current, err := loadReferenceSupplierConnection(tx, tenant, s, id)
	if err == nil {
		if current.Version != expected || candidate.RecordedAt.Before(current.RecordedAt) {
			return empty, false, errSupplierExchangeConflict
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, false, err
	} else if expected != 0 {
		return empty, false, errSupplierExchangeConflict
	}
	if candidate.Status == "active" && !at.Before(candidate.ExpiresAt) {
		return empty, false, errSupplierExchangeInvalid
	}
	result := tx.Exec(`INSERT INTO supply_supplier_reference_connections(`+referenceConnectionColumns+`)VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, candidate.TenantID, candidate.ID, candidate.Version, candidate.SourceProduct, candidate.SourceOrganizationID, candidate.SourceLocationID, candidate.SourceHospitalID, candidate.SourceDepartmentID, candidate.Name, candidate.Profile, candidate.Endpoint, candidate.CredentialReference, candidate.Status, candidate.Reason, candidate.ValidFrom, candidate.ExpiresAt, candidate.RecordedAt, candidate.ActorSubject, candidate.ActorStaffID, candidate.ConfigurationSha256)
	if result.Error != nil {
		return empty, false, referenceConnectionInsertError(result.Error)
	}
	if result.RowsAffected != 1 {
		return empty, false, errSupplierExchangeUnavailable
	}
	return candidate, false, nil
}

func referenceConnectionMatchesSource(c referenceSupplierConnection, tenant uuid.UUID, s sellerOrderScope) bool {
	if c.TenantID != tenant || c.SourceProduct != s.product || c.SourceOrganizationID != s.organization || c.SourceLocationID != s.location {
		return false
	}
	if s.hospital == uuid.Nil {
		return s.department == uuid.Nil && c.SourceHospitalID == nil && c.SourceDepartmentID == nil
	}
	return c.SourceHospitalID != nil && c.SourceDepartmentID != nil && *c.SourceHospitalID == s.hospital && *c.SourceDepartmentID == s.department
}

func validReferenceSupplierConnectionRecord(c referenceSupplierConnection) bool {
	scope := sellerOrderScope{product: c.SourceProduct, organization: c.SourceOrganizationID, location: c.SourceLocationID}
	if c.SourceHospitalID != nil {
		scope.hospital = *c.SourceHospitalID
	}
	if c.SourceDepartmentID != nil {
		scope.department = *c.SourceDepartmentID
	}
	if !referenceConnectionMatchesSource(c, c.TenantID, scope) || !referenceConnectionSourceValid(c.TenantID, scope) || c.ID.Version() != 7 || c.ID.Variant() != uuid.RFC4122 || c.Version < 1 || c.Version > 9007199254740991 || c.Profile != supplycontract.ReferenceSupplierProfile || !suppliertrade.Text(c.ActorSubject, 200) || c.ActorStaffID == uuid.Nil || c.ActorStaffID.Variant() != uuid.RFC4122 || c.RecordedAt.IsZero() || (c.Status == "active" && !c.ExpiresAt.After(c.RecordedAt)) {
		return false
	}
	normalized, err := normalizeReferenceConnectionInput(c.TenantID, c.ID, referenceSupplierConnectionInput{Name: c.Name, Endpoint: c.Endpoint, CredentialReference: c.CredentialReference, Status: c.Status, Reason: c.Reason, ValidFrom: c.ValidFrom, ExpiresAt: c.ExpiresAt})
	if err != nil || normalized.Endpoint != c.Endpoint {
		return false
	}
	fingerprint, err := referenceConnectionFingerprint(c)
	return err == nil && fingerprint == c.ConfigurationSha256
}

func referenceConnectionInsertError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.TableName == "" || pg.TableName == "supply_supplier_reference_connections") && (pg.Code == "23505" || pg.Code == "23514") {
		return errSupplierExchangeConflict
	}
	return errSupplierExchangeUnavailable
}
