package catalogueimport

import (
	"strings"

	"github.com/tesserix/helivanta/pkg/gtin"
)

func stagedGTINConcern(cell Cell) string {
	if cell.Kind == "" && cell.Text == "" {
		return ""
	}
	if cell.Kind != "text" && cell.Kind != "number" {
		return "gtin_cell_type_requires_review"
	}
	value := strings.TrimSpace(cell.Text)
	if value == "" {
		return ""
	}
	if _, valid := gtin.Normalize(value); !valid {
		return "invalid_gtin"
	}
	return ""
}
