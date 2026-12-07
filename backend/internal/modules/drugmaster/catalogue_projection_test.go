package drugmaster_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // own module under test
	"gorm.io/gorm"
)

func TestPublishedCatalogueSearchKeysFollowAtomicPublication(t *testing.T) {
	s := newStack(t)
	f := amoxicillin("published-search-keys", "2020-01-01", "H", "active")
	file := raw(t, f)
	release, err := drugmaster.Stage(t.Context(), s.stager, file, "Asha Stager")
	require.NoError(t, err)
	counts := func(tx *gorm.DB, products, molecules int) {
		t.Helper()
		var gotProducts, gotMolecules int
		require.NoError(t, tx.Raw(`SELECT count(*) FROM drugmaster_published_product_search`).Scan(&gotProducts).Error)
		require.NoError(t, tx.Raw(`SELECT count(*) FROM drugmaster_published_molecule_search`).Scan(&gotMolecules).Error)
		require.Equal(t, products, gotProducts)
		require.Equal(t, molecules, gotMolecules)
	}
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		counts(tx, 0, 0)
		return nil
	}))
	rollback := errors.New("synthetic publication transaction failed after update")
	err = s.approver.WithSystem(t.Context(), func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE drugmaster_releases SET status='published',decided_by='TEST approver',decision_reason='TEST rollback' WHERE id=?`, release).Error; err != nil {
			return err
		}
		counts(tx, 1, 1)
		return rollback
	})
	require.ErrorIs(t, err, rollback)
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		counts(tx, 0, 0)
		return nil
	}))
	require.NoError(t, drugmaster.Decide(t.Context(), s.approver, release, file, "Ravi Approver", true, "TEST reviewed source"))
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		counts(tx, 1, 1)
		var productKey, moleculeKey string
		if err := tx.Raw(`SELECT search_key FROM drugmaster_published_product_search`).Scan(&productKey).Error; err != nil {
			return err
		}
		if err := tx.Raw(`SELECT search_key FROM drugmaster_published_molecule_search`).Scan(&moleculeKey).Error; err != nil {
			return err
		}
		require.Equal(t, "testmox", productKey)
		require.Equal(t, "amoxicillin", moleculeKey)
		return nil
	}))

	rejected := amoxicillin("rejected-search-keys", "2020-01-01", "H", "active")
	rejected.Molecules[0].INNName = "TEST Rejected Molecule"
	for i := range rejected.Formulations {
		rejected.Formulations[i].Code = "REJECT-" + rejected.Formulations[i].Code
		rejected.Formulations[i].Ingredients[0].Molecule = rejected.Molecules[0].INNName
	}
	rejected.Products[0].Code = "REJECT-PACK"
	rejected.Products[0].Formulation = rejected.Formulations[0].Code
	rejected.Products[0].BrandName = "TEST Rejected Brand"
	rejected.Products[0].GTIN = nil
	rejectedFile := raw(t, rejected)
	rejectedID, err := drugmaster.Stage(t.Context(), s.stager, rejectedFile, "Asha Stager")
	require.NoError(t, err)
	require.NoError(t, drugmaster.Decide(t.Context(), s.approver, rejectedID, nil, "Ravi Approver", false, "TEST rejected source"))
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		counts(tx, 1, 1)
		return nil
	}))

	var stagedVersion, stagedProduct uuid.UUID
	require.NoError(t, s.approver.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id,product_id FROM drugmaster_product_versions WHERE release_id=?`, rejectedID).Row().Scan(&stagedVersion, &stagedProduct)
	}))
	err = s.approver.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO drugmaster_published_product_search(version_id,product_id,search_key) VALUES (?,?,?)`, stagedVersion, stagedProduct, "privatekey").Error
	})
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "23514", pgErr.Code, "even the source approver cannot insert an unpublished or fabricated key")
}

func TestPublishedCatalogueSearchKeysAreReadOnlyToApplication(t *testing.T) {
	s := newStack(t)
	s.publish(t, amoxicillin("search-key-grants", "2020-01-01", "H", "active"))
	for _, table := range []string{"drugmaster_published_product_search", "drugmaster_published_molecule_search"} {
		bad, err := s.db.LintDirectedProvenance(t.Context(), []string{table})
		require.NoError(t, err)
		require.Len(t, bad, 1)
		require.Contains(t, bad[0], "allowlist", "global search keys cannot be declared as a tenant-directed write destination")
		require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
			var readable, writable bool
			if err := tx.Raw(`SELECT has_table_privilege(current_user,?,'SELECT'),has_table_privilege(current_user,?,'INSERT,UPDATE,DELETE,TRUNCATE')`, table, table).Row().Scan(&readable, &writable); err != nil {
				return err
			}
			require.True(t, readable)
			require.False(t, writable)
			return nil
		}))
		require.NoError(t, s.stager.WithSystem(t.Context(), func(tx *gorm.DB) error {
			var writable bool
			if err := tx.Raw(`SELECT has_table_privilege(current_user,?,'INSERT,UPDATE,DELETE,TRUNCATE')`, table).Scan(&writable).Error; err != nil {
				return err
			}
			require.False(t, writable)
			return nil
		}))
	}
}
