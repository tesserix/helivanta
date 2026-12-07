package pharmacy

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport" //nolint:depguard // own bounded source staging
	"github.com/tesserix/helivanta/pkg/gtin"
	"github.com/tesserix/helivanta/pkg/stockproduct"
)

const catalogueIdentityVersion = "catalogue-identity-v3"

var catalogueStrengthNumber = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,6})?$`)
var cataloguePackNumber = regexp.MustCompile(`^[0-9]{1,7}$`)

type catalogueValidationWork struct {
	row      CatalogueValidationRowResult
	fields   map[string]CatalogueImportMappedCell
	query    *stockproduct.CatalogueSearch
	proposal *CatalogueImportSelection
}

func validationConcern(row *CatalogueValidationRowResult, field, code string) {
	for _, old := range row.Concerns {
		if old.Field == field && old.Code == code {
			return
		}
	}
	row.Concerns = append(row.Concerns, CatalogueImportRowConcern{Field: field, Code: code})
}

func prepareValidationWork(raw CatalogueImportPreviewRow, hash, uploadHash string, bindings []CatalogueImportColumnBinding) (catalogueValidationWork, error) {
	w := catalogueValidationWork{row: CatalogueValidationRowResult{RowID: raw.ID, SourceRow: raw.SourceRow, RowSha256: hash, Status: "review_required", MatchMethod: "none", LookupStatus: "not_attempted", Concerns: append([]CatalogueImportRowConcern{}, raw.Concerns...), SourceIssues: append([]CatalogueImportSourceIssue{}, raw.SourceIssues...), CandidateVersionIDs: []uuid.UUID{}}, fields: make(map[string]CatalogueImportMappedCell, len(raw.Fields))}
	for _, cell := range raw.Fields {
		w.fields[cell.Field] = cell
	}
	source := catalogueimport.Source{SHA256: uploadHash, Headers: make([]string, 0, len(bindings))}
	mapped := make([]catalogueimport.ColumnBinding, 0, len(bindings))
	cells := make([]catalogueimport.Cell, 0, len(bindings))
	for _, binding := range bindings {
		cell := w.fields[binding.Field]
		source.Headers = append(source.Headers, binding.Field)
		mapped = append(mapped, catalogueimport.ColumnBinding{Header: binding.Field, Field: binding.Field})
		cells = append(cells, catalogueimport.Cell{Kind: cell.Kind, Text: cell.Text})
	}
	source.Rows = []catalogueimport.Row{{SourceRow: raw.SourceRow, Cells: cells}}
	staged, err := catalogueimport.StageSource(source, mapped)
	if err != nil {
		return w, err
	}
	if len(staged.Rows) != 1 {
		w.row.Status = "invalid"
		validationConcern(&w.row, "", "missing_identity")
		return w, nil
	}
	for _, concern := range staged.Rows[0].Concerns {
		validationConcern(&w.row, concern.Field, concern.Code)
	}
	if len(w.row.Concerns) > 0 || len(w.row.SourceIssues) > 0 {
		w.row.Status = "invalid"
		return w, nil
	}
	if cell := w.fields["item_class"]; strings.TrimSpace(cell.Text) != "" && !strings.EqualFold(strings.TrimSpace(cell.Text), "medicine") {
		validationConcern(&w.row, "item_class", "item_class_requires_owner_review")
		return w, nil
	}
	for _, name := range []string{"brand_name", "manufacturer", "generic_name", "dosage_form", "strength", "pack_size", "unit_of_issue", "declared_schedule"} {
		cell, ok := w.fields[name]
		if ok && cell.Kind != "text" && cell.Kind != "number" {
			validationConcern(&w.row, name, "identity_cell_type_requires_review")
		}
	}
	if len(w.row.Concerns) > 0 {
		return w, nil
	}
	if barcode := strings.TrimSpace(w.fields["gtin"].Text); barcode != "" {
		w.query = &stockproduct.CatalogueSearch{Q: barcode}
		w.row.MatchMethod = "gtin"
		return w, nil
	}
	name := strings.TrimSpace(w.fields["brand_name"].Text)
	if len(name) < 2 || len(name) > 200 {
		validationConcern(&w.row, "brand_name", "identity_query_requires_review")
		return w, nil
	}
	letters := 0
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' {
			letters++
		}
	}
	mode := "prefix"
	if letters >= 3 {
		mode = "similar"
	}
	w.query = &stockproduct.CatalogueSearch{Q: name, Matching: &mode}
	w.row.MatchMethod = "structured"
	return w, nil
}

func validationSameStrength(raw string, source stockproduct.CatalogueProduct) bool {
	if len(source.Ingredients) != 1 {
		return false
	}
	ingredient := source.Ingredients[0]
	if ingredient.PerValue == nil && ingredient.PerUnit == nil {
		return validationSameQuantity(raw, ingredient.StrengthValue, ingredient.StrengthUnit)
	}
	if ingredient.PerValue == nil || ingredient.PerUnit == nil {
		return false
	}
	parts := strings.Split(raw, "/")
	return len(parts) == 2 &&
		validationSameQuantity(parts[0], ingredient.StrengthValue, ingredient.StrengthUnit) &&
		validationSameQuantity(parts[1], *ingredient.PerValue, *ingredient.PerUnit)
}

func validationSameQuantity(raw, value, unit string) bool {
	parts := strings.Fields(raw)
	if len(parts) != 2 || parts[1] != unit || !catalogueStrengthNumber.MatchString(parts[0]) || !catalogueStrengthNumber.MatchString(value) {
		return false
	}
	left, lok := new(big.Rat).SetString(parts[0])
	right, rok := new(big.Rat).SetString(value)
	return lok && rok && left.Sign() > 0 && right.Sign() > 0 && left.Cmp(right) == 0
}

func validationIdentityConflicts(w catalogueValidationWork, source stockproduct.CatalogueProduct, complete bool) []CatalogueImportRowConcern {
	conflicts := []CatalogueImportRowConcern{}
	add := func(field string) {
		conflicts = append(conflicts, CatalogueImportRowConcern{Field: field, Code: "identity_requires_review"})
	}
	for _, pair := range [][2]string{{"brand_name", source.BrandName}, {"manufacturer", source.Manufacturer}, {"dosage_form", source.DoseForm}} {
		field, want := pair[0], pair[1]
		value := strings.TrimSpace(w.fields[field].Text)
		if (complete && value == "") || (value != "" && !strings.EqualFold(value, want)) {
			add(field)
		}
	}
	pack := strings.TrimSpace(w.fields["pack_size"].Text)
	if complete && pack == "" {
		add("pack_size")
	} else if pack != "" {
		number, err := strconv.ParseInt(pack, 10, 64)
		if !cataloguePackNumber.MatchString(pack) || err != nil || number != int64(source.PackSize) {
			add("pack_size")
		}
	}
	unit := strings.TrimSpace(w.fields["unit_of_issue"].Text)
	if (complete && unit == "") || (unit != "" && unit != source.UnitOfIssue) {
		add("unit_of_issue")
	}
	strength := strings.TrimSpace(w.fields["strength"].Text)
	if (complete && strength == "") || (strength != "" && !validationSameStrength(strength, source)) {
		add("strength")
	}
	generic := strings.TrimSpace(w.fields["generic_name"].Text)
	if (complete && generic == "") || (generic != "" && (len(source.Ingredients) != 1 || !strings.EqualFold(generic, source.Ingredients[0].InnName))) {
		add("generic_name")
	}
	schedule := strings.TrimSpace(w.fields["declared_schedule"].Text)
	if schedule != "" && schedule != source.RegulatoryClass {
		add("declared_schedule")
	}
	barcode := strings.TrimSpace(w.fields["gtin"].Text)
	if barcode != "" {
		expected, ok := gtin.Normalize(barcode)
		actual := ""
		if source.Gtin != nil {
			actual, _ = gtin.Normalize(*source.Gtin)
		}
		if !ok || expected != actual {
			add("gtin")
		}
	}
	return conflicts
}

func resolveValidationWork(w catalogueValidationWork, result *stockproduct.CatalogueSearchResult, proposal *stockproduct.CatalogueProduct) CatalogueValidationRowResult {
	if w.row.Status == "invalid" {
		return w.row
	}
	if result != nil {
		w.row.LookupStatus = "queried"
		w.row.Truncated = result.Truncated
		for _, candidate := range result.Data {
			w.row.CandidateVersionIDs = append(w.row.CandidateVersionIDs, candidate.VersionID)
		}
	}
	if w.proposal != nil {
		w.row.ProposalVersion = w.proposal.Version
		if proposal == nil {
			validationConcern(&w.row, "", "proposal_source_requires_review")
			return w.row
		}
		conflicts := validationIdentityConflicts(w, *proposal, false)
		if len(conflicts) > 0 {
			for _, c := range conflicts {
				validationConcern(&w.row, c.Field, c.Code)
			}
			return w.row
		}
		if len(w.row.Concerns) > 0 {
			return w.row
		}
		w.row.Status = "matched"
		w.row.MatchMethod = "proposal"
		w.row.Source = proposal
		return w.row
	}
	if result == nil {
		return w.row
	}
	if result.Truncated {
		validationConcern(&w.row, "", "candidate_limit_requires_review")
		return w.row
	}
	exact := []stockproduct.CatalogueProduct{}
	for _, candidate := range result.Data {
		if len(validationIdentityConflicts(w, candidate, w.row.MatchMethod != "gtin")) == 0 {
			exact = append(exact, candidate)
		}
	}
	if len(exact) != 1 {
		code := "identity_requires_review"
		if len(exact) > 1 {
			code = "ambiguous_identity"
		}
		validationConcern(&w.row, "", code)
		return w.row
	}
	w.row.Status = "matched"
	w.row.Source = &exact[0]
	return w.row
}
