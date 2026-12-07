package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/globalapi"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func exerciseNativeAssignmentBrowser(t *testing.T, owner *gin.Engine, db *tenantdb.DB, hospital, staff uuid.UUID, subject, name, email string) {
	t.Helper()
	appURL := os.Getenv("HELIVANTA_OPERATING_BROWSER_URL")
	if appURL == "" {
		return
	}
	contextPath := "/v1/workforce/workspace-context"
	unregistered := testutil.Do(owner, http.MethodGet, contextPath, "admin", "")
	require.Equal(t, http.StatusServiceUnavailable, unregistered.Code, unregistered.Body.String())
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "synthetic-registration-fixture"), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,'system:serviceaccount:onboarding:onboarding-api','workspace_initialized','workforce_workspace_onboarding',?)`, testutil.TenantA, hospital).Error
	}))
	for _, actor := range []string{"admin", "owner2"} {
		registered := testutil.Do(owner, http.MethodGet, contextPath, actor, "")
		require.Equal(t, http.StatusOK, registered.Code, registered.Body.String())
		require.Equal(t, "no-store", registered.Header().Get("Cache-Control"))
		require.JSONEq(t, `{"tenant_id":"`+testutil.TenantA+`","subject":"user-`+actor+`","kind":"hospital"}`, registered.Body.String())
	}
	testutil.MountBrowserReleaseCapabilities(t, owner, testutil.StaticVerifier{"admin": testutil.TenantA, "owner2": testutil.TenantA, "auditor": testutil.TenantA})
	backend := httptest.NewServer(owner)
	defer backend.Close()
	gateway, err := globalapi.New(globalapi.Config{Development: true, Timeout: 5 * time.Second, Upstreams: map[string]string{"platform": backend.URL, "workforce": backend.URL}})
	require.NoError(t, err)
	server := httptest.NewServer(gateway)
	defer server.Close()
	material, err := json.Marshal(map[string]any{"app_url": appURL, "gateway_url": server.URL, "tenant_id": testutil.TenantA, "hospital": hospital, "staff": staff, "subject": subject, "name": name, "email": email})
	require.NoError(t, err)
	root, err := filepath.Abs("../../..")
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "node", filepath.Join(root, "scripts/verify-native-assignment-owner.mjs"))
	command.Dir = root
	command.Stdin = bytes.NewReader(material)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "native hospital assignment browser acceptance: %s", output)
	t.Log(string(output))
}
