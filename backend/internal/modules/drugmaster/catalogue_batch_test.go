package drugmaster_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // own owner contract under test
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"gorm.io/gorm"
)

func catalogueBatchFixture(t *testing.T, s stack, count int, version string) (drugmaster.ReleaseFile, []uuid.UUID) {
	t.Helper()
	file := amoxicillin(version, "2020-01-01", "H", "active")
	file.Formulations[1].Ingredients[0].StrengthValue = "250"
	base := file.Products[0]
	file.Products = nil
	for i := range count {
		item := base
		item.Code, item.GTIN = fmt.Sprintf("TEST-TEMPLATE-%03d", i), nil
		if i%2 == 1 {
			item.Formulation = file.Formulations[1].Code
		}
		file.Products = append(file.Products, item)
	}
	release := s.publish(t, file)
	var versions []struct{ ID uuid.UUID }
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id FROM drugmaster_product_versions WHERE release_id=? ORDER BY product_id`, release).Scan(&versions).Error
	}))
	ids := make([]uuid.UUID, len(versions))
	for i, version := range versions {
		ids[i] = version.ID
	}
	require.Len(t, ids, count)
	return file, ids
}

func catalogueBatch(t *testing.T, s stack) stockproduct.CatalogueBatchSource {
	t.Helper()
	source, ok := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueBatchSource)
	require.True(t, ok, "the owner must provide one bounded publication hold for all template anchors")
	return source
}

func TestOutletCatalogueBatchKeepsAll100AnchorsInOrderOnOneConnection(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	_, ids := catalogueBatchFixture(t, s, 100, "template-batch-100")
	slices.Reverse(ids)
	before := slices.Clone(ids)
	var holds, reads atomic.Int64
	var reader string
	var superuser, bypass bool
	var readerErr error
	var hooks *gorm.DB
	const hook = "test:template-batch-source"
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		hooks = tx
		pool, err := tx.DB()
		if err != nil {
			return err
		}
		pool.SetMaxOpenConns(1)
		pool.SetMaxIdleConns(1)
		if err := tx.Callback().Raw().Before("gorm:raw").Register(hook, func(query *gorm.DB) {
			if !query.DryRun && strings.Contains(query.Statement.SQL.String(), "pg_advisory_xact_lock_shared") {
				holds.Add(1)
			}
		}); err != nil {
			return err
		}
		return tx.Callback().Row().Before("gorm:row").Register(hook, func(query *gorm.DB) {
			if !query.DryRun && strings.HasPrefix(query.Statement.SQL.String(), "SELECT p.product_id,p.version_id,p.formulation_id,") {
				reads.Add(1)
				readerErr = query.Statement.ConnPool.QueryRowContext(query.Statement.Context, `SELECT current_user,rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user`).Scan(&reader, &superuser, &bypass)
			}
		})
	}))
	t.Cleanup(func() {
		require.NoError(t, hooks.Callback().Raw().Remove(hook))
		require.NoError(t, hooks.Callback().Row().Remove(hook))
	})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	called := 0
	err := source.WithCatalogueProducts(ctx, ids, func(_ context.Context, rows []stockproduct.CatalogueProduct) error {
		called++
		require.Len(t, rows, 100, "the search page's 21-row sentinel is not a batch limit")
		strengths := map[string]bool{}
		for i, row := range rows {
			require.Equal(t, ids[i], row.VersionID)
			require.Equal(t, "template-batch-100", row.SourceVersion)
			require.Equal(t, 10, row.PackSize)
			require.Equal(t, "capsule", row.UnitOfIssue)
			require.Len(t, row.Ingredients, 1)
			require.Equal(t, "mg", row.Ingredients[0].StrengthUnit)
			strengths[row.Ingredients[0].StrengthValue] = true
		}
		require.Equal(t, map[string]bool{"500": true, "250": true}, strengths)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, called)
	require.Equal(t, int64(1), holds.Load(), "one hold protects the whole source snapshot")
	require.Equal(t, int64(1), reads.Load(), "resolve the source batch as a set rather than a per-anchor loop")
	require.NoError(t, readerErr)
	require.Equal(t, "hms_app", reader)
	require.False(t, superuser)
	require.False(t, bypass)
	require.Equal(t, before, ids, "resolving a batch must not reorder the caller's intent")
}

func TestOutletCatalogueBatchBoundsDoNotDependOnSourceReadAvailability(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	var database string
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT current_database()`).Scan(&database).Error
	}))
	testinfra.RevokeDrugCatalogueRead(t, database)
	ids := make([]uuid.UUID, 101)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7())
	}
	consumer := func(context.Context, []stockproduct.CatalogueProduct) error {
		t.Fatal("an unavailable source reached the consumer")
		return nil
	}
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), ids, consumer), stockproduct.ErrIneligible)
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), ids[:100], consumer), stockproduct.ErrUnavailable)
}

