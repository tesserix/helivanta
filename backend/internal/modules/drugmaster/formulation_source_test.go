package drugmaster_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // source owner under test
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func formulationSource(t *testing.T, s stack) stockproduct.FormulationSource {
	t.Helper()
	source, ok := drugmaster.New().StockProducts(s.db).(stockproduct.FormulationSource)
	require.True(t, ok, "generic intent needs a command-bound canonical formulation source, not a branded SKU")
	return source
}

func genericOnlyFixture(t *testing.T, s stack, version string) (drugmaster.ReleaseFile, []uuid.UUID) {
	t.Helper()
	file := amoxicillin(version, "2020-01-01", "H", "active")
	file.Products = nil
	release := s.publish(t, file)
	var versions []struct{ ID uuid.UUID }
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id FROM drugmaster_formulation_versions WHERE release_id=? ORDER BY formulation_id`, release).Scan(&versions).Error
	}))
	ids := make([]uuid.UUID, len(versions))
	for i, version := range versions {
		ids[i] = version.ID
	}
	require.Len(t, ids, 2)
	return file, ids
}

func TestOutletCatalogueFormulationDoesNotRequireABrandedPack(t *testing.T) {
	s := newStack(t)
	source := formulationSource(t, s)
	_, ids := genericOnlyFixture(t, s, "TEST generic identities without packs")
	var products int
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM drugmaster_products`).Scan(&products).Error
	}))
	require.Zero(t, products)
	tenant := uuid.Must(uuid.NewV7()).String()
	called := false
	require.NoError(t, s.db.WithGuardedTenantCommand(tenantdb.WithActor(t.Context(), "TEST configuration owner"), tenant, time.Now().Add(10*time.Second), func(*gorm.DB) error { return nil }, func(ctx context.Context) error {
		return source.WithCurrentFormulationsInCommand(ctx, tenant, ids, func(_ context.Context, rows []stockproduct.CatalogueFormulation) error {
			called = true
			require.Len(t, rows, 2)
			for i, row := range rows {
				require.Equal(t, ids[i], row.VersionID)
				require.NotEqual(t, uuid.Nil, row.FormulationID)
				require.NotEmpty(t, row.Label)
				require.Equal(t, "capsule", row.DoseForm)
				require.Equal(t, "oral", row.Route)
				require.Equal(t, "H", row.RegulatoryClass)
				require.Len(t, row.Ingredients, 1)
				require.Equal(t, "Amoxicillin", row.Ingredients[0].InnName)
			}
			return nil
		})
	}))
	require.True(t, called)
}

func TestOutletCatalogueFormulationAccepts100IndependentGenericVersions(t *testing.T) {
	s := newStack(t)
	source := formulationSource(t, s)
	file := amoxicillin("TEST 100 generic formulations", "2020-01-01", "H", "active")
	base := file.Formulations[0]
	file.Products, file.Formulations = nil, nil
	for i := range 100 {
		item := base
		item.Code = fmt.Sprintf("TEST-GENERIC-%03d", i)
		item.Label = fmt.Sprintf("TEST synthetic formulation %03d", i)
		item.Ingredients = slices.Clone(base.Ingredients)
		item.Ingredients[0].StrengthValue = json.Number(strconv.Itoa(i + 1))
		file.Formulations = append(file.Formulations, item)
	}
	release := s.publish(t, file)
	var versions []struct{ ID uuid.UUID }
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id FROM drugmaster_formulation_versions WHERE release_id=? ORDER BY formulation_id DESC`, release).Scan(&versions).Error
	}))
	require.Len(t, versions, 100)
	ids := make([]uuid.UUID, len(versions))
	for i, version := range versions {
		ids[i] = version.ID
	}
	before := slices.Clone(ids)
	tenant := uuid.Must(uuid.NewV7()).String()
	called := false
	require.NoError(t, s.db.WithGuardedTenantCommand(t.Context(), tenant, time.Now().Add(10*time.Second), func(*gorm.DB) error { return nil }, func(ctx context.Context) error {
		return source.WithCurrentFormulationsInCommand(ctx, tenant, ids, func(_ context.Context, rows []stockproduct.CatalogueFormulation) error {
			called = true
			require.Len(t, rows, 100)
			for i, row := range rows {
				require.Equal(t, ids[i], row.VersionID)
				require.Len(t, row.Ingredients, 1)
			}
			return nil
		})
	}))
	require.True(t, called)
	require.Equal(t, before, ids)
}

func TestOutletCatalogueFormulationRejectsUnframedWrongTenantAndIncompleteSelection(t *testing.T) {
	s := newStack(t)
	source := formulationSource(t, s)
	_, ids := genericOnlyFixture(t, s, "TEST generic command scope")
	tenant := uuid.Must(uuid.NewV7()).String()
	consumer := func(context.Context, []stockproduct.CatalogueFormulation) error {
		t.Fatal("an unverified source selection reached the consumer")
		return nil
	}
	require.ErrorIs(t, source.WithCurrentFormulationsInCommand(t.Context(), tenant, ids, consumer), stockproduct.ErrUnavailable)
	require.NoError(t, s.db.WithGuardedTenantCommand(t.Context(), tenant, time.Now().Add(10*time.Second), func(*gorm.DB) error { return nil }, func(ctx context.Context) error {
		require.Error(t, source.WithCurrentFormulationsInCommand(ctx, uuid.Must(uuid.NewV7()).String(), ids, consumer))
		for _, input := range [][]uuid.UUID{nil, {ids[0], ids[0]}, {ids[0], uuid.Must(uuid.NewV7())}, {uuid.New()}} {
			require.ErrorIs(t, source.WithCurrentFormulationsInCommand(ctx, tenant, input, consumer), stockproduct.ErrIneligible)
		}
		return nil
	}))
}

func TestOutletCatalogueFormulationHoldOutlivesSourceCallbackUntilOwnerCommit(t *testing.T) {
	s := newStack(t)
	source := formulationSource(t, s)
	file, ids := genericOnlyFixture(t, s, "TEST generic hold")
	tenant := uuid.Must(uuid.NewV7()).String()
	canPublish := func() bool {
		var acquired bool
		require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
			return tx.Raw(`SELECT pg_try_advisory_xact_lock(476001)`).Scan(&acquired).Error
		}))
		return acquired
	}
	require.NoError(t, s.db.WithGuardedTenantCommand(t.Context(), tenant, time.Now().Add(10*time.Second), func(*gorm.DB) error { return nil }, func(ctx context.Context) error {
		require.NoError(t, source.WithCurrentFormulationsInCommand(ctx, tenant, ids, func(context.Context, []stockproduct.CatalogueFormulation) error { return nil }))
		require.False(t, canPublish(), "a generic source callback ending must not release publication before the owner commit")
		return nil
	}))
	require.True(t, canPublish())
	file.Source.Version = "TEST superseded generic hold"
	file.Formulations[0].ValidFrom = todayIST(t)
	file.Formulations[0].Label = "TEST revised Amoxicillin 500 mg capsule"
	s.publish(t, file)
	require.NoError(t, s.db.WithGuardedTenantCommand(t.Context(), tenant, time.Now().Add(10*time.Second), func(*gorm.DB) error { return nil }, func(ctx context.Context) error {
		require.ErrorIs(t, source.WithCurrentFormulationsInCommand(ctx, tenant, ids, func(context.Context, []stockproduct.CatalogueFormulation) error {
			t.Fatal("a superseded formulation reached the consumer")
			return nil
		}), stockproduct.ErrIneligible)
		return nil
	}))
}
