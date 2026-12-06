package supply

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/pkg/authz"
)

func TestSupplierReferenceWorkplaceProjectsOnlyCurrentSourceLabels(t *testing.T) {
	for _, kind := range []string{"supplier", "pharmacy"} {
		t.Run(kind, func(t *testing.T) {
			scope := authz.OperatingLocationScope{TenantID: uuid.NewString(), EmployerKind: kind, EmployerID: uuid.Must(uuid.NewV7()), LocationID: uuid.Must(uuid.NewV7())}
			source := authz.OperatingLocationReference{Scope: scope, Country: "IN", EmployerVersion: 2, LocationVersion: 3, EmployerName: "TEST Operator Company", LocationName: "TEST Named Workplace", LocationCode: "TEST-LOC", TimeZone: "Asia/Kolkata"}
			at := time.Now().UTC()
			result, err := referenceWorkplaceProjection(scope, source, at)
			require.NoError(t, err)
			product := "supply"
			if kind == "pharmacy" {
				product = "pharmacy"
			}
			require.Equal(t, product, result.SourceProduct)
			require.Equal(t, scope.EmployerID, result.SourceOrganizationID)
			require.Equal(t, scope.LocationID, result.SourceLocationID)
			require.Equal(t, source.EmployerName, result.OrganizationName)
			require.Equal(t, source.LocationName, result.LocationName)
			require.Equal(t, source.LocationCode, result.LocationCode)
			require.Equal(t, source.TimeZone, result.TimeZone)
			require.Equal(t, source.EmployerVersion, result.OrganizationVersion)
			require.Equal(t, source.LocationVersion, result.LocationVersion)
			require.Equal(t, at, result.ObservedAt)
			raw, err := json.Marshal(result)
			require.NoError(t, err)
			var fields map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(raw, &fields))
			require.Len(t, fields, 10)
			for _, private := range []string{"actor_subject", "staff_id", "credential_reference", "endpoint", "reason", "owner_count", "membership_epoch"} {
				require.NotContains(t, string(raw), private)
			}
			for _, tc := range []struct {
				name   string
				change func(*authz.OperatingLocationReference)
			}{
				{"foreign scope", func(r *authz.OperatingLocationReference) { r.Scope.LocationID = uuid.Must(uuid.NewV7()) }},
				{"missing employer name", func(r *authz.OperatingLocationReference) { r.EmployerName = "" }},
				{"missing location name", func(r *authz.OperatingLocationReference) { r.LocationName = "" }},
				{"control in location code", func(r *authz.OperatingLocationReference) { r.LocationCode = "TEST\nLOC" }},
				{"unknown timezone", func(r *authz.OperatingLocationReference) { r.TimeZone = "TEST/Unknown" }},
				{"local guessed timezone", func(r *authz.OperatingLocationReference) { r.TimeZone = "Local" }},
				{"missing employer version", func(r *authz.OperatingLocationReference) { r.EmployerVersion = 0 }},
				{"unsafe location version", func(r *authz.OperatingLocationReference) { r.LocationVersion = 9007199254740992 }},
				{"wrong country", func(r *authz.OperatingLocationReference) { r.Country = "AU" }},
			} {
				t.Run(tc.name, func(t *testing.T) {
					changed := source
					tc.change(&changed)
					_, err := referenceWorkplaceProjection(scope, changed, at)
					require.ErrorIs(t, err, errSupplierExchangeUnavailable)
				})
			}
			_, err = referenceWorkplaceProjection(scope, source, time.Time{})
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
		})
	}
}
