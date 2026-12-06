package supply

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
	"github.com/tesserix/helivanta/pkg/suppliertrade"
)

var (
	errSupplierExchangeUnavailable = errors.New("supplier exchange unavailable")
	errSupplierExchangeInvalid     = errors.New("supplier exchange input invalid")
	errSupplierExchangeConflict    = errors.New("supplier exchange intent conflicts")
	errSupplierExchangeAbsent      = errors.New("supplier exchange acknowledgement absent")
	referenceSupplierSKU           = regexp.MustCompile(supplycontract.ReferenceSupplierSKUPattern)
	referenceSupplierUnit          = regexp.MustCompile(supplycontract.ReferenceSupplierUnitPattern)
	referenceSupplierQuantity      = regexp.MustCompile(supplycontract.ReferenceSupplierQuantityPattern)
)

type referenceSupplierClient struct {
	connection uuid.UUID
	endpoint   string
	token      func(context.Context) ([]byte, error)
	http       *http.Client
}

func newReferenceSupplierClient(connection uuid.UUID, endpoint string, token func(context.Context) ([]byte, error), client *http.Client) (*referenceSupplierClient, error) {
	normalized, err := referenceSupplierEndpoint(endpoint)
	if err != nil || !referenceSupplierID(connection) || token == nil {
		return nil, errSupplierExchangeInvalid
	}
	copyClient := http.Client{}
	if client != nil {
		copyClient = *client
	}
	if copyClient.Timeout <= 0 || copyClient.Timeout > 5*time.Second {
		copyClient.Timeout = 5 * time.Second
	}
	copyClient.Jar = nil
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &referenceSupplierClient{connection: connection, endpoint: normalized, token: token, http: &copyClient}, nil
}

func referenceSupplierID(id uuid.UUID) bool {
	return id != uuid.Nil && id.Variant() == uuid.RFC4122 && (id.Version() == 4 || id.Version() == 7)
}

func validReferenceSupplierDocument(document supplycontract.ReferenceSupplierDocument) bool {
	if document.Profile != supplycontract.ReferenceSupplierProfile || !referenceSupplierID(document.ConnectionID) || !referenceSupplierID(document.OrderID) || document.Revision < 1 || document.Revision > 9007199254740991 || len(document.Lines) < 1 || len(document.Lines) > supplycontract.ReferenceSupplierMaximumLines {
		return false
	}
	seen := make(map[uuid.UUID]bool, len(document.Lines))
	for _, line := range document.Lines {
		if !referenceSupplierID(line.ID) || seen[line.ID] || !referenceSupplierSKU.MatchString(line.SupplierSku) || !referenceSupplierQuantity.MatchString(line.Units) || !referenceSupplierUnit.MatchString(line.UnitCode) {
			return false
		}
		seen[line.ID] = true
	}
	return true
}

func validReferenceSupplierAcknowledgement(document supplycontract.ReferenceSupplierDocument, receipt supplycontract.ReferenceSupplierAcknowledgement) bool {
	if !receipt.Synthetic || receipt.Profile != document.Profile || receipt.ConnectionID != document.ConnectionID || receipt.OrderID != document.OrderID || receipt.Revision != document.Revision || len(receipt.Lines) != len(document.Lines) {
		return false
	}
	requested := make(map[uuid.UUID]string, len(document.Lines))
	for _, line := range document.Lines {
		requested[line.ID] = line.Units
	}
	for _, line := range receipt.Lines {
		units, exists := requested[line.LineID]
		if !exists {
			return false
		}
		var total int64
		for _, value := range []string{line.AcceptedUnits, line.BackorderedUnits, line.RejectedUnits} {
			if value != "0" && !referenceSupplierQuantity.MatchString(value) {
				return false
			}
			quantity, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return false
			}
			total += quantity
		}
		if strconv.FormatInt(total, 10) != units {
			return false
		}
		delete(requested, line.LineID)
	}
	return len(requested) == 0
}

