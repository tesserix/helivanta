// Package stockproduct defines the drug master's current stock-reference boundary.
package stockproduct

import (
	"context"
	"errors"
	"github.com/google/uuid"
)

var ErrIneligible = errors.New("stock product version is not current and active")
var ErrUnavailable = errors.New("stock product authority is unavailable")

// Guard admits a local owner operation while the published source remains current.
type Guard interface {
	WithCurrentStockProduct(context.Context, uuid.UUID, func(context.Context, Reference) error) error
}

// CommandGuard holds publication authority on the existing owner command through its commit.
type CommandGuard interface {
	WithCurrentStockProductInCommand(context.Context, string, uuid.UUID, func(context.Context, Reference) error) error
}

// BarcodeLookup returns only the published stock-purpose reference, never clinical catalogue data.
type BarcodeLookup interface {
	LookupStockProduct(context.Context, string) (Reference, error)
}

var ErrInvalidBarcode = errors.New("invalid stock product barcode")

// CatalogueSource supplies governed pack identity to an authorized outlet.
// The source holds its publication boundary until the consumer callback commits.
type CatalogueSource interface {
	SearchCatalogue(context.Context, CatalogueSearch) (CatalogueSearchResult, error)
	WithCatalogueProduct(context.Context, uuid.UUID, func(context.Context, CatalogueProduct) error) error
}

// CatalogueBatchSource resolves 1–100 distinct version IDs under one publication
// boundary. The callback receives every current active pack in input order, or
// is not called. It must commit before returning; nested per-pack holds are not
// a substitute for this bounded source operation.
// Use the callback context for further reference checks and the consuming commit.
type CatalogueBatchSource interface {
	CatalogueSource
	WithCatalogueProducts(context.Context, []uuid.UUID, func(context.Context, []CatalogueProduct) error) error
}

const CatalogueBatchLimit = 100

// FormulationSource verifies canonical generic identities without requiring a
// branded pack. Publication remains held on the active owner command through
// its commit; this port does not establish clinical or outlet authority.
type FormulationSource interface {
	WithCurrentFormulationsInCommand(context.Context, string, []uuid.UUID, func(context.Context, []CatalogueFormulation) error) error
}

var ErrInvalidSearch = errors.New("enter a 2 to 200 character query, supported matching mode and complete filters; similar names require at least three letters")

// CatalogueSnapshotSource resolves up to100 searches against one published source
// and India effective date while holding publication through the consumer callback.
// Empty searches obtain only the source stamp. Zero published releases is unavailable,
// not an empty successful catalogue. Propagate the callback context for nested guards.
// Consumer commits are independent; recover their receipt on an uncertain return.
type CatalogueSnapshotSource interface {
	CatalogueBatchSource
	WithCatalogueSnapshot(context.Context, []CatalogueSearch, func(context.Context, CatalogueSnapshot, []CatalogueSearchResult) error) error
}
