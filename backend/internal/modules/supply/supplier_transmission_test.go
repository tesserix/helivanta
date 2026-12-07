package supply

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
)

func referenceApprovedSourceOrder(t *testing.T) (supplierorder.SupplierOrder, sellerOrderScope, time.Time) {
	t.Helper()
	return referenceApprovedSourceOrderAt(t, time.Date(2026, 12, 6, 1, 0, 0, 0, time.UTC))
}

func referenceApprovedSourceOrderAt(t *testing.T, at time.Time) (supplierorder.SupplierOrder, sellerOrderScope, time.Time) {
	return referenceApprovedProductOrderAt(t, "supply", at)
}

func referenceApprovedProductOrderAt(t *testing.T, product string, at time.Time) (supplierorder.SupplierOrder, sellerOrderScope, time.Time) {
	t.Helper()
	version, registration, binding, hospital, department := uuid.New(), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.New(), uuid.Must(uuid.NewV7())
	one := int64(1)
	seller := suppliertrade.Endpoint{TenantID: uuid.New(), Product: product, OrganizationID: uuid.Must(uuid.NewV7()), LocationID: uuid.Must(uuid.NewV7()), OrganizationVersion: 1, LocationVersion: 1, LicenceID: uuid.Must(uuid.NewV7()), LicenceVersion: 1, Jurisdiction: "IN-MH"}
	if product == "pharmacy" {
		sellerRegistration := uuid.Must(uuid.NewV7())
		seller.RegistrationID, seller.RegistrationVersion = &sellerRegistration, &one
	}
	buyer := suppliertrade.Endpoint{TenantID: uuid.New(), Product: "pharmacy", OrganizationID: uuid.Must(uuid.NewV7()), LocationID: uuid.Must(uuid.NewV7()), OrganizationVersion: 1, LocationVersion: 1, LicenceID: uuid.Must(uuid.NewV7()), LicenceVersion: 1, Jurisdiction: "IN-OD", RegistrationID: &registration, RegistrationVersion: &one, HospitalID: &hospital, BindingID: &binding, BindingVersion: &one}
	terms := suppliertrade.Terms{Seller: seller, Buyer: buyer, Category: "prescription", Currency: "INR", ValidFrom: at.Add(-time.Hour), ExpiresAt: at.Add(48 * time.Hour), TermsReference: "TEST retained terms"}
	hash, err := suppliertrade.TermsDigest(terms)
	require.NoError(t, err)
	buyerSigner, sellerSigner := "TEST-buyer-relationship-reviewer", "TEST-source-relationship-reviewer"
	relationship := suppliertrade.Relationship{ID: uuid.Must(uuid.NewV7()), OwnerTenantID: buyer.TenantID, Side: "buyer", Terms: terms, TermsSha256: hash, Status: "active", Version: 3, AuthorityEpoch: 2, RemoteEpoch: 2, SignedBy: &buyerSigner, RemoteSignedBy: &sellerSigner}
	productReference := supplierorder.SupplierOrderProduct{Owner: product, ProductID: uuid.New(), VersionID: &version}
	if product == "pharmacy" {
		productReference.ProductID, productReference.VersionID, productReference.Version = uuid.Must(uuid.NewV7()), nil, &one
	}
	input := supplierorder.SupplierOrderInput{RelationshipID: relationship.ID, TermsSha256: hash, PurchaseOrderReference: "TEST-PO-REFERENCE", QuoteReference: "TEST quote revision", ExpiresAt: at.Add(24 * time.Hour), Reason: "TEST buyer reason never sent to supplier fixture", Lines: []supplierorder.SupplierOrderLine{{ID: uuid.Must(uuid.NewV7()), Product: productReference, QuantityUnits: 10, UnitCode: "capsule"}}}
	order, err := supplierorder.Prepare(uuid.Must(uuid.NewV7()), relationship, input, supplierorder.Actor{Subject: "TEST-buyer-maker", StaffID: uuid.New()}, at)
	require.NoError(t, err)
	order.BuyerDepartmentID = &department
	_, exchange, err := supplierorder.Decide(order, supplierorder.SupplierOrderDecisionInput{ExpectedVersion: 1, Decision: "approve", Reason: "TEST independent buyer approval"}, supplierorder.Actor{Subject: "TEST-buyer-reviewer", StaffID: uuid.New()}, at.Add(time.Second))
	require.NoError(t, err)
	require.NotNil(t, exchange)
	source, err := supplierorder.Apply(nil, *exchange, seller.TenantID, at.Add(2*time.Second))
	require.NoError(t, err)
	return source, sellerOrderScope{product: seller.Product, organization: seller.OrganizationID, location: seller.LocationID, order: order.ID}, at.Add(3 * time.Second)
}