func (c *referenceSupplierClient) transmit(ctx context.Context, document supplycontract.ReferenceSupplierDocument, format string) (supplycontract.ReferenceSupplierAcknowledgement, error) {
	var empty supplycontract.ReferenceSupplierAcknowledgement
	if c == nil || !validReferenceSupplierDocument(document) || document.ConnectionID != c.connection || (format != "json" && format != "csv") {
		return empty, errSupplierExchangeInvalid
	}
	raw, err := json.Marshal(document)
	mediaType := "application/json"
	if format == "csv" {
		var buffer bytes.Buffer
		writer := csv.NewWriter(&buffer)
		rows := [][]string{{"profile", "connection_id", "order_id", "revision", "line_id", "supplier_sku", "units", "unit_code"}}
		for _, line := range document.Lines {
			rows = append(rows, []string{document.Profile, document.ConnectionID.String(), document.OrderID.String(), strconv.FormatInt(document.Revision, 10), line.ID.String(), line.SupplierSku, line.Units, line.UnitCode})
		}
		err = writer.WriteAll(rows)
		raw, mediaType = buffer.Bytes(), "text/csv"
	}
	if err != nil || len(raw) > supplycontract.ReferenceSupplierMaximumBytes {
		return empty, errSupplierExchangeInvalid
	}
	return c.request(ctx, document, http.MethodPut, raw, mediaType)
}

func (c *referenceSupplierClient) request(ctx context.Context, document supplycontract.ReferenceSupplierDocument, method string, raw []byte, mediaType string) (supplycontract.ReferenceSupplierAcknowledgement, error) {
	var empty supplycontract.ReferenceSupplierAcknowledgement
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	token, err := c.token(ctx)
	if err != nil || len(token) < 16 || len(token) > 8192 || bytes.IndexFunc(token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return empty, errSupplierExchangeUnavailable
	}
	request, err := http.NewRequestWithContext(ctx, method, c.endpoint+"/synthetic/v1/orders/"+document.OrderID.String(), bytes.NewReader(raw))
	if err != nil {
		return empty, errSupplierExchangeInvalid
	}
	request.Header.Set("Authorization", "Bearer "+string(token))
	if mediaType != "" {
		request.Header.Set("Content-Type", mediaType)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return empty, errSupplierExchangeUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	if method == http.MethodGet && response.StatusCode == http.StatusNotFound {
		return empty, errSupplierExchangeAbsent
	}
	if response.StatusCode == http.StatusConflict {
		return empty, errSupplierExchangeConflict
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		return empty, errSupplierExchangeUnavailable
	}
	media, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return empty, errSupplierExchangeUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, supplycontract.ReferenceSupplierMaximumBytes+1))
	var receipt supplycontract.ReferenceSupplierAcknowledgement
	if err != nil || suppliertrade.DecodeBoundedObject(body, &receipt, supplycontract.ReferenceSupplierMaximumBytes) != nil || !validReferenceSupplierAcknowledgement(document, receipt) {
		return empty, errSupplierExchangeUnavailable
	}
	return receipt, nil
}

func (c *referenceSupplierClient) recover(ctx context.Context, document supplycontract.ReferenceSupplierDocument) (supplycontract.ReferenceSupplierAcknowledgement, error) {
	if c == nil || !validReferenceSupplierDocument(document) || document.ConnectionID != c.connection {
		return supplycontract.ReferenceSupplierAcknowledgement{}, errSupplierExchangeInvalid
	}
	return c.request(ctx, document, http.MethodGet, nil, "")
}

func referenceSupplierEndpoint(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/") || u.Opaque != "" {
		return "", errSupplierExchangeInvalid
	}
	ip, port := net.ParseIP(u.Hostname()), u.Port()
	number, err := strconv.Atoi(port)
	if ip == nil || !ip.IsLoopback() || err != nil || number < 1 || number > 65535 {
		return "", errSupplierExchangeInvalid
	}
	return "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(number)), nil
}
