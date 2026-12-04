package bootstrap

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/config"
	"github.com/tesserix/helivanta/pkg/ratelimit"
)

// iam's TestSignInIPRuleAdmitsAShiftChangeFromOneAddress uses these values;
// it cannot import this package, so this test is what keeps them in step.
func TestSignInIPRateLimitRule(t *testing.T) {
	cfg := config.Config{RateLimitSignInIPPerMin: 300, RateLimitLoginPerMin: 20}
	require.Equal(t, ratelimit.Rule{Rate: 300, Burst: 60, Per: time.Minute}, SignInIPRateLimitRule(cfg))
	require.Equal(t, ratelimit.Rule{Rate: 20, Burst: 10, Per: time.Minute}, LoginRateLimitRule(cfg))
}
