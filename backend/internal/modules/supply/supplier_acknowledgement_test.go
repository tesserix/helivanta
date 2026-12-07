package supply

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module data-only contract.
)

func TestReferenceSupplierAcknowledgementNormalizationPreservesEveryQuantity(t *testing.T) {
	document := referenceDocument()
	second := document.Lines[0]
	second.ID = uuid.Must(uuid.NewV7())
	document.Lines = append(document.Lines, second)
	ack := referenceAcknowledgement(document)
	secondReceipt := ack.Lines[0]
	secondReceipt.LineID = second.ID
	ack.Lines = append(ack.Lines, secondReceipt)
	original := slices.Clone(ack.Lines)
	slices.Reverse(ack.Lines)
	normalized, err := normalizeReferenceAcknowledgement(document, ack)
	require.NoError(t, err)
	require.Equal(t, original, normalized.Lines)
	require.Equal(t, second.ID, ack.Lines[0].LineID)
	normalized.Lines[0].AcceptedUnits = "0"
	require.Equal(t, "6", ack.Lines[1].AcceptedUnits)
}

func TestReferenceSupplierAcknowledgementEvidenceDecoderRejectsChangedHistory(t *testing.T) {
	fixture := newReferenceTransmissionFixture(t)
	parent, err := fixture.prepare()
	require.NoError(t, err)
	r := supplycontract.SupplierReferenceAcknowledgementEvidence{ID: uuid.Must(uuid.NewV7()), OwnerTenantID: parent.OwnerTenantID, TransmissionID: parent.ID, TransmissionIntentSha256: parent.IntentSha256, Acknowledgement: referenceAcknowledgement(parent.Document), ActorSubject: fixture.actor.Subject, ActorStaffID: fixture.actor.StaffID, RecordedAt: parent.RecordedAt.Add(time.Second)}
	r.EvidenceSha256, err = referenceAcknowledgementFingerprint(r)
	require.NoError(t, err)
	raw, err := json.Marshal(r)
	require.NoError(t, err)
	decoded, err := decodeReferenceAcknowledgementEvidence(raw, parent)
	require.NoError(t, err)
	require.Equal(t, r, decoded)
	for _, test := range []struct {
		name   string
		change func(*supplycontract.SupplierReferenceAcknowledgementEvidence)
	}{
		{"wrong tenant", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) { r.OwnerTenantID = uuid.New() }},
		{"wrong transmission", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) {
			r.TransmissionID = uuid.Must(uuid.NewV7())
		}},
		{"wrong actor", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) {
			r.ActorSubject = "TEST-altered-observer"
		}},
		{"wrong Staff", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) { r.ActorStaffID = uuid.New() }},
		{"wrong timestamp", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) {
			r.RecordedAt = r.RecordedAt.Add(time.Second)
		}},
		{"before preparation", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) {
			r.RecordedAt = parent.RecordedAt.Add(-time.Second)
		}},
		{"missing synthetic marker", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) { r.Acknowledgement.Synthetic = false }},
		{"different conserved split", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) {
			r.Acknowledgement.Lines[0].AcceptedUnits = "5"
			r.Acknowledgement.Lines[0].BackorderedUnits = "4"
		}},
		{"unconserved units", func(r *supplycontract.SupplierReferenceAcknowledgementEvidence) {
			r.Acknowledgement.Lines[0].AcceptedUnits = "5"
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var changed supplycontract.SupplierReferenceAcknowledgementEvidence
			require.NoError(t, json.Unmarshal(raw, &changed))
			test.change(&changed)
			body, err := json.Marshal(changed)
			require.NoError(t, err)
			result, err := decodeReferenceAcknowledgementEvidence(body, parent)
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
			require.Zero(t, result.ID)
		})
	}
}