func referenceApprovedSiblingOrderAt(t *testing.T, original supplierorder.SupplierOrder, at time.Time) (supplierorder.SupplierOrder, sellerOrderScope, time.Time) {
	t.Helper()
	buyerSigner, sellerSigner := "TEST-buyer-relationship-reviewer", "TEST-source-relationship-reviewer"
	relationship := suppliertrade.Relationship{ID: original.Input.RelationshipID, OwnerTenantID: original.Terms.Buyer.TenantID, Side: "buyer", Terms: original.Terms, TermsSha256: original.Input.TermsSha256, Status: "active", Version: 3, AuthorityEpoch: 2, RemoteEpoch: 2, SignedBy: &buyerSigner, RemoteSignedBy: &sellerSigner}
	input := original.Input
	input.PurchaseOrderReference = "TEST-PO-" + uuid.NewString()
	input.Lines = append([]supplierorder.SupplierOrderLine(nil), input.Lines...)
	for i := range input.Lines {
		input.Lines[i].ID = uuid.Must(uuid.NewV7())
	}
	order, err := supplierorder.Prepare(uuid.Must(uuid.NewV7()), relationship, input, supplierorder.Actor{Subject: "TEST-buyer-maker", StaffID: uuid.New()}, at)
	require.NoError(t, err)
	order.BuyerDepartmentID = original.BuyerDepartmentID
	_, exchange, err := supplierorder.Decide(order, supplierorder.SupplierOrderDecisionInput{ExpectedVersion: 1, Decision: "approve", Reason: "TEST independent sibling approval"}, supplierorder.Actor{Subject: "TEST-buyer-reviewer", StaffID: uuid.New()}, at.Add(time.Second))
	require.NoError(t, err)
	require.NotNil(t, exchange)
	seller := original.Terms.Seller
	source, err := supplierorder.Apply(nil, *exchange, seller.TenantID, at.Add(2*time.Second))
	require.NoError(t, err)
	return source, sellerOrderScope{product: seller.Product, organization: seller.OrganizationID, location: seller.LocationID, order: order.ID}, at.Add(3 * time.Second)
}

func TestSupplierTransmissionBindsBuyerApprovedSourceAndStableRemoteIdentity(t *testing.T) {
	order, scope, at := referenceApprovedSourceOrder(t)
	actor := supplierorder.Actor{Subject: "TEST-source-transmission-operator", StaffID: uuid.New()}
	id, connection := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	input := supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: order.Version, ConnectionID: connection, ExpectedConnectionVersion: 1, Reason: "TEST reference-protocol rehearsal"}
	retained, err := prepareReferenceSupplierTransmission(order.OwnerTenantID, scope, id, actor, input, order, referenceConnectionForTransmissionTest(t, order.OwnerTenantID, scope, connection, at), at)
	require.NoError(t, err)
	require.Equal(t, id, retained.ID)
	require.Equal(t, order.OwnerTenantID, retained.OwnerTenantID)
	require.Equal(t, order.InputSha256, retained.SourceInputSha256)
	require.Equal(t, order.Version, retained.SourceOrderVersion)
	require.Equal(t, order.RemoteEpoch, retained.SourceBuyerEpoch)
	require.Equal(t, order.ID, retained.Document.OrderID)
	require.NotEqual(t, id, retained.Document.OrderID)
	require.Equal(t, order.RemoteEpoch, retained.Document.Revision)
	require.Equal(t, connection, retained.Document.ConnectionID)
	require.Equal(t, input.ExpectedConnectionVersion, retained.ConnectionVersion)
	require.NotEmpty(t, retained.ConnectionSha256)
	require.Equal(t, supplycontract.ReferenceSupplierProfile, retained.Document.Profile)
	require.Equal(t, []supplycontract.ReferenceSupplierLine{{ID: order.Input.Lines[0].ID, SupplierSku: "TEST-" + strings.ToUpper(order.Input.Lines[0].Product.ProductID.String()), Units: "10", UnitCode: "capsule"}}, retained.Document.Lines)
	require.Equal(t, actor.Subject, retained.ActorSubject)
	require.Equal(t, actor.StaffID, retained.ActorStaffID)
	require.Equal(t, at, retained.RecordedAt)
	wire, err := json.Marshal(retained.Document)
	require.NoError(t, err)
	require.NotContains(t, string(wire), actor.Subject)
	require.NotContains(t, string(wire), order.Input.Reason)
	require.Equal(t, "incoming", order.Status)
}

