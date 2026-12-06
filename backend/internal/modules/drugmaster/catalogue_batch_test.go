package drugmaster_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		pool, err := tx.DB()
		if err == nil {
			pool.SetMaxOpenConns(1)
			pool.SetMaxIdleConns(1)
		}
		return err
	}))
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
			require.Equal(t, int64(10), row.PackSize)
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
	require.Equal(t, before, ids, "resolving a batch must not reorder the caller's intent")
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
