package pharmacy

import (
	"strings"
	"unicode"
)

func trimCatalogueText(value string) string {
	// Match the generated JavaScript trim contract: BOM is whitespace, NEL is not.
	return strings.TrimFunc(value, func(r rune) bool {
		return r == '\ufeff' || (r != '\u0085' && unicode.IsSpace(r))
	})
}