type referenceTransmissionFixture struct {
	tenant     uuid.UUID
	scope      sellerOrderScope
	id         uuid.UUID
	actor      supplierorder.Actor
	input      supplycontract.SupplierReferenceTransmissionInput
	order      supplierorder.SupplierOrder
	connection referenceSupplierConnection
	at         time.Time
}

func newReferenceTransmissionFixture(t *testing.T) referenceTransmissionFixture {
	t.Helper()
	order, scope, at := referenceApprovedSourceOrder(t)
	connectionID := uuid.Must(uuid.NewV7())
	return referenceTransmissionFixture{tenant: order.OwnerTenantID, scope: scope, id: uuid.Must(uuid.NewV7()), actor: supplierorder.Actor{Subject: "TEST-source-transmission-operator", StaffID: uuid.New()}, input: supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: order.Version, ConnectionID: connectionID, ExpectedConnectionVersion: 1, Reason: "TEST reference-protocol rehearsal"}, order: order, connection: referenceConnectionForTransmissionTest(t, order.OwnerTenantID, scope, connectionID, at), at: at}
}

func (f referenceTransmissionFixture) prepare() (supplycontract.SupplierReferenceTransmission, error) {
	return prepareReferenceSupplierTransmission(f.tenant, f.scope, f.id, f.actor, f.input, f.order, f.connection, f.at)
}

