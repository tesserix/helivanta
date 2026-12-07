package supply

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical command contract.
	"github.com/tesserix/helivanta/pkg/supplierorder"
)

func TestSupplierReferenceConfigurationProjectionProtectsCredentialAndProvenance(t *testing.T) {
	tenant := uuid.New()
	scope := sellerOrderScope{product: "supply", organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7())}
	at := time.Now().UTC()
	connection := referenceConnectionForTransmissionTest(t, tenant, scope, uuid.Must(uuid.NewV7()), at)
	response, err := referenceConnectionConfigurationOf(connection)
	require.NoError(t, err)
	require.Equal(t, connection.ID, response.ID)
	require.Equal(t, connection.Endpoint, response.Endpoint)
	require.Equal(t, connection.Version, response.Version)
	require.Equal(t, connection.Status, response.Status)
	require.Equal(t, connection.Name, response.Name)
	require.Equal(t, connection.Profile, response.Profile)
	require.True(t, response.Synthetic)
	require.Equal(t, connection.ValidFrom, response.ValidFrom)
	require.Equal(t, connection.ExpiresAt, response.ExpiresAt)
	require.Equal(t, connection.RecordedAt, response.RecordedAt)
	raw, err := json.Marshal(response)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	require.Len(t, fields, 10)
	for _, private := range []string{connection.CredentialReference, connection.Reason, connection.ActorSubject, connection.ActorStaffID.String(), connection.ConfigurationSha256, "credential_reference", "reason", "actor_subject", "actor_staff_id", "configuration_sha256"} {
		require.NotContains(t, string(raw), private)
	}
	connection.ConfigurationSha256 = "invalid"
	_, err = referenceConnectionConfigurationOf(connection)
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
}

func TestSupplierReferenceConfigurationInputDerivesCredentialReference(t *testing.T) {
	tenant, id := uuid.New(), uuid.Must(uuid.NewV7())
	at := time.Now().UTC().Truncate(time.Microsecond)
	raw := []byte(`{"synthetic":true,"expected_version":0,"name":"TEST reference supplier","endpoint":"http://127.0.0.1:12345","status":"active","reason":"TEST reviewed configuration","valid_from":"` + at.Format(time.RFC3339Nano) + `","expires_at":"` + at.Add(time.Hour).Format(time.RFC3339Nano) + `"}`)
	var input supplycontract.SupplierReferenceConnectionInput
	require.NoError(t, supplierorder.DecodeObject(raw, &input))
	command, err := referenceConnectionInput(tenant, id, input)
	require.NoError(t, err)
	require.Equal(t, "synthetic-test/"+tenant.String()+"/"+id.String(), command.CredentialReference)
	require.Equal(t, input.Name, command.Name)
	require.Equal(t, input.Endpoint, command.Endpoint)
	require.Equal(t, input.Reason, command.Reason)
	require.Equal(t, input.ValidFrom, command.ValidFrom)
	for _, tc := range []struct {
		name   string
		change func(*supplycontract.SupplierReferenceConnectionInput)
	}{
		{"not synthetic", func(i *supplycontract.SupplierReferenceConnectionInput) { i.Synthetic = false }},
		{"negative version", func(i *supplycontract.SupplierReferenceConnectionInput) { i.ExpectedVersion = -1 }},
		{"version overflow", func(i *supplycontract.SupplierReferenceConnectionInput) { i.ExpectedVersion = 9007199254740991 }},
		{"non test name", func(i *supplycontract.SupplierReferenceConnectionInput) { i.Name = "real supplier" }},
		{"hostname endpoint", func(i *supplycontract.SupplierReferenceConnectionInput) { i.Endpoint = "http://localhost:12345" }},
		{"external endpoint", func(i *supplycontract.SupplierReferenceConnectionInput) { i.Endpoint = "https://example.com" }},
		{"credential URL", func(i *supplycontract.SupplierReferenceConnectionInput) { i.Endpoint = "http://token@127.0.0.1:12345" }},
		{"empty reason", func(i *supplycontract.SupplierReferenceConnectionInput) { i.Reason = "" }},
		{"invalid interval", func(i *supplycontract.SupplierReferenceConnectionInput) { i.ExpiresAt = i.ValidFrom }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := input
			tc.change(&changed)
			_, err := referenceConnectionInput(tenant, id, changed)
			require.ErrorIs(t, err, errSupplierExchangeInvalid)
		})
	}
	for _, field := range []string{`"credential_reference":"synthetic-test/foreign"`, `"tenant_id":"foreign"`, `"actor_subject":"other"`, `"endpoint":"http://127.0.0.1:54321"`} {
		altered := append(append([]byte{}, raw[:len(raw)-1]...), []byte(","+field+"}")...)
		require.Error(t, supplierorder.DecodeObject(altered, &input))
	}
}

func TestSupplierReferenceConfigurationAuditFailureIsUnavailable(t *testing.T) {
	require.ErrorIs(t, referenceConnectionInsertError(&pgconn.PgError{Code: "23514", TableName: "audit_events", ConstraintName: "audit_refusal"}), errSupplierExchangeUnavailable)
	require.ErrorIs(t, referenceConnectionInsertError(&pgconn.PgError{Code: "23505", TableName: "supply_supplier_reference_connections"}), errSupplierExchangeConflict)
	require.ErrorIs(t, referenceConnectionInsertError(&pgconn.PgError{Code: "23514"}), errSupplierExchangeConflict)
}

func TestSupplierReferenceConfigurationDecodeRequiresEveryCanonicalField(t *testing.T) {
	raw := []byte(`{"synthetic":true,"expected_version":0,"name":"TEST supplier","endpoint":"http://127.0.0.1:12345","status":"active","reason":"TEST operator","valid_from":"2026-12-06T00:00:00Z","expires_at":"2026-12-07T00:00:00Z"}`)
	input, err := decodeReferenceConnectionCommand(raw)
	require.NoError(t, err)
	require.Zero(t, input.ExpectedVersion)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	for name := range fields {
		t.Run(name, func(t *testing.T) {
			for _, missing := range []bool{true, false} {
				var changed map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(raw, &changed))
				if missing {
					delete(changed, name)
				} else {
					changed[name] = json.RawMessage(`null`)
				}
				encoded, err := json.Marshal(changed)
				require.NoError(t, err)
				_, err = decodeReferenceConnectionCommand(encoded)
				require.ErrorIs(t, err, errSupplierExchangeInvalid)
			}
		})
	}
}
