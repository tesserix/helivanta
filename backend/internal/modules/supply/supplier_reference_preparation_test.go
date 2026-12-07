package supply

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical command and receipt models.
	"github.com/tesserix/helivanta/pkg/supplierorder"
)

func TestSupplierReferencePreparationCommandRequiresExplicitSyntheticAndStrictIntent(t *testing.T) {
	raw := `{"synthetic":true,"intent":{"expected_order_version":2,"connection_id":"019a55c0-1111-7111-8111-111111111114","expected_connection_version":3,"reason":"TEST operator intent"}}`
	intent, err := decodeReferencePreparationCommand([]byte(raw))
	require.NoError(t, err)
	require.Equal(t, int64(2), intent.ExpectedOrderVersion)
	require.Equal(t, int64(3), intent.ExpectedConnectionVersion)
	require.Equal(t, "TEST operator intent", intent.Reason)
	for _, duplicate := range []string{
		strings.Replace(raw, `"synthetic":true`, `"synthetic":true,"synthetic":true`, 1),
		strings.Replace(raw, `"expected_order_version":2`, `"expected_order_version":2,"expected_order_version":2`, 1),
		strings.TrimSuffix(raw, "}") + `,"actor_subject":"foreign"}`,
	} {
		_, err := decodeReferencePreparationCommand([]byte(duplicate))
		require.ErrorIs(t, err, errSupplierExchangeInvalid)
	}
	for _, invalid := range []string{
		`{}`, `null`, `{"synthetic":true}`, `{"synthetic":null,"intent":{}}`,
		`{"synthetic":true,"intent":null}`,
		`{"synthetic":true,"synthetic":true,"intent":{}}`,
		`{"synthetic":true,"intent":{},"actor_subject":"foreign"}`,
		`{"synthetic":true,"intent":{"expected_order_version":2,"connection_id":"019a55c0-1111-7111-8111-111111111114","expected_connection_version":3,"reason":"TEST","endpoint":"http://127.0.0.1:12345"}}`,
	} {
		_, err := decodeReferencePreparationCommand([]byte(invalid))
		require.ErrorIs(t, err, errSupplierExchangeInvalid, invalid)
	}
	var base map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(raw), &base))
	for field := range base {
		for _, null := range []bool{true, false} {
			var changed map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(raw), &changed))
			if null {
				changed[field] = json.RawMessage(`null`)
			} else {
				delete(changed, field)
			}
			encoded, err := json.Marshal(changed)
			require.NoError(t, err)
			_, err = decodeReferencePreparationCommand(encoded)
			require.ErrorIs(t, err, errSupplierExchangeInvalid, field)
		}
	}
	var command supplycontract.SupplierReferencePreparationInput
	require.NoError(t, json.Unmarshal([]byte(raw), &command))
	for _, change := range []func(*supplycontract.SupplierReferencePreparationInput){
		func(v *supplycontract.SupplierReferencePreparationInput) { v.Synthetic = false },
		func(v *supplycontract.SupplierReferencePreparationInput) { v.Intent.ExpectedOrderVersion = 0 },
		func(v *supplycontract.SupplierReferencePreparationInput) {
			v.Intent.ExpectedOrderVersion = 9007199254740992
		},
		func(v *supplycontract.SupplierReferencePreparationInput) { v.Intent.ExpectedConnectionVersion = 0 },
		func(v *supplycontract.SupplierReferencePreparationInput) {
			v.Intent.ExpectedConnectionVersion = 9007199254740992
		},
		func(v *supplycontract.SupplierReferencePreparationInput) { v.Intent.ConnectionID = uuid.Nil },
		func(v *supplycontract.SupplierReferencePreparationInput) { v.Intent.Reason = "" },
		func(v *supplycontract.SupplierReferencePreparationInput) { v.Intent.Reason = "TEST\nprivate reason" },
	} {
		changed := command
		change(&changed)
		encoded, err := json.Marshal(changed)
		require.NoError(t, err)
		_, err = decodeReferencePreparationCommand(encoded)
		require.ErrorIs(t, err, errSupplierExchangeInvalid)
	}
}

func TestSupplierReferencePreparationReceiptProtectsOperatorRationaleAndPrivateConfiguration(t *testing.T) {
	for _, product := range []string{"supply", "pharmacy"} {
		t.Run(product, func(t *testing.T) {
			source, scope, at := referenceApprovedProductOrderAt(t, product, time.Now().UTC().Add(-time.Minute))
			actor := supplierorder.Actor{Subject: "TEST-private-source-operator", StaffID: uuid.New()}
			connection := referenceConnectionForTransmissionTest(t, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), at)
			retained, err := prepareReferenceSupplierTransmission(source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST private preparation reason"}, source, connection, at)
			require.NoError(t, err)
			receipt, err := referencePreparationReceipt(source.OwnerTenantID, scope, retained)
			require.NoError(t, err)
			require.Equal(t, retained.ID, receipt.ID)
			require.True(t, receipt.Synthetic)
			require.Equal(t, retained.Document, receipt.Document)
			require.Equal(t, retained.SourceOrderVersion, receipt.SourceOrderVersion)
			require.Equal(t, retained.ConnectionVersion, receipt.ConnectionVersion)
			require.WithinDuration(t, retained.RecordedAt, receipt.RecordedAt, time.Microsecond)
			raw, err := json.Marshal(receipt)
			require.NoError(t, err)
			var fields map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(raw, &fields))
			require.Len(t, fields, 6)
			for _, private := range []string{actor.Subject, actor.StaffID.String(), retained.Input.Reason, retained.IntentSha256, retained.SourceInputSha256, connection.Endpoint, connection.CredentialReference, retained.ConnectionSha256, "actor_subject", "actor_staff_id", "reason", "credential_reference", "status", "acknowledgement"} {
				require.NotContains(t, string(raw), private)
			}
			wrong := scope
			wrong.location = uuid.Must(uuid.NewV7())
			_, err = referencePreparationReceipt(source.OwnerTenantID, wrong, retained)
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
			retained.IntentSha256 = "invalid"
			_, err = referencePreparationReceipt(source.OwnerTenantID, scope, retained)
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
		})
	}
}

func TestSupplierReferencePreparationAuditFailureIsUnavailable(t *testing.T) {
	for _, code := range []string{"23514", "23505"} {
		require.ErrorIs(t, referenceTransmissionInsertError(&pgconn.PgError{Code: code, TableName: "audit_events"}), errSupplierExchangeUnavailable)
		require.ErrorIs(t, referenceTransmissionInsertError(&pgconn.PgError{Code: code, TableName: "supply_supplier_reference_transmissions"}), errSupplierExchangeConflict)
	}
}
