// Package drugmaster owns the drug master (#476): one global, versioned
// catalogue of molecules, formulations and products that prescribing,
// dispensing and supply read. See
// docs/superpowers/specs/2026-10-27-drug-master-design.md.
package drugmaster

import (
	_ "embed"

	"github.com/tesserix/helivanta/internal/modules/drugmaster/contract"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// PermCatalogueRead reads published catalogue content. Nothing in the API
// writes it: content arrives only as an approved release (spec D3).
const PermCatalogueRead authz.Permission = "drugmaster.catalogue.read"
const PermStockReferenceRead authz.Permission = "drugmaster.stock_reference.read"

//go:embed drugmaster.sql
var schema string

//go:embed read_policies.sql
var readPolicies string

//go:embed molecule_events.sql
var moleculeEvents string

//go:embed catalogue_trigram.sql
var catalogueTrigram string

//go:embed published_search.sql
var publishedSearch string

type Module struct{}

func New() *Module { return &Module{} }

func (m *Module) Name() string { return "drugmaster" }

func (m *Module) Permissions() []authz.Grant {
	return []authz.Grant{{Permission: PermCatalogueRead, Roles: []authz.Role{authz.RoleDoctor, authz.RoleNurse, authz.RolePharmacist}}, {Permission: PermStockReferenceRead, Roles: []authz.Role{authz.RolePharmacist, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing, authz.RolePharmacyInventory, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyPurchasing, authz.RoleSupplyInventory, authz.RoleSupplyWarehouse, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor, authz.RoleSupplyRegulator}}}
}

func (m *Module) Migrations() []tenantdb.Migration {
	return []tenantdb.Migration{
		{ID: "0001_drugmaster", SQL: schema}, {ID: "0002_drugmaster", SQL: readPolicies}, {ID: "0003_drugmaster", SQL: moleculeEvents},
		{ID: "0004_drugmaster", SQL: catalogueTrigram},
		{ID: "0005_drugmaster", SQL: publishedSearch},
		{ID: "0006_drugmaster", ConcurrentIndexes: []tenantdb.ConcurrentIndex{
			{Name: "drugmaster_published_product_trigram", Table: "drugmaster_published_product_search", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "search_key", OperatorClass: "gin_trgm_ops"}}},
			{Name: "drugmaster_published_molecule_trigram", Table: "drugmaster_published_molecule_search", Method: "gin", Columns: []tenantdb.IndexColumn{{Name: "search_key", OperatorClass: "gin_trgm_ops"}}},
		}},
	}
}

func (m *Module) Routes(r *platform.Router, deps platform.Deps) {
	g := r.Group("/drugmaster")
	h := &readHandlers{db: deps.DB}
	g.GET("/search", PermCatalogueRead, h.search)
	g.GET("/formulations/:id", PermCatalogueRead, h.formulation)
	g.GET("/products/:id", PermCatalogueRead, h.product)
	g.GET("/products/by-gtin/:gtin", PermCatalogueRead, h.productByGTIN)
	g.GET("/products/by-gtin/:gtin/stock-reference", PermStockReferenceRead, h.stockReferenceByGTIN)
}

// Publishes declares the release events. They are written by
// cmd/drugmaster-release as helivanta_drug_approver, not by a request.
func (m *Module) Publishes() []string {
	return []string{contract.SubjectCataloguePublished, contract.SubjectMoleculePublished, contract.SubjectFormulationReclassified, contract.SubjectProductStatusChanged}
}

// DirectedSubjects declares none: the catalogue's events carry no tenant.
func (m *Module) DirectedSubjects() []string { return nil }

// DirectedWriteTables declares none: no tenant data is written.
func (m *Module) DirectedWriteTables() []string { return nil }

// Consumers declares none: the drug master consumes nothing.
func (m *Module) Consumers(platform.Deps) []events.Consumer { return nil }

// Broadcasts declares none: reads go to Postgres, so there is no cache.
func (m *Module) Broadcasts(platform.Deps) []events.Broadcast { return nil }
