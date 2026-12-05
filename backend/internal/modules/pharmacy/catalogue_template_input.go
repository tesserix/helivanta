package pharmacy

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

func (in *CatalogueTemplateInput) UnmarshalJSON(data []byte) error {
	type wire CatalogueTemplateInput
	var decoded wire
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return errors.New("template text must be valid UTF-8")
	}
	date, err := time.Parse(time.DateOnly, decoded.EffectiveFrom)
	if err != nil || date.Format(time.DateOnly) != decoded.EffectiveFrom {
		return errors.New("template effective_from must be a valid calendar date")
	}
	decoded.Name = strings.TrimSpace(decoded.Name)
	decoded.Reason = strings.TrimSpace(decoded.Reason)
	texts := []string{decoded.Name, decoded.Reason}
	for i := range decoded.Lines {
		line := &decoded.Lines[i]
		if line.ProductID.Version() != 7 || line.ProductID.Variant() != uuid.RFC4122 {
			return errors.New("template product must be a UUIDv7 record")
		}
		line.UnitOfIssue = strings.TrimSpace(line.UnitOfIssue)
		texts = append(texts, line.UnitOfIssue)
	}
	for _, value := range texts {
		for _, r := range value {
			if r < 0x20 || r == 0x7f {
				return errors.New("template text must not contain control characters")
			}
		}
	}
	*in = CatalogueTemplateInput(decoded)
	return nil
}