func TestSupplierTransmissionRejectsWrongSourceStaleOrUnapprovedEvidence(t *testing.T) {
	for _, test := range []struct {
		name     string
		change   func(*referenceTransmissionFixture)
		expected error
	}{
		{"stale version", func(f *referenceTransmissionFixture) { f.input.ExpectedOrderVersion++ }, errSupplierExchangeConflict},
		{"foreign tenant", func(f *referenceTransmissionFixture) { f.tenant = uuid.New() }, supplierorder.ErrIneligible},
		{"wrong organization", func(f *referenceTransmissionFixture) { f.scope.organization = uuid.Must(uuid.NewV7()) }, supplierorder.ErrIneligible},
		{"wrong location", func(f *referenceTransmissionFixture) { f.scope.location = uuid.Must(uuid.NewV7()) }, supplierorder.ErrIneligible},
		{"wrong product owner", func(f *referenceTransmissionFixture) { f.scope.product = "pharmacy" }, supplierorder.ErrIneligible},
		{"wrong order path", func(f *referenceTransmissionFixture) { f.scope.order = uuid.Must(uuid.NewV7()) }, supplierorder.ErrIneligible},
		{"borrowed hospital", func(f *referenceTransmissionFixture) {
			f.scope.hospital = uuid.New()
			f.scope.department = uuid.Must(uuid.NewV7())
		}, supplierorder.ErrIneligible},
		{"orphan department", func(f *referenceTransmissionFixture) { f.scope.department = uuid.Must(uuid.NewV7()) }, supplierorder.ErrIneligible},
		{"cancelled", func(f *referenceTransmissionFixture) {
			f.order.RemotePhase = "cancel_requested"
			f.order.Status = "cancelled"
		}, errSupplierExchangeConflict},
		{"expired order", func(f *referenceTransmissionFixture) { f.at = f.order.Input.ExpiresAt }, errSupplierExchangeConflict},
		{"future source observation", func(f *referenceTransmissionFixture) { f.at = f.order.UpdatedAt.Add(-time.Microsecond) }, errSupplierExchangeConflict},
		{"corrupt original digest", func(f *referenceTransmissionFixture) { f.order.InputSha256 = strings.Repeat("0", 64) }, errSupplierExchangeInvalid},
		{"missing command v7", func(f *referenceTransmissionFixture) { f.id = uuid.New() }, errSupplierExchangeInvalid},
		{"missing connection", func(f *referenceTransmissionFixture) { f.input.ConnectionID = uuid.Nil }, errSupplierExchangeInvalid},
		{"missing actor Staff", func(f *referenceTransmissionFixture) { f.actor.StaffID = uuid.Nil }, errSupplierExchangeInvalid},
		{"blank reason", func(f *referenceTransmissionFixture) { f.input.Reason = " " }, errSupplierExchangeInvalid},
		{"missing observation", func(f *referenceTransmissionFixture) { f.at = time.Time{} }, errSupplierExchangeInvalid},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newReferenceTransmissionFixture(t)
			test.change(&fixture)
			retained, err := fixture.prepare()
			require.ErrorIs(t, err, test.expected)
			require.Equal(t, uuid.Nil, retained.ID)
			require.Empty(t, retained.Document.Lines)
		})
	}
}

func TestSupplierTransmissionFingerprintExcludesAttemptIdentityAndBindsActorAndIntent(t *testing.T) {
	fixture := newReferenceTransmissionFixture(t)
	original, err := fixture.prepare()
	require.NoError(t, err)
	require.Len(t, original.IntentSha256, 64)
	fixture.id, fixture.at = uuid.Must(uuid.NewV7()), fixture.at.Add(time.Second)
	repeated, err := fixture.prepare()
	require.NoError(t, err)
	require.Equal(t, original.IntentSha256, repeated.IntentSha256)
	require.Equal(t, original.Document, repeated.Document)
	fixture.actor.StaffID = uuid.New()
	changedActor, err := fixture.prepare()
	require.NoError(t, err)
	require.NotEqual(t, original.IntentSha256, changedActor.IntentSha256)
	fixture.actor.StaffID = original.ActorStaffID
	fixture.input.Reason = "TEST changed preparation intent"
	changedIntent, err := fixture.prepare()
	require.NoError(t, err)
	require.NotEqual(t, original.IntentSha256, changedIntent.IntentSha256)
	require.Equal(t, original.Document, changedIntent.Document)
}

func TestSupplierTransmissionRemoteIdentityDoesNotChangeAfterLocalSellerAcceptance(t *testing.T) {
	fixture := newReferenceTransmissionFixture(t)
	original, err := fixture.prepare()
	require.NoError(t, err)
	accepted, _, err := supplierorder.Decide(fixture.order, supplierorder.SupplierOrderDecisionInput{ExpectedVersion: fixture.order.Version, Decision: "approve", Reason: "TEST independent source decision"}, supplierorder.Actor{Subject: "TEST-source-order-reviewer", StaffID: uuid.New()}, fixture.at)
	require.NoError(t, err)
	fixture.order, fixture.input.ExpectedOrderVersion = accepted, accepted.Version
	fixture.at = fixture.at.Add(time.Second)
	retained, err := fixture.prepare()
	require.NoError(t, err)
	require.Equal(t, original.Document, retained.Document)
	require.Greater(t, retained.SourceOrderVersion, original.SourceOrderVersion)
	require.Equal(t, original.SourceBuyerEpoch, retained.SourceBuyerEpoch)
	require.NotEqual(t, original.IntentSha256, retained.IntentSha256)
}

