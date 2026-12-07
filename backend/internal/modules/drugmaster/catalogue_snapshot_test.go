package drugmaster_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // own source owner under test
	"github.com/tesserix/helivanta/pkg/stockproduct"
)

func catalogueSnapshot(t *testing.T, s stack) stockproduct.CatalogueSnapshotSource {
	t.Helper()
	source, ok := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSnapshotSource)
	require.True(t, ok, "All-row validation needs one bounded, retained publication/effective-date snapshot")
	return source
}

func TestOutletCatalogueSnapshotRetainsOneIndiaDayAndEveryOrderedQuery(t *testing.T) {
	s := newStack(t)
	s.publish(t, amoxicillin("snapshot-first", "2020-01-01", "H", "active"))
	source := catalogueSnapshot(t, s)
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		pool, err := tx.DB()
		if err != nil {
			return err
		}
		pool.SetMaxOpenConns(1)
		pool.SetMaxIdleConns(1)
		return nil
	}))
	queries := []stockproduct.CatalogueSearch{{Q: "8901234567890"}, {Q: "not a published medicine"}, {Q: "Testmox"}}
	var retained stockproduct.CatalogueSnapshot
	called := false
	require.NoError(t, source.WithCatalogueSnapshot(t.Context(), queries, func(frame context.Context, stamp stockproduct.CatalogueSnapshot, results []stockproduct.CatalogueSearchResult) error {
		called = true
		retained = stamp
		require.EqualValues(t, 1, stamp.PublishedReleases)
		require.Positive(t, stamp.LastSequence)
		loc, err := time.LoadLocation("Asia/Kolkata")
		require.NoError(t, err)
		require.Equal(t, time.Now().In(loc).Format(time.DateOnly), stamp.EffectiveDate)
		require.Regexp(t, `^[a-f0-9]{64}$`, stamp.Sha256)
		require.Len(t, results, 3)
		require.Equal(t, "gtin", results[0].Matching)
		require.Len(t, results[0].Data, 1)
		require.Empty(t, results[1].Data)
		require.Len(t, results[2].Data, 1)
		require.Equal(t, results[0].Data[0], results[2].Data[0])
		return source.WithCatalogueProducts(frame, []uuid.UUID{results[0].Data[0].VersionID}, func(_ context.Context, rows []stockproduct.CatalogueProduct) error {
			require.Equal(t, results[0].Data, rows)
			return nil
		})
	}))
	require.True(t, called)
	require.Equal(t, "8901234567890", queries[0].Q)
	require.NoError(t, source.WithCatalogueSnapshot(t.Context(), nil, func(_ context.Context, stamp stockproduct.CatalogueSnapshot, results []stockproduct.CatalogueSearchResult) error {
		require.Equal(t, retained, stamp)
		require.Empty(t, results)
		return nil
	}))
	sentinel := errors.New("TEST consumer command failed")
	require.ErrorIs(t, source.WithCatalogueSnapshot(t.Context(), nil, func(context.Context, stockproduct.CatalogueSnapshot, []stockproduct.CatalogueSearchResult) error {
		return sentinel
	}), sentinel)
}

func TestOutletCatalogueSnapshotRefusesUnavailableAndInvalidSourceWithoutCallback(t *testing.T) {
	s := newStack(t)
	source := catalogueSnapshot(t, s)
	consumer := func(context.Context, stockproduct.CatalogueSnapshot, []stockproduct.CatalogueSearchResult) error {
		t.Error("Unavailable or invalid source reached consumer")
		return nil
	}
	require.ErrorIs(t, source.WithCatalogueSnapshot(t.Context(), nil, consumer), stockproduct.ErrUnavailable)
	require.ErrorIs(t, source.WithCatalogueSnapshot(t.Context(), nil, nil), stockproduct.ErrUnavailable)
	for _, queries := range [][]stockproduct.CatalogueSearch{{{Q: "a"}}, make([]stockproduct.CatalogueSearch, 101)} {
		require.ErrorIs(t, source.WithCatalogueSnapshot(t.Context(), queries, consumer), stockproduct.ErrInvalidSearch)
	}
	nilSource, ok := drugmaster.New().StockProducts(nil).(stockproduct.CatalogueSnapshotSource)
	require.True(t, ok)
	require.ErrorIs(t, nilSource.WithCatalogueSnapshot(t.Context(), []stockproduct.CatalogueSearch{{Q: "a"}}, consumer), stockproduct.ErrInvalidSearch)
	require.ErrorIs(t, nilSource.WithCatalogueSnapshot(t.Context(), nil, consumer), stockproduct.ErrUnavailable)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, source.WithCatalogueSnapshot(ctx, nil, consumer), stockproduct.ErrUnavailable)
}

func TestOutletCatalogueSnapshotBlocksPublicationAndDetectsNewRelease(t *testing.T) {
	s := newStack(t)
	s.publish(t, amoxicillin("snapshot-held", "2020-01-01", "H", "active"))
	source := catalogueSnapshot(t, s)
	loc, err := time.LoadLocation("Asia/Kolkata")
	require.NoError(t, err)
	file := raw(t, amoxicillin("snapshot-next", time.Now().In(loc).Format(time.DateOnly), "H", "active"))
	id, err := drugmaster.Stage(t.Context(), s.stager, file, "TEST source author")
	require.NoError(t, err)
	done := make(chan error, 1)
	var before stockproduct.CatalogueSnapshot
	require.NoError(t, source.WithCatalogueSnapshot(t.Context(), []stockproduct.CatalogueSearch{{Q: "Testmox"}}, func(_ context.Context, stamp stockproduct.CatalogueSnapshot, results []stockproduct.CatalogueSearchResult) error {
		before = stamp
		require.Equal(t, "snapshot-held", results[0].Data[0].SourceVersion)
		go func() {
			done <- drugmaster.Decide(t.Context(), s.approver, id, file, "TEST independent reviewer", true, "TEST snapshot publication boundary")
		}()
		require.Eventually(t, func() bool {
			var waiting int64
			err := s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
				return tx.Raw("SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND objid=476001 AND NOT granted").Scan(&waiting).Error
			})
			require.NoError(t, err)
			return waiting > 0
		}, 3*time.Second, 10*time.Millisecond, "Observe the actual publisher waiting on the retained source lock")
		select {
		case err := <-done:
			t.Fatalf("Publication escaped the source hold: %v", err)
		default:
		}
		return nil
	}))
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Publication did not resume after the callback")
	}
	require.NoError(t, source.WithCatalogueSnapshot(t.Context(), []stockproduct.CatalogueSearch{{Q: "Testmox"}}, func(_ context.Context, stamp stockproduct.CatalogueSnapshot, results []stockproduct.CatalogueSearchResult) error {
		require.EqualValues(t, 2, stamp.PublishedReleases)
		require.Greater(t, stamp.LastSequence, before.LastSequence)
		require.NotEqual(t, before.Sha256, stamp.Sha256)
		require.Equal(t, "snapshot-next", results[0].Data[0].SourceVersion)
		require.False(t, strings.Contains(stamp.Sha256, "snapshot"))
		return nil
	}))
}
