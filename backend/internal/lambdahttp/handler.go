// Package lambdahttp preserves Helivanta's HTTP boundary on IAM-protected Lambda Function URLs.
package lambdahttp

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambdaurl"
	"golang.org/x/net/http/httpguts"
)

// Handler is the streaming Function URL contract implemented by AWS's runtime SDK.
type Handler func(context.Context, *events.LambdaFunctionURLRequest) (*events.LambdaFunctionURLStreamingResponse, error)

var accountPattern = regexp.MustCompile(`^[0-9]{12}$`)
var regionPattern = regexp.MustCompile(`^[a-z]{2}(?:-[a-z0-9]+)+-[0-9]+$`)
var urlIDPattern = regexp.MustCompile(`^[a-z0-9]+$`)

// New validates AWS ingress metadata before passing a bounded request to the existing handler.
func New(app http.Handler, account, region string, maxBodyBytes int) (Handler, error) {
	return newHandler(app, account, region, maxBodyBytes, false)
}

// NewCloudFront accepts AWS service callers whose signing account differs from
// the function owner. The IAM-only URL resource policy must restrict invocation
// to the owning CloudFront distribution; event metadata is not authorization.
func NewCloudFront(app http.Handler, account, region string, maxBodyBytes int) (Handler, error) {
	return newHandler(app, account, region, maxBodyBytes, true)
}

func newHandler(app http.Handler, account, region string, maxBodyBytes int, serviceCaller bool) (Handler, error) {
	if app == nil || !accountPattern.MatchString(account) || !regionPattern.MatchString(region) || maxBodyBytes < 1 || maxBodyBytes > 4<<20 {
		return nil, errors.New("lambda HTTP: invalid runtime configuration")
	}
	serve := lambdaurl.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.TLS = &tls.ConnectionState{HandshakeComplete: true}
		app.ServeHTTP(w, r)
	}))
	return func(ctx context.Context, event *events.LambdaFunctionURLRequest) (*events.LambdaFunctionURLStreamingResponse, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if event == nil || event.Version != "2.0" || !validCaller(event, account, serviceCaller) {
			return refused(http.StatusBadRequest), nil
		}
		domain := event.RequestContext.DomainName
		suffix := ".lambda-url." + region + ".on.aws"
		peer, err := netip.ParseAddr(event.RequestContext.HTTP.SourceIP)
		if !strings.HasSuffix(domain, suffix) || !urlIDPattern.MatchString(strings.TrimSuffix(domain, suffix)) || err != nil || peer.Zone() != "" || peer.IsUnspecified() || peer.IsMulticast() || !httpguts.ValidHeaderFieldName(event.RequestContext.HTTP.Method) {
			return refused(http.StatusBadRequest), nil
		}
		if !strings.HasPrefix(event.RawPath, "/") || strings.ContainsAny(event.RawPath, "?#\r\n") || strings.ContainsAny(event.RawQueryString, "#\r\n") || len(event.RawPath)+len(event.RawQueryString) > 16<<10 {
			return refused(http.StatusBadRequest), nil
		}
		if _, err := url.ParseRequestURI(event.RawPath); err != nil {
			return refused(http.StatusBadRequest), nil
		}
		current := *event
		current.Headers = make(map[string]string, len(event.Headers)+1)
		headerBytes := 0
		for key, value := range event.Headers {
			headerBytes += len(key) + len(value)
			if !httpguts.ValidHeaderFieldName(key) || !httpguts.ValidHeaderFieldValue(value) {
				return refused(http.StatusBadRequest), nil
			}
			switch http.CanonicalHeaderKey(key) {
			case "Host", "Cookie", "Forwarded", "X-Forwarded-For", "X-Real-Ip", "X-Forwarded-Proto", "X-Forwarded-Host":
				continue
			}
			current.Headers[key] = value
		}
		for _, cookie := range event.Cookies {
			headerBytes += len(cookie)
			if !httpguts.ValidHeaderFieldValue(cookie) {
				return refused(http.StatusBadRequest), nil
			}
		}
		if headerBytes > 32<<10 {
			return refused(http.StatusRequestHeaderFieldsTooLarge), nil
		}
		if len(event.Cookies) > 0 {
			current.Headers["Cookie"] = strings.Join(event.Cookies, "; ")
		}
		if event.IsBase64Encoded {
			if len(event.Body) > base64.StdEncoding.EncodedLen(maxBodyBytes) {
				return refused(http.StatusRequestEntityTooLarge), nil
			}
			decoded, err := base64.StdEncoding.DecodeString(event.Body)
			if err != nil {
				return refused(http.StatusBadRequest), nil
			}
			current.Body = string(decoded)
			current.IsBase64Encoded = false
		}
		if len(current.Body) > maxBodyBytes {
			return refused(http.StatusRequestEntityTooLarge), nil
		}
		response, err := serve(ctx, &current)
		if err != nil {
			return refused(http.StatusBadRequest), nil
		}
		return response, nil
	}, nil
}

func refused(status int) *events.LambdaFunctionURLStreamingResponse {
	return &events.LambdaFunctionURLStreamingResponse{
		StatusCode: status,
		Headers:    map[string]string{"Content-Type": "application/json", "Cache-Control": "no-store"},
		Body:       io.NopCloser(strings.NewReader(`{"error":"invalid_request","message":"Lambda HTTP ingress refused this request."}`)),
	}
}

func validCaller(event *events.LambdaFunctionURLRequest, account string, serviceCaller bool) bool {
	if event.RequestContext.AccountID == account {
		return true
	}
	if !serviceCaller || !accountPattern.MatchString(event.RequestContext.AccountID) || event.RequestContext.Authorizer == nil || event.RequestContext.Authorizer.IAM == nil {
		return false
	}
	iam := event.RequestContext.Authorizer.IAM
	return iam.AccountID == event.RequestContext.AccountID && iam.UserARN != "" && iam.UserID != ""
}
