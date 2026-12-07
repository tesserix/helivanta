package supply

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
)

func referenceDocument() supplycontract.ReferenceSupplierDocument {
	return supplycontract.ReferenceSupplierDocument{Profile: supplycontract.ReferenceSupplierProfile, ConnectionID: uuid.New(), OrderID: uuid.Must(uuid.NewV7()), Revision: 2, Lines: []supplycontract.ReferenceSupplierLine{{ID: uuid.Must(uuid.NewV7()), SupplierSku: "TEST-CAPSULE-10", Units: "10", UnitCode: "capsule"}}}
}

func referenceAcknowledgement(document supplycontract.ReferenceSupplierDocument) supplycontract.ReferenceSupplierAcknowledgement {
	return supplycontract.ReferenceSupplierAcknowledgement{Synthetic: true, Profile: document.Profile, ConnectionID: document.ConnectionID, OrderID: document.OrderID, Revision: document.Revision, Lines: []supplycontract.ReferenceSupplierAcknowledgementLine{{LineID: document.Lines[0].ID, AcceptedUnits: "6", BackorderedUnits: "3", RejectedUnits: "1"}}}
}

func TestReferenceSupplierTransmitsExactDocumentAndRetainsSeparateAcknowledgementQuantities(t *testing.T) {
	document := referenceDocument()
	expected := referenceAcknowledgement(document)
	var called atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Store(true)
		require.Equal(t, http.MethodPut, r.Method)
		require.Equal(t, "/synthetic/v1/orders/"+document.OrderID.String(), r.URL.Path)
		require.Equal(t, "Bearer synthetic-test-credential", r.Header.Get("Authorization"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		var actual supplycontract.ReferenceSupplierDocument
		require.NoError(t, json.NewDecoder(r.Body).Decode(&actual))
		require.Equal(t, document, actual)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		require.NoError(t, json.NewEncoder(w).Encode(expected))
	}))
	t.Cleanup(server.Close)
	client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
	require.NoError(t, err)
	actual, err := client.transmit(t.Context(), document, "json")
	require.NoError(t, err)
	require.True(t, called.Load())
	require.Equal(t, expected, actual)
}

func TestReferenceSupplierTransmitsDefinedCSVWithoutLosingOrderOrUnitIdentity(t *testing.T) {
	document := referenceDocument()
	expected := referenceAcknowledgement(document)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "text/csv", r.Header.Get("Content-Type"))
		rows, err := csv.NewReader(r.Body).ReadAll()
		require.NoError(t, err)
		require.Equal(t, [][]string{{"profile", "connection_id", "order_id", "revision", "line_id", "supplier_sku", "units", "unit_code"}, {document.Profile, document.ConnectionID.String(), document.OrderID.String(), "2", document.Lines[0].ID.String(), "TEST-CAPSULE-10", "10", "capsule"}}, rows)
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(expected))
	}))
	t.Cleanup(server.Close)
	client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
	require.NoError(t, err)
	actual, err := client.transmit(t.Context(), document, "csv")
	require.NoError(t, err)
	require.Equal(t, expected, actual)
}

func TestReferenceSupplierRecoversAfterResponseLossWithoutResubmitting(t *testing.T) {
	document := referenceDocument()
	expected := referenceAcknowledgement(document)
	var submissions atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			submissions.Add(1)
			connection, _, err := w.(http.Hijacker).Hijack()
			require.NoError(t, err)
			require.NoError(t, connection.Close())
			return
		}
		require.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(expected))
	}))
	t.Cleanup(server.Close)
	client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
	require.NoError(t, err)
	_, err = client.transmit(t.Context(), document, "json")
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
	actual, err := client.recover(t.Context(), document)
	require.NoError(t, err)
	require.Equal(t, expected, actual)
	require.Equal(t, int32(1), submissions.Load())
}

