package supply

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSupplierReferenceChoicesExcludePrivateConfiguration(t *testing.T) {
	tenant := uuid.New()
	scope := sellerOrderScope{product: "supply", organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7())}
	at := time.Now().UTC()
	connection := referenceConnectionForTransmissionTest(t, tenant, scope, uuid.Must(uuid.NewV7()), at)
	choice, err := referenceConnectionChoiceAt(connection, at)
	require.NoError(t, err)
	require.Equal(t, connection.ID, choice.ID)
	require.Equal(t, connection.Name, choice.Name)
	require.Equal(t, connection.Version, choice.Version)
	require.True(t, choice.Synthetic)
	require.Equal(t, at, choice.ObservedAt)
	require.Equal(t, connection.Profile, choice.Profile)
	require.Equal(t, connection.ValidFrom, choice.ValidFrom)
	require.Equal(t, connection.ExpiresAt, choice.ExpiresAt)
	require.Equal(t, connection.RecordedAt, choice.RecordedAt)
	raw, err := json.Marshal(choice)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	require.Len(t, fields, 9)
	for _, name := range []string{"id", "synthetic", "profile", "name", "version", "valid_from", "expires_at", "recorded_at", "observed_at"} {
		require.Contains(t, fields, name)
	}
	for _, private := range []string{connection.Endpoint, connection.CredentialReference, connection.Reason, connection.ActorSubject, connection.ActorStaffID.String(), connection.ConfigurationSha256} {
		require.NotContains(t, string(raw), private)
	}
}

func TestSupplierReferenceChoicesRefuseIneligibleOrCorruptConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name        string
		change      func(*referenceSupplierConnection, time.Time)
		unavailable bool
	}{
		{"disabled", func(c *referenceSupplierConnection, _ time.Time) { c.Status = "disabled" }, false},
		{"not effective", func(c *referenceSupplierConnection, at time.Time) { c.ValidFrom = at.Add(time.Minute) }, false},
		{"expired", func(c *referenceSupplierConnection, at time.Time) { c.ExpiresAt = at }, false},
		{"future record", func(c *referenceSupplierConnection, at time.Time) { c.RecordedAt = at.Add(time.Second) }, false},
		{"corrupt fingerprint", func(c *referenceSupplierConnection, _ time.Time) { c.ConfigurationSha256 = "invalid" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tenant := uuid.New()
			scope := sellerOrderScope{product: "supply", organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7())}
			at := time.Now().UTC()
			connection := referenceConnectionForTransmissionTest(t, tenant, scope, uuid.Must(uuid.NewV7()), at)
			tc.change(&connection, at)
			if !tc.unavailable {
				var err error
				connection.ConfigurationSha256, err = referenceConnectionFingerprint(connection)
				require.NoError(t, err)
			}
			choice, err := referenceConnectionChoiceAt(connection, at)
			if tc.unavailable {
				require.ErrorIs(t, err, errSupplierExchangeUnavailable)
			} else {
				require.ErrorIs(t, err, errSupplierExchangeConflict)
			}
			require.Zero(t, choice.ID)
		})
	}
}
