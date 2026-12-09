package iam

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"

	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

//go:embed database_authorization_schema.sql
var databaseAuthorizationSchema string

// DatabaseAuthorizationMigration is an independently approved AWS policy migration, outside the frozen business baseline.
func DatabaseAuthorizationMigration() tenantdb.Migration {
	return tenantdb.Migration{ID: "0001_iam_database_authorization", SQL: databaseAuthorizationSchema}
}

// DatabaseAuthorizationSchemaSHA256 binds the operator approval to the exact policy source.
func DatabaseAuthorizationSchemaSHA256() string {
	sum := sha256.Sum256([]byte(databaseAuthorizationSchema))
	return hex.EncodeToString(sum[:])
}

// NewDatabaseAuthorization derives route permissions from current IAM memberships and compiled role grants.
// Operating/resource authority retains its separate current-state checks.
func NewDatabaseAuthorization(db *tenantdb.DB, registry *platform.Registry) (*CurrentAuthorization, error) {
	a, err := newCurrentAuthorization(db, registry)
	if err != nil {
		return nil, err
	}
	a.database = true
	return a, nil
}

func (a *CurrentAuthorization) roleCandidates(ctx context.Context, subject string) ([]authz.RoleBinding, error) {
	if !a.database {
		return a.graph.ListRoleCandidates(ctx, subject)
	}
	if !proposalSubject(subject) {
		return nil, errors.New("IAM role discovery subject invalid")
	}
	const bound = 100
	var tenants []string
	err := a.db.WithSystem(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.iam_discovery_subject',?,true)`, subject).Error; err != nil {
			return err
		}
		return tx.Table("iam_members").Distinct("tenant_id").Where("subject=?", subject).
			Order("tenant_id").Limit(bound+1).Pluck("tenant_id", &tenants).Error
	})
	if err != nil || len(tenants) > bound {
		return nil, errors.New("IAM role discovery unavailable")
	}
	candidates := make([]authz.RoleBinding, 0, len(tenants))
	for _, tenant := range tenants {
		candidates = append(candidates, authz.RoleBinding{TenantID: tenant})
	}
	return candidates, nil
}