func TestReferenceSupplierRejectsUnboundOrContradictoryAcknowledgements(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*supplycontract.ReferenceSupplierAcknowledgement)
	}{
		{"not synthetic", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Synthetic = false }},
		{"wrong profile", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Profile = "other" }},
		{"wrong connection", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.ConnectionID = uuid.New() }},
		{"wrong order", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.OrderID = uuid.New() }},
		{"wrong revision", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Revision++ }},
		{"missing line", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines = nil }},
		{"extra line", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines = append(r.Lines, r.Lines[0]) }},
		{"foreign line", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines[0].LineID = uuid.New() }},
		{"overfilled", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines[0].AcceptedUnits = "7" }},
		{"underfilled", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines[0].AcceptedUnits = "5" }},
		{"fractional", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines[0].AcceptedUnits = "6.0" }},
		{"negative", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines[0].AcceptedUnits = "-6" }},
		{"overflow", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines[0].AcceptedUnits = "1000000001" }},
		{"missing quantity", func(r *supplycontract.ReferenceSupplierAcknowledgement) { r.Lines[0].RejectedUnits = "" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			document := referenceDocument()
			receipt := referenceAcknowledgement(document)
			test.change(&receipt)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				require.NoError(t, json.NewEncoder(w).Encode(receipt))
			}))
			t.Cleanup(server.Close)
			client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
			require.NoError(t, err)
			actual, err := client.transmit(t.Context(), document, "json")
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
			require.Empty(t, actual.Lines)
		})
	}
}

func TestReferenceSupplierRejectsAmbiguousOversizedOrNonJSONReceipts(t *testing.T) {
	document := referenceDocument()
	encoded, err := json.Marshal(referenceAcknowledgement(document))
	require.NoError(t, err)
	for _, test := range []struct{ name, media, body string }{
		{"unknown field", "application/json", strings.TrimSuffix(string(encoded), "}") + `,"approved":true}`},
		{"duplicate field", "application/json", strings.TrimSuffix(string(encoded), "}") + `,"synthetic":true}`},
		{"trailing document", "application/json", string(encoded) + "{}"},
		{"oversized", "application/json", strings.Repeat(" ", 65536) + string(encoded)},
		{"null", "application/json", "null"},
		{"wrong media", "text/plain", string(encoded)},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", test.media)
				_, _ = w.Write([]byte(test.body)) // A bounded reader may close before the oversized fixture finishes.
			}))
			t.Cleanup(server.Close)
			client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
			require.NoError(t, err)
			actual, err := client.transmit(t.Context(), document, "json")
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
			require.Empty(t, actual.Lines)
		})
	}
}

func TestReferenceSupplierRefusesNonLoopbackOrAmbiguousDestinations(t *testing.T) {
	for _, endpoint := range []string{"https://api.vendor.invalid", "http://169.254.169.254:80", "http://localhost:8080", "http://127.0.0.1", "http://127.0.0.1:8080?target=other", "http://127.0.0.1:8080?", "http://user@127.0.0.1:8080", "http://127.0.0.1:8080/private", "http://127.0.0.1:8080/#other"} {
		t.Run(endpoint, func(t *testing.T) {
			_, err := newReferenceSupplierClient(uuid.New(), endpoint, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, nil)
			require.ErrorIs(t, err, errSupplierExchangeInvalid)
		})
	}
}

func TestReferenceSupplierDoesNotForwardCredentialOnRedirect(t *testing.T) {
	document := referenceDocument()
	var redirected atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected.Store(true) }))
	t.Cleanup(other.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(server.Close)
	client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
	require.NoError(t, err)
	_, err = client.transmit(t.Context(), document, "json")
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
	require.False(t, redirected.Load())
}

func TestReferenceSupplierDistinguishesAbsentReceiptFromOutageAndConflict(t *testing.T) {
	for _, test := range []struct {
		status   int
		expected error
	}{{404, errSupplierExchangeAbsent}, {503, errSupplierExchangeUnavailable}, {409, errSupplierExchangeConflict}} {
		t.Run(http.StatusText(test.status), func(t *testing.T) {
			document := referenceDocument()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(test.status) }))
			t.Cleanup(server.Close)
			client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
			require.NoError(t, err)
			_, err = client.recover(t.Context(), document)
			require.ErrorIs(t, err, test.expected)
		})
	}
}

