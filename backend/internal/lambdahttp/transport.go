package lambdahttp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

type signedTransport struct {
	region      string
	credentials aws.CredentialsProvider
	next        http.RoundTripper
	maxBody     int64
}

// ValidOrigin restricts configured owner destinations to regional Lambda Function URLs.
func ValidOrigin(raw, region string) bool {
	u, err := url.Parse(raw)
	return err == nil && functionURL(u, region) && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && !u.ForceQuery
}

func functionURL(u *url.URL, region string) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	suffix := ".lambda-url." + region + ".on.aws"
	return regionPattern.MatchString(region) && strings.HasSuffix(u.Host, suffix) && urlIDPattern.MatchString(strings.TrimSuffix(u.Host, suffix))
}

// NewSignedTransport signs only the AWS hop, retaining the independently verified caller credential.
func NewSignedTransport(region string, credentials aws.CredentialsProvider, next http.RoundTripper, maxBody int64) (http.RoundTripper, error) {
	if !regionPattern.MatchString(region) || credentials == nil || next == nil || maxBody < 1 || maxBody > 4<<20 {
		return nil, errors.New("lambda HTTP: signed transport configuration unavailable")
	}
	return &signedTransport{region: region, credentials: credentials, next: next, maxBody: maxBody}, nil
}

func (t *signedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request != nil && request.Body != nil {
		defer request.Body.Close() //nolint:errcheck // The outbound body is replaced by a bounded immutable copy.
	}
	if request == nil || !functionURL(request.URL, t.region) {
		return nil, errors.New("lambda HTTP: owner origin refused")
	}
	var body []byte
	if request.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(request.Body, t.maxBody+1))
		if err != nil || int64(len(body)) > t.maxBody {
			return nil, errors.New("lambda HTTP: owner request body unavailable or too large")
		}
	}
	credentials, err := t.credentials.Retrieve(request.Context())
	if err != nil || !credentials.HasKeys() || (credentials.CanExpire && !credentials.Expires.After(time.Now())) {
		return nil, errors.New("lambda HTTP: owner credentials unavailable")
	}
	signed := request.Clone(request.Context())
	if signed.Header == nil {
		signed.Header = make(http.Header)
	}
	signed.Host = signed.URL.Host
	// AWS frontdoors and HTTP transports own these fields on each hop.
	for name := range signed.Header {
		lower := strings.ToLower(name)
		if lower == "host" || lower == "content-length" || lower == "forwarded" || strings.HasPrefix(lower, "x-forwarded-") || strings.HasPrefix(lower, "x-amzn-") || strings.HasPrefix(lower, "x-amz-") {
			signed.Header.Del(name)
		}
	}
	signed.Header.Del("X-Helivanta-Session-Authorization")
	if original := request.Header.Get("Authorization"); strings.HasPrefix(original, "Bearer ") {
		signed.Header.Set("X-Helivanta-Session-Authorization", original)
	}
	for _, name := range []string{"Authorization", "X-Amz-Security-Token", "X-Amz-Date", "X-Amz-Content-Sha256", "Proxy-Authorization"} {
		signed.Header.Del(name)
	}
	signed.Body = http.NoBody
	if len(body) > 0 {
		signed.Body = io.NopCloser(bytes.NewReader(body))
	}
	signed.ContentLength = int64(len(body))
	signed.GetBody = nil
	digest := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(digest[:])
	signed.Header.Set("X-Amz-Content-Sha256", payloadHash)
	rawQuery := signed.URL.RawQuery
	if err := v4.NewSigner().SignHTTP(request.Context(), credentials, signed, payloadHash, "lambda", t.region, time.Now().UTC()); err != nil {
		return nil, errors.New("lambda HTTP: owner request signing unavailable")
	}
	// SigV4 canonicalizes query ordering; wire order remains the owner's original contract.
	signed.URL.RawQuery = rawQuery
	return t.next.RoundTrip(signed)
}
