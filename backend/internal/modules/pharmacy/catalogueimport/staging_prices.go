package catalogueimport

import (
	"strconv"
	"strings"
)

// The catalogue MRP and batch purchase-cost owners bound minor units to this value.
const maxStagedPriceMinor int64 = 1_000_000_000_000

var stagedPriceFields = [...]string{"purchase_price_minor", "mrp_minor", "selling_price_minor"}

func stagedPriceConcern(cell Cell, present bool) string {
	if !present {
		return "missing_minor_units"
	}
	if cell.Kind != "text" && cell.Kind != "number" {
		return "price_cell_type_requires_review"
	}
	value := strings.TrimSpace(cell.Text)
	if value == "" {
		return "missing_minor_units"
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return "invalid_minor_units"
		}
	}
	minor, err := strconv.ParseInt(value, 10, 64)
	if err != nil || minor > maxStagedPriceMinor {
		return "invalid_minor_units"
	}
	return ""
}