func TestSupplierTransmissionRetainedDecoderBindsTheOriginalScopeAndFingerprint(t *testing.T) {
	fixture := newReferenceTransmissionFixture(t)
	retained, err := fixture.prepare()
	require.NoError(t, err)
	raw, err := json.Marshal(retained)
	require.NoError(t, err)
	recovered, err := decodeReferenceSupplierTransmission(raw, fixture.tenant, fixture.scope, fixture.id)
	require.NoError(t, err)
	require.Equal(t, retained, recovered)
	for _, test := range []struct {
		name   string
		change func(*supplycontract.SupplierReferenceTransmission)
	}{
		{"wrong actor", func(r *supplycontract.SupplierReferenceTransmission) { r.ActorSubject = "TEST-changed-actor" }},
		{"wrong reason", func(r *supplycontract.SupplierReferenceTransmission) { r.Input.Reason = "TEST-changed-reason" }},
		{"wrong units", func(r *supplycontract.SupplierReferenceTransmission) { r.Document.Lines[0].Units = "999" }},
		{"wrong original digest", func(r *supplycontract.SupplierReferenceTransmission) { r.SourceInputSha256 = strings.Repeat("0", 64) }},
		{"wrong revision", func(r *supplycontract.SupplierReferenceTransmission) { r.Document.Revision++ }},
		{"wrong connection", func(r *supplycontract.SupplierReferenceTransmission) { r.Document.ConnectionID = uuid.New() }},
		{"wrong command", func(r *supplycontract.SupplierReferenceTransmission) { r.ID = uuid.Must(uuid.NewV7()) }},
		{"missing timestamp", func(r *supplycontract.SupplierReferenceTransmission) { r.RecordedAt = time.Time{} }},
		{"broken source scope", func(r *supplycontract.SupplierReferenceTransmission) { r.SourceLocationID = uuid.Must(uuid.NewV7()) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			var changed supplycontract.SupplierReferenceTransmission
			require.NoError(t, json.Unmarshal(raw, &changed))
			test.change(&changed)
			body, err := json.Marshal(changed)
			require.NoError(t, err)
			result, err := decodeReferenceSupplierTransmission(body, fixture.tenant, fixture.scope, fixture.id)
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
			require.Zero(t, result.ID)
		})
	}
	for _, body := range [][]byte{[]byte(`{}`), []byte(`null`), append(raw, []byte(` {}`)...), []byte(`{"id":null,"id":null}`), []byte(`{"unknown":true}`), []byte(strings.Repeat(" ", 65537))} {
		result, err := decodeReferenceSupplierTransmission(body, fixture.tenant, fixture.scope, fixture.id)
		require.ErrorIs(t, err, errSupplierExchangeUnavailable)
		require.Zero(t, result.ID)
	}
	foreign := fixture.scope
	foreign.department = uuid.Must(uuid.NewV7())
	_, err = decodeReferenceSupplierTransmission(raw, fixture.tenant, foreign, fixture.id)
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
	_, err = decodeReferenceSupplierTransmission(raw, uuid.New(), fixture.scope, fixture.id)
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
}

func referenceConnectionForTransmissionTest(t *testing.T, tenant uuid.UUID, scope sellerOrderScope, id uuid.UUID, at time.Time) referenceSupplierConnection {
	t.Helper()
	c := referenceSupplierConnection{TenantID: tenant, ID: id, Version: 1, SourceProduct: scope.product, SourceOrganizationID: scope.organization, SourceLocationID: scope.location, Name: "TEST source counterparty", Profile: supplycontract.ReferenceSupplierProfile, Endpoint: "http://127.0.0.1:12345", CredentialReference: "synthetic-test/" + tenant.String() + "/" + id.String(), Status: "active", Reason: "TEST source connection fixture", ValidFrom: at.Add(-time.Hour), ExpiresAt: at.Add(time.Hour), RecordedAt: at.Add(-time.Minute), ActorSubject: "TEST-configuration-operator", ActorStaffID: uuid.New()}
	if scope.hospital != uuid.Nil {
		c.SourceHospitalID, c.SourceDepartmentID = &scope.hospital, &scope.department
	}
	var err error
	c.ConfigurationSha256, err = referenceConnectionFingerprint(c)
	require.NoError(t, err)
	return c
}