func TestReferenceSupplierUnavailableCredentialAndCancelledCallerMakeNoRequest(t *testing.T) {
	document := referenceDocument()
	var called atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called.Store(true) }))
	t.Cleanup(server.Close)
	client, err := newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return nil, errors.New("synthetic-private-credential-error") }, server.Client())
	require.NoError(t, err)
	_, err = client.transmit(t.Context(), document, "json")
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
	require.NotContains(t, err.Error(), "private-credential")
	client, err = newReferenceSupplierClient(document.ConnectionID, server.URL, func(context.Context) ([]byte, error) { return []byte("synthetic-test-credential"), nil }, server.Client())
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = client.transmit(ctx, document, "json")
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
	require.False(t, called.Load())
}

func TestReferenceSupplierInteroperatesWithActualNodeSimulatorAcrossProfiles(t *testing.T) {
	for _, format := range []string{"json", "csv"} {
		t.Run(format, func(t *testing.T) {
			document := referenceDocument()
			client := startReferenceSupplierSimulator(t, document, true)
			ctx := t.Context()
			var err error
			_, err = client.transmit(ctx, document, format)
			require.ErrorIs(t, err, errSupplierExchangeUnavailable)
			retained, err := client.recover(ctx, document)
			require.NoError(t, err)
			require.Equal(t, "10", retained.Lines[0].AcceptedUnits)
			require.Equal(t, "0", retained.Lines[0].BackorderedUnits)
			require.Equal(t, "0", retained.Lines[0].RejectedUnits)
			other := "csv"
			if format == "csv" {
				other = "json"
			}
			replayed, err := client.transmit(ctx, document, other)
			require.NoError(t, err)
			require.Equal(t, retained, replayed)
			document.Lines[0].Units = "11"
			_, err = client.transmit(ctx, document, format)
			require.ErrorIs(t, err, errSupplierExchangeConflict)
		})
	}
}

func startReferenceSupplierSimulator(t *testing.T, document supplycontract.ReferenceSupplierDocument, dropFirstResponse bool) *referenceSupplierClient {
	t.Helper()
	token := uuid.NewString()
	settings, err := json.Marshal(map[string]any{"connectionId": document.ConnectionID.String(), "token": token, "dropFirstResponse": dropFirstResponse})
	require.NoError(t, err)
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	fixture := filepath.Join(filepath.Dir(file), "../../../../scripts/fixtures/run-supplier-simulator.mjs")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	command := exec.CommandContext(ctx, "node", fixture, "--synthetic-test")
	command.Env = []string{}
	command.Stdin = bytes.NewReader(settings)
	output, err := command.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, command.Start())
	t.Cleanup(func() { cancel(); _ = command.Wait() }) // The process-owned loopback fixture is terminated after the test.
	ready, err := bufio.NewReader(output).ReadBytes('\n')
	require.NoError(t, err, "synthetic supplier did not become ready")
	var address struct {
		Synthetic bool `json:"synthetic"`
		Port      int  `json:"port"`
	}
	require.NoError(t, json.Unmarshal(ready, &address))
	require.True(t, address.Synthetic)
	require.Positive(t, address.Port)
	client, err := newReferenceSupplierClient(document.ConnectionID, "http://127.0.0.1:"+strconv.Itoa(address.Port), func(context.Context) ([]byte, error) { return []byte(token), nil }, nil)
	require.NoError(t, err)
	return client
}

func TestReferenceSupplierCanonicalizesLoopbackDestinations(t *testing.T) {
	for _, test := range []struct{ input, expected string }{
		{"http://127.0.0.1:012345/", "http://127.0.0.1:12345"},
		{"http://[0:0:0:0:0:0:0:1]:12345/", "http://[::1]:12345"},
		{"http://[::ffff:127.0.0.1]:12345/", "http://127.0.0.1:12345"},
	} {
		endpoint, err := referenceSupplierEndpoint(test.input)
		require.NoError(t, err)
		require.Equal(t, test.expected, endpoint)
	}
}
