// Command global-api-lambda serves the Global API through an IAM-protected streaming Function URL.
package main

import (
	"errors"
	"log/slog"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-lambda-go/lambdaurl"
	"github.com/tesserix/helivanta/internal/globalapi"
	"github.com/tesserix/helivanta/internal/lambdahttp"
	"github.com/tesserix/helivanta/pkg/logging"
)

func main() {
	slog.SetDefault(logging.New("info"))
	handler, err := configuredHandler(os.Getenv)
	if err != nil {
		slog.Error("Global API Lambda configuration unavailable")
		os.Exit(1)
	}
	lambda.StartWithOptions(handler, lambdaurl.WithDetectContentType(true))
}

func configuredHandler(getenv func(string) string) (lambdahttp.Handler, error) {
	if getenv("HELIVANTA_ENV") == "dev" {
		return nil, errors.New("deployed Lambda cannot use local development bypasses")
	}
	cfg, err := globalapi.FromEnv(getenv)
	if err != nil {
		return nil, err
	}
	cfg.MaxBodyBytes = 4 << 20
	app, err := globalapi.New(cfg)
	if err != nil {
		return nil, err
	}
	return lambdahttp.New(app, getenv("HELIVANTA_AWS_ACCOUNT_ID"), getenv("AWS_REGION"), 4<<20)
}
