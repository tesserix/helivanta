package iam

import (
	"github.com/gin-gonic/gin"

	"github.com/tesserix/helivanta/pkg/authn"
)

// IssueSessionForTest runs the sign-in decision the OIDC callback runs once
// it has verified Zitadel's id_token, returning the refusal stage, or ""
// when a session was issued.
func (h *LoginHandlers) IssueSessionForTest(c *gin.Context, p authn.Principal, tenant string) string {
	if refusal := h.issueSession(c, p, tenant); refusal != nil {
		return refusal.stage
	}
	return ""
}