func TestSupplierTransmissionRejectsDisabledConnectionBeforeFreezing(t *testing.T) {
	fixture := newReferenceTransmissionFixture(t)
	fixture.connection.Status = "disabled"
	var err error
	fixture.connection.ConfigurationSha256, err = referenceConnectionFingerprint(fixture.connection)
	require.NoError(t, err)
	result, err := fixture.prepare()
	require.ErrorIs(t, err, errSupplierExchangeConflict)
	require.Zero(t, result.ID)
}

func TestSupplierTransmissionRequiresCurrentExactConnectionBinding(t *testing.T) {
	for _, test := range []struct {
		name     string
		change   func(*referenceTransmissionFixture)
		expected error
	}{
		{"missing expected connection revision", func(f *referenceTransmissionFixture) { f.input.ExpectedConnectionVersion = 0 }, errSupplierExchangeInvalid},
		{"stale expected connection revision", func(f *referenceTransmissionFixture) { f.input.ExpectedConnectionVersion++ }, errSupplierExchangeConflict},
		{"different connection", func(f *referenceTransmissionFixture) { f.connection.ID = uuid.Must(uuid.NewV7()) }, supplierorder.ErrIneligible},
		{"foreign tenant", func(f *referenceTransmissionFixture) { f.connection.TenantID = uuid.New() }, supplierorder.ErrIneligible},
		{"foreign location", func(f *referenceTransmissionFixture) { f.connection.SourceLocationID = uuid.Must(uuid.NewV7()) }, supplierorder.ErrIneligible},
		{"future effective connection", func(f *referenceTransmissionFixture) { f.connection.ValidFrom = f.at.Add(time.Minute) }, errSupplierExchangeConflict},
		{"expired connection", func(f *referenceTransmissionFixture) { f.connection.ExpiresAt = f.at }, errSupplierExchangeConflict},
		{"future configuration evidence", func(f *referenceTransmissionFixture) { f.connection.RecordedAt = f.at.Add(time.Second) }, errSupplierExchangeConflict},
		{"non-reference endpoint", func(f *referenceTransmissionFixture) { f.connection.Endpoint = "https://supplier.invalid" }, errSupplierExchangeUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newReferenceTransmissionFixture(t)
			test.change(&fixture)
			var err error
			fixture.connection.ConfigurationSha256, err = referenceConnectionFingerprint(fixture.connection)
			require.NoError(t, err)
			result, err := fixture.prepare()
			require.ErrorIs(t, err, test.expected)
			require.Zero(t, result.ID)
		})
	}
	fixture := newReferenceTransmissionFixture(t)
	fixture.connection.ConfigurationSha256 = strings.Repeat("0", 64)
	result, err := fixture.prepare()
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
	require.Zero(t, result.ID)
}

func TestSupplierTransmissionFingerprintBindsConnectionWithoutDisclosingConfiguration(t *testing.T) {
	fixture := newReferenceTransmissionFixture(t)
	original, err := fixture.prepare()
	require.NoError(t, err)
	fixture.connection.Version++
	fixture.input.ExpectedConnectionVersion++
	fixture.connection.ConfigurationSha256, err = referenceConnectionFingerprint(fixture.connection)
	require.NoError(t, err)
	changed, err := fixture.prepare()
	require.NoError(t, err)
	require.Equal(t, original.Document, changed.Document)
	require.NotEqual(t, original.IntentSha256, changed.IntentSha256)
	require.NotEqual(t, original.ConnectionSha256, changed.ConnectionSha256)
	raw, err := json.Marshal(changed.Document)
	require.NoError(t, err)
	for _, private := range []string{fixture.connection.Endpoint, fixture.connection.CredentialReference, fixture.connection.Name, fixture.connection.Reason, fixture.connection.ActorSubject, fixture.connection.ActorStaffID.String()} {
		require.NotContains(t, string(raw), private)
	}
}
