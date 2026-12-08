package globalapi

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/require"
)

func TestAWSOwnerTransportRequiresRegionalOriginsAndCurrentCredentialProvider(t *testing.T) {
	cfg := Config{
		Upstreams: map[string]string{"platform": "https://testowner.lambda-url.ap-south-1.on.aws"},
		Timeout:   time.Second, MaxBodyBytes: 4 << 20, TransportSecurity: "aws-lambda", AWSRegion: "ap-south-1",
	}
	_, err := New(cfg)
	require.Error(t, err, "an AWS destination cannot silently fall back to unsigned HTTPS")
	cfg.AWSCredentials = aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		t.Fatal("constructing the router must not retrieve credentials or contact an owner")
		return aws.Credentials{}, nil
	})
	_, err = New(cfg)
	require.NoError(t, err)
	cfg.Upstreams["platform"] = "https://testowner.lambda-url.us-east-1.on.aws"
	_, err = New(cfg)
	require.ErrorContains(t, err, "invalid Lambda owner origin")
	cfg.Upstreams["platform"] = "https://platform.example.invalid"
	_, err = New(cfg)
	require.ErrorContains(t, err, "invalid Lambda owner origin")
}