func TestOutletCatalogueBatchComposesWithReferenceGuardOnOneConnection(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	_, ids := catalogueBatchFixture(t, s, 2, "template-batch-retained-frame")
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		pool, err := tx.DB()
		if err == nil {
			pool.SetMaxOpenConns(1)
			pool.SetMaxIdleConns(1)
		}
		return err
	}))
	type callerKey struct{}
	ctx, cancel := context.WithTimeout(context.WithValue(t.Context(), callerKey{}, "TEST caller context"), 5*time.Second)
	defer cancel()
	checked := false
	require.NoError(t, source.WithCatalogueProducts(ctx, ids, func(frame context.Context, rows []stockproduct.CatalogueProduct) error {
		require.Equal(t, "TEST caller context", frame.Value(callerKey{}))
		return drugmaster.New().StockProducts(s.db).WithCurrentStockProduct(frame, rows[0].VersionID, func(inner context.Context, ref stockproduct.Reference) error {
			checked = true
			require.Equal(t, "TEST caller context", inner.Value(callerKey{}))
			require.Equal(t, rows[0].VersionID, ref.VersionID)
			require.Equal(t, rows[0].FormulationVersionID, ref.FormulationVersionID)
			return nil
		})
	}))
	require.True(t, checked)
}

func TestOutletCatalogueBatchRejectsInvalidBoundsAndAnyMissingAnchor(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	_, ids := catalogueBatchFixture(t, s, 2, "template-batch-invalid")
	for _, input := range [][]uuid.UUID{
		nil, {}, make([]uuid.UUID, 101), {uuid.Nil}, {uuid.New()},
		{ids[0], ids[0]}, {ids[0], uuid.Must(uuid.NewV7())},
	} {
		require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), input, func(context.Context, []stockproduct.CatalogueProduct) error {
			t.Fatal("an invalid or incomplete source batch reached the consumer")
			return nil
		}), stockproduct.ErrIneligible)
	}
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), ids, nil), stockproduct.ErrUnavailable)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.Error(t, source.WithCatalogueProducts(ctx, ids, func(context.Context, []stockproduct.CatalogueProduct) error {
		t.Fatal("a cancelled source read reached the consumer")
		return nil
	}))
}

func TestOutletCatalogueBatchPreservesConsumerFailureAndReleasesItsHold(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	file, ids := catalogueBatchFixture(t, s, 2, "template-batch-rollback")
	consumerFailure := errors.New("synthetic outlet command refused")
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), ids, func(context.Context, []stockproduct.CatalogueProduct) error {
		return consumerFailure
	}), consumerFailure)
	file.Source.Version = "template-batch-after-refusal"
	file.Products[0].ValidFrom = todayIST(t)
	file.Products[0].BrandName = "TEST superseded after consumer refusal"
	s.publish(t, file)
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), ids, func(context.Context, []stockproduct.CatalogueProduct) error {
		t.Fatal("a historical anchor must not be replaced by its current version")
		return nil
	}), stockproduct.ErrIneligible)
}

