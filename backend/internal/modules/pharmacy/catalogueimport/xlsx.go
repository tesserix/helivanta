package catalogueimport

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/xuri/excelize/v2"
)

const maxWorkbookExpandedBytes int64 = 32 * 1024 * 1024
const maxWorkbookEntries = 128
const maxWorkbookSheets = 16

func openWorkbook(input []byte) (*excelize.File, error) {
	if len(input) > maxFileBytes {
		return nil, ErrSourceLimit
	}
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		return nil, ErrInvalidSource
	}
	if len(archive.File) > maxWorkbookEntries {
		return nil, ErrSourceLimit
	}
	names := make(map[string]bool, len(archive.File))
	var expanded uint64
	for _, entry := range archive.File {
		name := strings.TrimSuffix(entry.Name, "/")
		key := strings.ToLower(entry.Name)
		if names[key] || name == "" || path.IsAbs(name) || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "\\") || strings.ContainsFunc(name, unicode.IsControl) || entry.Mode()&fs.ModeSymlink != 0 || entry.Flags&1 != 0 {
			return nil, ErrInvalidSource
		}
		names[key] = true
		if entry.UncompressedSize64 > uint64(maxWorkbookExpandedBytes)-expanded {
			return nil, ErrSourceLimit
		}
		expanded += entry.UncompressedSize64
		if strings.HasSuffix(key, ".bin") || strings.Contains(key, "/externallinks/") || strings.Contains(key, "/embeddings/") || strings.Contains(key, "/activex/") {
			return nil, ErrInvalidSource
		}
	}
	for _, entry := range archive.File {
		if strings.HasPrefix(strings.ToLower(entry.Name), "xl/worksheets/") && strings.HasSuffix(strings.ToLower(entry.Name), ".xml") {
			if err := checkWorksheetShape(entry); err != nil {
				return nil, err
			}
		}
		if strings.HasSuffix(strings.ToLower(entry.Name), ".rels") {
			if err := checkWorkbookRelationships(entry); err != nil {
				return nil, err
			}
		}
	}
	file, err := excelize.OpenReader(bytes.NewReader(input), excelize.Options{RawCellValue: true, UnzipSizeLimit: maxWorkbookExpandedBytes, UnzipXMLSizeLimit: maxWorkbookExpandedBytes})
	if err != nil {
		if file != nil && file.Close() != nil {
			return nil, ErrInvalidSource
		}
		return nil, ErrInvalidSource
	}
	return file, nil
}

func workbookSheets(file *excelize.File) ([]string, error) {
	names := file.GetSheetList()
	if len(names) == 0 {
		return nil, ErrInvalidSource
	}
	if len(names) > maxWorkbookSheets {
		return nil, ErrSourceLimit
	}
	for index, name := range names {
		if name == "" || strings.ContainsFunc(name, unicode.IsControl) {
			return nil, ErrInvalidSource
		}
		for _, prior := range names[:index] {
			if strings.EqualFold(prior, name) {
				return nil, ErrInvalidSource
			}
		}
	}
	return names, nil
}

// XLSXSheetNames lists bounded worksheet choices without inferring a data sheet.
func XLSXSheetNames(input []byte) (names []string, err error) {
	file, err := openWorkbook(input)
	if err != nil {
		return nil, err
	}
	defer func() {
		if file.Close() != nil {
			names = nil
			err = ErrInvalidSource
		}
	}()
	return workbookSheets(file)
}

