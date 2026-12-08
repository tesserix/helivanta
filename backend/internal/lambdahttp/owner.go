package lambdahttp

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"golang.org/x/net/http/httpguts"
)

var gatewayRoleIDPattern = regexp.MustCompile(`^AROA[A-Z0-9]{17}$`)
var assumedRolePattern = regexp.MustCompile(`^arn:aws:sts::([0-9]{12}):assumed-role/[A-Za-z0-9_+=,.@-]{1,64}/([A-Za-z0-9_+=,.@-]{1,64})$`)
var bearerPattern = regexp.MustCompile(`^Bearer [A-Za-z0-9._~+/-]+=*$`)

// NewOwner binds the user credential relay to AWS's authenticated, immutable gateway role ID.
// The application must still verify the original user session and its current resource authority.
func NewOwner(app http.Handler, account, region, gatewayRoleID string, maxBodyBytes int) (Handler, error) {
	next, err := New(app, account, region, maxBodyBytes)
	if err != nil {
		return nil, err
	}
	if !gatewayRoleIDPattern.MatchString(gatewayRoleID) {
		return nil, errors.New("lambda HTTP: owner gateway identity unavailable")
	}
	return func(ctx context.Context, event *events.LambdaFunctionURLRequest) (*events.LambdaFunctionURLStreamingResponse, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Only Function URL authorizer metadata proves the workload; headers never grant ingress.
		if event == nil || event.RequestContext.Authorizer == nil || event.RequestContext.Authorizer.IAM == nil {
			return refused(http.StatusForbidden), nil
		}
		iam := event.RequestContext.Authorizer.IAM
		principal := assumedRolePattern.FindStringSubmatch(iam.UserARN)
		if len(principal) != 3 || iam.AccountID != account || principal[1] != account || iam.UserID != gatewayRoleID+":"+principal[2] {
			return refused(http.StatusForbidden), nil
		}
		current := *event
		current.Headers = make(map[string]string, len(event.Headers))
		current.RequestContext.Authorizer = nil
		seen := make(map[string]bool, len(event.Headers))
		headerBytes := 0
		for key, value := range event.Headers {
			headerBytes += len(key) + len(value)
			name := http.CanonicalHeaderKey(key)
			if !httpguts.ValidHeaderFieldName(key) || !httpguts.ValidHeaderFieldValue(value) || seen[name] {
				return refused(http.StatusBadRequest), nil
			}
			seen[name] = true
			switch name {
			case "X-Helivanta-Session-Authorization":
				if len(value) > 16<<10 || !bearerPattern.MatchString(value) {
					return refused(http.StatusBadRequest), nil
				}
				current.Headers["Authorization"] = value
			case "Authorization", "X-Amz-Security-Token", "X-Amz-Date", "X-Amz-Content-Sha256", "Proxy-Authorization":
				continue
			default:
				current.Headers[name] = value
			}
		}
		for _, cookie := range event.Cookies {
			headerBytes += len(cookie)
		}
		if headerBytes > 32<<10 {
			return refused(http.StatusRequestHeaderFieldsTooLarge), nil
		}
		return next(ctx, &current)
	}, nil
}
