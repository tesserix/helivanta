package drugmaster

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/tesserix/helivanta/pkg/stockproduct"
)

func cloneCatalogueSearch(in stockproduct.CatalogueSearch) stockproduct.CatalogueSearch {
	for _, field := range []**string{&in.Matching, &in.Form, &in.StrengthValue, &in.StrengthUnit, &in.PerValue, &in.PerUnit} {
		if *field != nil {
			value := **field
			*field = &value
		}
	}
	return in
}

func (g stockProductGuard) WithCatalogueSnapshot(ctx context.Context, queries []stockproduct.CatalogueSearch, action func(context.Context, stockproduct.CatalogueSnapshot, []stockproduct.CatalogueSearchResult) error) error {
	if len(queries) > stockproduct.CatalogueBatchLimit {
		return stockproduct.ErrInvalidSearch
	}
	inputs := slices.Clone(queries)
	plans := make([]catalogueSearchPlan, len(inputs))
	for i, input := range inputs {
		inputs[i] = cloneCatalogueSearch(input)
		var err error
		plans[i], err = prepareCatalogueSearch(inputs[i])
		if err != nil {
			return err
		}
	}
	if g.db == nil || action == nil {
		return stockproduct.ErrUnavailable
	}
	var consumerErr error
	err := g.db.WithRetainedSystemFrame(ctx, func(frame context.Context, tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock_shared(?)", publicationLock).Error; err != nil {
			return err
		}
		var stamp stockproduct.CatalogueSnapshot
		if err := tx.Raw(`SELECT count(*) AS published_releases,COALESCE(max(sequence),0) AS last_sequence,` + todayIST + `::text AS effective_date FROM drugmaster_releases WHERE status='published'`).Scan(&stamp).Error; err != nil {
			return err
		}
		if stamp.PublishedReleases < 1 || stamp.PublishedReleases > 9007199254740991 || stamp.LastSequence < 1 || stamp.LastSequence > 9007199254740991 {
			return stockproduct.ErrUnavailable
		}
		sum := sha256.Sum256([]byte(fmt.Sprintf("drugmaster-catalogue-v1|%d|%d|%s", stamp.LastSequence, stamp.PublishedReleases, stamp.EffectiveDate)))
		stamp.Sha256 = hex.EncodeToString(sum[:])
		results := make([]stockproduct.CatalogueSearchResult, len(inputs))
		for i, input := range inputs {
			var err error
			results[i], err = searchCatalogue(tx, input, plans[i])
			if err != nil {
				return err
			}
		}
		consumerErr = action(frame, stamp, results)
		return consumerErr
	})
	if err != nil && consumerErr == nil {
		return errors.Join(stockproduct.ErrUnavailable, err)
	}
	return err
}