// ParseXLSX reads raw source values and holds formulas for explicit correction.
func ParseXLSX(input []byte, sheetName string) (source Source, err error) {
	file, err := openWorkbook(input)
	if err != nil {
		return Source{}, err
	}
	defer func() {
		if file.Close() != nil {
			source = Source{}
			err = ErrInvalidSource
		}
	}()
	names, err := workbookSheets(file)
	if err != nil {
		return Source{}, err
	}
	if sheetName == "" {
		if len(names) != 1 {
			return Source{}, ErrInvalidSource
		}
		sheetName = names[0]
	}
	found := false
	for _, name := range names {
		if name == sheetName {
			found = true
		}
	}
	if !found {
		return Source{}, ErrInvalidSource
	}
	rows, err := file.Rows(sheetName)
	if err != nil {
		return Source{}, ErrInvalidSource
	}
	defer func() {
		if rows.Close() != nil {
			source = Source{}
			err = ErrInvalidSource
		}
	}()
	digest := sha256.Sum256(input)
	source = Source{SHA256: hex.EncodeToString(digest[:]), SheetName: sheetName}
	position := 0
	for rows.Next() {
		position++
		if position > maxRows+1 {
			return Source{}, ErrSourceLimit
		}
		values, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return Source{}, ErrInvalidSource
		}
		if len(values) > maxColumns {
			return Source{}, ErrSourceLimit
		}
		if position == 1 {
			for column := range values {
				reference, err := excelize.CoordinatesToCellName(column+1, position)
				if err != nil {
					return Source{}, ErrInvalidSource
				}
				formula, err := file.GetCellFormula(sheetName, reference)
				if err != nil || formula != "" {
					return Source{}, ErrInvalidSource
				}
			}
			source.Headers, err = normalizeHeaders(values)
			if err != nil {
				return Source{}, err
			}
			continue
		}
		if len(values) == 0 {
			source.IgnoredBlankRows++
			continue
		}
		row := Row{SourceRow: position}
		if len(values) > len(source.Headers) {
			row.Issues = append(row.Issues, Issue{Code: "column_count"})
		}
		width := max(len(values), len(source.Headers))
		for column := 0; column < width; column++ {
			value := ""
			if column < len(values) {
				value = values[column]
			}
			if len(value) > maxCellBytes {
				return Source{}, ErrSourceLimit
			}
			reference, err := excelize.CoordinatesToCellName(column+1, position)
			if err != nil {
				return Source{}, ErrInvalidSource
			}
			formula, err := file.GetCellFormula(sheetName, reference)
			if err != nil {
				return Source{}, ErrInvalidSource
			}
			cellType, err := file.GetCellType(sheetName, reference)
			if err != nil {
				return Source{}, ErrInvalidSource
			}
			if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) {
				row.Issues = append(row.Issues, Issue{Code: "invalid_text", Column: column + 1})
			}
			cell := Cell{Text: value, Kind: "text"}
			if formula != "" || cellType == excelize.CellTypeFormula {
				if len(formula) > maxCellBytes {
					return Source{}, ErrSourceLimit
				}
				cell = Cell{Text: formula, Kind: "formula"}
				row.Issues = append(row.Issues, Issue{Code: "formula_cell", Column: column + 1})
			} else {
				switch cellType {
				case excelize.CellTypeNumber, excelize.CellTypeUnset:
					if value != "" {
						cell.Kind = "number"
					}
				case excelize.CellTypeBool:
					cell.Kind = "boolean"
				case excelize.CellTypeDate:
					cell.Kind = "date"
				case excelize.CellTypeError:
					cell.Kind = "error"
					row.Issues = append(row.Issues, Issue{Code: "error_cell", Column: column + 1})
				}
			}
			row.Cells = append(row.Cells, cell)
		}
		source.Rows = append(source.Rows, row)
	}
	if rows.Error() != nil || position == 0 {
		return Source{}, ErrInvalidSource
	}
	return source, nil
}

func checkWorkbookRelationships(entry *zip.File) (err error) {
	reader, err := entry.Open()
	if err != nil {
		return ErrInvalidSource
	}
	defer func() {
		if reader.Close() != nil {
			err = ErrInvalidSource
		}
	}()
	decoder := xml.NewDecoder(io.LimitReader(reader, maxWorkbookExpandedBytes+1))
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return ErrInvalidSource
		}
		switch value := token.(type) {
		case xml.StartElement:
			depth++
			if depth > 32 {
				return ErrSourceLimit
			}
			if value.Name.Local == "Relationship" {
				for _, attribute := range value.Attr {
					if attribute.Name.Local == "TargetMode" && !strings.EqualFold(attribute.Value, "Internal") {
						return ErrInvalidSource
					}
				}
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			return ErrInvalidSource
		}
	}
}

// Bound sparse coordinates before Excelize expands its in-memory worksheet.
func checkWorksheetShape(entry *zip.File) (err error) {
	reader, err := entry.Open()
	if err != nil {
		return ErrInvalidSource
	}
	defer func() {
		if reader.Close() != nil {
			err = ErrInvalidSource
		}
	}()
	decoder := xml.NewDecoder(io.LimitReader(reader, maxWorkbookExpandedBytes+1))
	depth, roots, row, column := 0, 0, 0, 0
	inRow := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			if roots != 1 || depth != 0 {
				return ErrInvalidSource
			}
			return nil
		}
		if err != nil {
			return ErrInvalidSource
		}
		switch value := token.(type) {
		case xml.StartElement:
			depth++
			if depth > 32 {
				return ErrSourceLimit
			}
			if depth == 1 {
				roots++
				if roots != 1 || value.Name.Local != "worksheet" {
					return ErrInvalidSource
				}
			}
			switch value.Name.Local {
			case "row":
				if depth != 3 || inRow {
					return ErrInvalidSource
				}
				next := row + 1
				for _, attribute := range value.Attr {
					if attribute.Name.Local == "r" {
						next, err = strconv.Atoi(attribute.Value)
						if err != nil {
							return ErrInvalidSource
						}
					}
				}
				if next <= row {
					return ErrInvalidSource
				}
				if next > maxRows+1 {
					return ErrSourceLimit
				}
				row, column, inRow = next, 0, true
			case "c":
				if depth != 4 || !inRow {
					return ErrInvalidSource
				}
				next, cellRow := column+1, row
				for _, attribute := range value.Attr {
					if attribute.Name.Local == "r" {
						next, cellRow, err = excelize.CellNameToCoordinates(attribute.Value)
						if err != nil {
							return ErrInvalidSource
						}
					}
				}
				if cellRow != row || next <= column {
					return ErrInvalidSource
				}
				if next > maxColumns {
					return ErrSourceLimit
				}
				column = next
			case "f":
				if !inRow || row == 1 {
					return ErrInvalidSource
				}
				var formula string
				if err := decoder.DecodeElement(&formula, &value); err != nil || strings.TrimSpace(formula) == "" {
					return ErrInvalidSource
				}
				if len(formula) > maxCellBytes {
					return ErrSourceLimit
				}
				depth--
			}
		case xml.EndElement:
			if value.Name.Local == "row" {
				inRow = false
			}
			depth--
		case xml.Directive:
			return ErrInvalidSource
		}
	}
}