func TestOutletCatalogueBatchHoldsPublicationUntilTheConsumerReturns(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	file, ids := catalogueBatchFixture(t, s, 2, "template-batch-before-publication")
	file.Source.Version = "template-batch-after-publication"
	file.Products[0].ValidFrom = todayIST(t)
	file.Products[0].BrandName = "TEST changed after batch consumer"
	data := raw(t, file)
	release, err := drugmaster.Stage(t.Context(), s.stager, data, "TEST batch stager")
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	require.NoError(t, source.WithCatalogueProducts(ctx, ids, func(context.Context, []stockproduct.CatalogueProduct) error {
		go func() {
			finished <- drugmaster.Decide(ctx, s.approver, release, data, "TEST batch approver", true, "TEST publication exclusion")
		}()
		require.Eventually(t, func() bool {
			var waiting bool
			err := s.stager.WithSystem(ctx, func(tx *gorm.DB) error {
				return tx.Raw(`SELECT EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND NOT granted AND database=(SELECT oid FROM pg_database WHERE datname=current_database()))`).Scan(&waiting).Error
			})
			return err == nil && waiting
		}, 5*time.Second, 20*time.Millisecond, "the actual publisher must wait for the source boundary")
		select {
		case err := <-finished:
			t.Fatalf("publication finished inside the guarded consumer: %v", err)
		default:
		}
		return nil
	}))
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("publication remained blocked after the batch hold was released")
	}
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), ids, func(context.Context, []stockproduct.CatalogueProduct) error {
		t.Fatal("a replaced pack reached the consumer")
		return nil
	}), stockproduct.ErrIneligible)
}

func TestOutletCatalogueBatchSourceFailureDoesNotProduceAnEmptySuccess(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	_, ids := catalogueBatchFixture(t, s, 2, "template-batch-unavailable")
	var database string
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT current_database()`).Scan(&database).Error
	}))
	testinfra.RevokeDrugCatalogueRead(t, database)
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), ids, func(context.Context, []stockproduct.CatalogueProduct) error {
		t.Fatal("unavailable source data reached the consumer")
		return nil
	}), stockproduct.ErrUnavailable)
}

func TestOutletCatalogueBatchRejectsStagedAndCurrentRecalledVersions(t *testing.T) {
	s := newStack(t)
	source := catalogueBatch(t, s)
	file, _ := catalogueBatchFixture(t, s, 2, "template-batch-active")
	file.Source.Version = "template-batch-staged"
	file.Products[0].ValidFrom = todayIST(t)
	file.Products[0].BrandName = "TEST staged active version"
	data := raw(t, file)
	release, err := drugmaster.Stage(t.Context(), s.stager, data, "TEST batch stager")
	require.NoError(t, err)
	var versions []struct{ ID uuid.UUID }
	require.NoError(t, s.stager.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id FROM drugmaster_product_versions WHERE release_id=?`, release).Scan(&versions).Error
	}))
	require.Len(t, versions, 1)
	input := []uuid.UUID{versions[0].ID}
	consumer := func(context.Context, []stockproduct.CatalogueProduct) error {
		t.Fatal("a staged anchor reached the consumer")
		return nil
	}
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), input, consumer), stockproduct.ErrIneligible)
	require.NoError(t, drugmaster.Decide(t.Context(), s.approver, release, data, "TEST batch approver", true, "TEST active publication"))
	called := false
	require.NoError(t, source.WithCatalogueProducts(t.Context(), input, func(_ context.Context, rows []stockproduct.CatalogueProduct) error {
		called = true
		require.Len(t, rows, 1)
		require.Equal(t, versions[0].ID, rows[0].VersionID)
		return nil
	}))
	require.True(t, called, "the exact active version becomes eligible only after publication")
	file.Source.Version = "template-batch-recalled"
	file.Products[0].Status = "recalled"
	recalled := s.publish(t, file)
	versions = nil
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id FROM drugmaster_product_versions WHERE release_id=?`, recalled).Scan(&versions).Error
	}))
	require.Len(t, versions, 1)
	require.ErrorIs(t, source.WithCatalogueProducts(t.Context(), []uuid.UUID{versions[0].ID}, func(context.Context, []stockproduct.CatalogueProduct) error {
		t.Fatal("a current recalled anchor reached the consumer")
		return nil
	}), stockproduct.ErrIneligible)
}
