// Package catalogueimport parses untrusted pharmacy catalogue source files.
package catalogueimport

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"io"
	"strings"
)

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
	SHA256           string
	Headers          []string
	Rows             []Row
	IgnoredBlankRows int
}

// ParseCSV reads source text without interpreting numbers or expressions.
func ParseCSV(input []byte) (Source, error) {
	digest := sha256.Sum256(input)
	source := Source{SHA256: hex.EncodeToString(digest[:])}
	data := bytes.TrimPrefix(input, []byte{0xef, 0xbb, 0xbf})
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	headers, err := reader.Read()
	if err != nil {
		return Source{}, err
	}
	for _, header := range headers {
		source.Headers = append(source.Headers, strings.TrimSpace(header))
	}
	for {
		start := reader.InputOffset()
		record, err := reader.Read()
		source.IgnoredBlankRows += blankPrefix(data[start:reader.InputOffset()])
		if err == io.EOF {
			return source, nil
		}
		if err != nil {
			return Source{}, err
		}
		rowNumber, _ := reader.FieldPos(0)
		row := Row{SourceRow: rowNumber}
		for _, value := range record {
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
