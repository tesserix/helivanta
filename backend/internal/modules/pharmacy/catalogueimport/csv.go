// Package catalogueimport parses untrusted pharmacy catalogue source files.
package catalogueimport

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFileBytes   = 5 * 1024 * 1024
	maxRows        = 10000
	maxColumns     = 64
	maxHeaderBytes = 256
	maxCellBytes   = 4096
)

// ErrInvalidSource identifies an unreadable or ambiguous catalogue source.
var ErrInvalidSource = errors.New("invalid catalogue import source")

// ErrSourceLimit identifies a source exceeding a supported parser bound.
var ErrSourceLimit = errors.New("catalogue import source exceeds supported limits")

// Cell retains source text without inferring medicine identity or units.
type Cell struct {
	Text string
	Kind string
}

// Issue identifies a source problem without embedding private cell contents.
type Issue struct {
	Code   string
	Column int
}

// Row retains its original source position and validation problems.
type Row struct {
	SourceRow int
	Cells     []Cell
	Issues    []Issue
}

// Source retains the original file digest and bounded tabular extraction.
type Source struct {
	SheetName        string
	SHA256           string
	Headers          []string
	Rows             []Row
	IgnoredBlankRows int
}

// ParseCSV reads source text without interpreting numbers or expressions.
func ParseCSV(input []byte) (Source, error) {
	if len(input) > maxFileBytes {
		return Source{}, ErrSourceLimit
	}
	if len(input) == 0 || !utf8.Valid(input) {
		return Source{}, ErrInvalidSource
	}
	digest := sha256.Sum256(input)
	source := Source{SHA256: hex.EncodeToString(digest[:])}
	data := bytes.TrimPrefix(input, []byte{0xef, 0xbb, 0xbf})
	if err := checkCSVShape(data); err != nil {
		return Source{}, err
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	headers, err := reader.Read()
	if err != nil {
		return Source{}, fmt.Errorf("%w: invalid CSV header", ErrInvalidSource)
	}
	headerRow, _ := reader.FieldPos(0)
	if headerRow != 1 {
		return Source{}, fmt.Errorf("%w: headers must be on the first row", ErrInvalidSource)
	}
	if len(headers) > maxColumns {
		return Source{}, ErrSourceLimit
	}
	source.Headers, err = normalizeHeaders(headers)
	if err != nil {
		return Source{}, err
	}

	for {
		start := reader.InputOffset()
		record, err := reader.Read()
		source.IgnoredBlankRows += blankPrefix(data[start:reader.InputOffset()])
		if len(source.Rows)+source.IgnoredBlankRows > maxRows {
			return Source{}, ErrSourceLimit
		}
		if err == io.EOF {
			return source, nil
		}
		if err != nil {
			return Source{}, fmt.Errorf("%w: invalid CSV record", ErrInvalidSource)
		}
		if len(source.Rows)+source.IgnoredBlankRows >= maxRows || len(record) > maxColumns {
			return Source{}, ErrSourceLimit
		}
		rowNumber, _ := reader.FieldPos(0)
		row := Row{SourceRow: rowNumber}
		if len(record) != len(source.Headers) {
			row.Issues = append(row.Issues, Issue{Code: "column_count"})
		}
		for index, value := range record {
			if len(value) > maxCellBytes {
				return Source{}, ErrSourceLimit
			}
			if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) {
				row.Issues = append(row.Issues, Issue{Code: "invalid_text", Column: index + 1})
			}
			significant := strings.TrimLeftFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
			if len(significant) > 0 && strings.ContainsRune("=+-@", rune(significant[0])) {
				row.Issues = append(row.Issues, Issue{Code: "formula_cell", Column: index + 1})
			}
			row.Cells = append(row.Cells, Cell{Text: value, Kind: "text"})
		}
		source.Rows = append(source.Rows, row)
	}
}

func blankPrefix(data []byte) int {
	count := 0
	for len(data) > 0 {
		if data[0] == '\n' {
			count++
			data = data[1:]
			continue
		}
		if len(data) > 1 && data[0] == '\r' && data[1] == '\n' {
			count++
			data = data[2:]
			continue
		}
		break
	}
	return count
}

// The standard reader allocates field indexes before checking their count.
// Bound framing first; encoding/csv still validates the actual CSV grammar.
func checkCSVShape(data []byte) error {
	quoted := false
	columns, records, fieldBytes := 1, 0, 0
	for index, value := range data {
		if value == '"' {
			quoted = !quoted
		}
		if !quoted {
			switch value {
			case ',':
				columns++
				fieldBytes = 0
				if columns > maxColumns {
					return ErrSourceLimit
				}
				continue
			case '\n':
				records++
				columns = 1
				fieldBytes = 0
				if records > maxRows+1 {
					return ErrSourceLimit
				}
				continue
			case '\r':
				if index+1 < len(data) && data[index+1] == '\n' {
					continue
				}
			}
		}
		fieldBytes++
		if fieldBytes > 2*maxCellBytes+2 {
			return ErrSourceLimit
		}
	}
	return nil
}

func normalizeHeaders(headers []string) ([]string, error) {
	if len(headers) == 0 {
		return nil, ErrInvalidSource
	}
	if len(headers) > maxColumns {
		return nil, ErrSourceLimit
	}
	var normalized []string
	for _, raw := range headers {
		header := strings.TrimSpace(raw)
		if len(header) > maxHeaderBytes {
			return nil, ErrSourceLimit
		}
		if header == "" || strings.ContainsFunc(header, unicode.IsControl) {
			return nil, fmt.Errorf("%w: blank or invalid header", ErrInvalidSource)
		}
		for _, prior := range normalized {
			if strings.EqualFold(prior, header) {
				return nil, fmt.Errorf("%w: duplicate header", ErrInvalidSource)
			}
		}
		normalized = append(normalized, header)
	}
	return normalized, nil
}
