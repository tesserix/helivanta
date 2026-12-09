package awsschema

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestManifestIsStableAndWrongApprovalCannotReachSQL(t *testing.T) {
	first, err := Describe()
	require.NoError(t, err)
	second, err := Describe()
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Positive(t, first.Migrations)
	require.Len(t, first.SHA256, 64)
	_, err = ApplyInitial(t.Context(), nil, "incorrect-reviewed-digest")
	require.Error(t, err)
	require.Contains(t, err.Error(), "manifest")
}

func TestRecoveryManifestMatchesRetainedLedgerAndRejectsWrongApprovalBeforeSQL(t *testing.T) {
	checkpoint, err := DescribeRecovery()
	require.NoError(t, err)
	require.Equal(t, 357, checkpoint.AppliedMigrations)
	require.Equal(t, 51, checkpoint.RemainingMigrations)
	require.Equal(t, 519, checkpoint.UserRelations)
	require.Equal(t, "2cedcf740641359d8e4e8aea8a2b9b8b6c52e9587a991b9da48109c6da275354", checkpoint.SHA256)
	manifest, err := Describe()
	require.NoError(t, err)
	_, err = ResumeAfterTimeout(t.Context(), nil, "wrong-manifest", checkpoint.SHA256)
	require.ErrorContains(t, err, "manifest")
	_, err = ResumeAfterTimeout(t.Context(), nil, manifest.SHA256, "wrong-checkpoint")
	require.ErrorContains(t, err, "checkpoint")
}

func TestDatabaseAuthorizationPlanPreservesCompletedSchemaAndRequiresExactApproval(t *testing.T) {
	plan, err := DescribeDatabaseAuthorization()
	require.NoError(t, err)
	require.Equal(t, "0001_iam_database_authorization", plan.MigrationID)
	require.Equal(t, 409, plan.BeforeMigrations)
	require.Equal(t, 410, plan.AfterMigrations)
	require.Equal(t, 543, plan.UserRelations)
	require.Len(t, plan.SchemaSHA256, 64)
	_, err = ApplyDatabaseAuthorization(t.Context(), nil, "wrong-approval")
	require.ErrorContains(t, err, "approval")
	_, err = ApplyDatabaseAuthorization(t.Context(), nil, plan.SchemaSHA256)
	require.ErrorContains(t, err, "connection")
}

func TestOutboxPublicationPlanRequiresExactApproval(t *testing.T) {
	plan, err := DescribeOutboxPublication()
	require.NoError(t, err)
	require.Equal(t, "0001_aws_outbox_publication", plan.MigrationID)
	require.Equal(t, 410, plan.BeforeMigrations)
	require.Equal(t, 411, plan.AfterMigrations)
	require.Equal(t, 543, plan.UserRelations)
	require.Len(t, plan.SchemaSHA256, 64)
	_, err = ApplyOutboxPublication(t.Context(), nil, "wrong-approval")
	require.ErrorContains(t, err, "approval")
	_, err = ApplyOutboxPublication(t.Context(), nil, plan.SchemaSHA256)
	require.ErrorContains(t, err, "connection")
}
