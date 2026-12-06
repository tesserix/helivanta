package pharmacy

import (
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/stockproduct"
)

func catalogueTemplateSourceItem(line CatalogueTemplateLineInput, raw json.RawMessage, outlet uuid.UUID) (CatalogueTemplateLineSnapshot, error) {
	item := CatalogueTemplateLineSnapshot{Requirement: line}
	if !validCatalogueTemplateLineInputVariant(line) {
		return item, errCatalogueTemplateUnavailable
	}
	var composition []string
	switch line.Kind {
	case "product":
		var source catalogueProduct
		if err := json.Unmarshal(raw, &source); err != nil {
			return item, errCatalogueTemplateUnavailable
		}
		if line.ProductID == nil || line.ProductVersion == nil || source.ID != *line.ProductID || source.OutletID != outlet || source.Version != *line.ProductVersion || source.UnitOfIssue != line.UnitOfIssue || len(source.Ingredients) < 1 || len(source.Ingredients) > 20 {
			return item, errCatalogueTemplateUnavailable
		}
		item.Label, item.LocalCode, item.DoseForm, item.Route = source.BrandName, &source.SKU, source.DosageForm, source.Route
		for _, ingredient := range source.Ingredients {
			if strings.TrimSpace(ingredient.Name) == "" || strings.TrimSpace(ingredient.Strength) == "" || strings.TrimSpace(ingredient.Unit) == "" {
				return item, errCatalogueTemplateUnavailable
			}
			composition = append(composition, strings.Join([]string{ingredient.Name, ingredient.Strength, ingredient.Unit}, " "))
		}
	case "generic":
		var source stockproduct.CatalogueFormulation
		if err := json.Unmarshal(raw, &source); err != nil {
			return item, errCatalogueTemplateUnavailable
		}
		if line.FormulationID == nil || line.FormulationVersionID == nil || source.FormulationID != *line.FormulationID || source.VersionID != *line.FormulationVersionID || len(source.Ingredients) < 1 || len(source.Ingredients) > 20 {
			return item, errCatalogueTemplateUnavailable
		}
		item.Label, item.DoseForm, item.Route = source.Label, source.DoseForm, source.Route
		for _, ingredient := range source.Ingredients {
			if strings.TrimSpace(ingredient.InnName) == "" || strings.TrimSpace(ingredient.StrengthValue) == "" || strings.TrimSpace(ingredient.StrengthUnit) == "" {
				return item, errCatalogueTemplateUnavailable
			}
			if (ingredient.PerValue == nil) != (ingredient.PerUnit == nil) {
				return item, errCatalogueTemplateUnavailable
			}
			text := strings.Join([]string{ingredient.InnName, ingredient.StrengthValue, ingredient.StrengthUnit}, " ")
			if ingredient.PerValue != nil {
				if strings.TrimSpace(*ingredient.PerValue) == "" || strings.TrimSpace(*ingredient.PerUnit) == "" {
					return item, errCatalogueTemplateUnavailable
				}
				text += " per " + *ingredient.PerValue + " " + *ingredient.PerUnit
			}
			composition = append(composition, text)
		}
	default:
		return item, errCatalogueTemplateUnavailable
	}
	item.Composition = strings.Join(composition, "; ")
	if err := binding.Validator.ValidateStruct(&item); err != nil {
		return item, errCatalogueTemplateUnavailable
	}
	return item, nil
}

func (h *catalogueHandlers) getCatalogueTemplateSnapshot(c *gin.Context) {
	p, outlet, ok := catalogueTemplateScope(c)
	if !ok {
		return
	}
	id, command, ok := catalogueTemplateIDs(c)
	if !ok {
		return
	}
	result := CatalogueTemplateSnapshot{RevisionID: command, TemplateID: id, OutletID: outlet}
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var row catalogueTemplateRecord
		if err := tx.Select("id,template_id,snapshot,sources").Where("tenant_id=? AND outlet_id=? AND template_id=? AND id=?", p.TenantID, outlet, id, command).Take(&row).Error; err != nil {
			return err
		}
		var receipt CatalogueTemplateRevision
		var sources []json.RawMessage
		if err := json.Unmarshal(row.Snapshot, &receipt); err != nil {
			return errCatalogueTemplateUnavailable
		}
		if err := json.Unmarshal(row.Sources, &sources); err != nil {
			return errCatalogueTemplateUnavailable
		}
		if receipt.ID != command || receipt.TemplateID != id || receipt.OutletID != outlet || len(receipt.Lines) < 1 || len(sources) != len(receipt.Lines) {
			return errCatalogueTemplateUnavailable
		}
		result.Items = make([]CatalogueTemplateLineSnapshot, len(sources))
		for i, source := range sources {
			item, err := catalogueTemplateSourceItem(receipt.Lines[i], source, outlet)
			if err != nil {
				return err
			}
			result.Items[i] = item
		}
		return binding.Validator.ValidateStruct(&result)
	})
	if err != nil {
		catalogueTemplateError(c, err)
		return
	}
	respond.OK(c, result)
}
