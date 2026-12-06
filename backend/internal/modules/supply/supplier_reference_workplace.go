package supply

import (
	"time"

	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical source display projection.
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
)

func referenceWorkplaceProjection(expected authz.OperatingLocationScope, source authz.OperatingLocationReference, at time.Time) (supplycontract.SupplierReferenceWorkplace, error) {
	var empty supplycontract.SupplierReferenceWorkplace
	if !authz.ValidOperatingLocationScope(expected) || source.Scope != expected || source.Country != "IN" || source.EmployerVersion < 1 || source.EmployerVersion > 9007199254740991 || source.LocationVersion < 1 || source.LocationVersion > 9007199254740991 || !suppliertrade.Text(source.EmployerName, 200) || !suppliertrade.Text(source.LocationName, 200) || !suppliertrade.Text(source.LocationCode, 40) || !suppliertrade.Text(source.TimeZone, 100) || source.TimeZone == "Local" || at.IsZero() {
		return empty, errSupplierExchangeUnavailable
	}
	if _, err := time.LoadLocation(source.TimeZone); err != nil {
		return empty, errSupplierExchangeUnavailable
	}
	product := "supply"
	if expected.EmployerKind == "pharmacy" {
		product = "pharmacy"
	}
	return supplycontract.SupplierReferenceWorkplace{SourceProduct: product, SourceOrganizationID: expected.EmployerID, SourceLocationID: expected.LocationID, OrganizationName: source.EmployerName, LocationName: source.LocationName, LocationCode: source.LocationCode, TimeZone: source.TimeZone, OrganizationVersion: source.EmployerVersion, LocationVersion: source.LocationVersion, ObservedAt: at.UTC()}, nil
}
