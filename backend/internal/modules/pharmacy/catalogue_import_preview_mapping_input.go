package pharmacy

import "encoding/json"

func (in *CatalogueImportMappingReference) UnmarshalJSON(data []byte) error {
	if cataloguePreviewObject(data, "outlet_id", "profile_id", "revision_id", "version") != nil {
		return errCatalogueImportPreviewInput
	}
	type wire CatalogueImportMappingReference
	var decoded wire
	if json.Unmarshal(data, &decoded) != nil || decoded.Version < 1 || decoded.Version > 9007199254740991 {
		return errCatalogueImportPreviewInput
	}
	for _, id := range []string{decoded.OutletID.String(), decoded.ProfileID.String(), decoded.RevisionID.String()} {
		if _, err := catalogueTemplateID(id); err != nil {
			return errCatalogueImportPreviewInput
		}
	}
	*in = CatalogueImportMappingReference(decoded)
	return nil
}

// MarshalJSON preserves pre-profile command hashes by omitting absent provenance.
func (in CatalogueImportPreviewInput) MarshalJSON() ([]byte, error) {
	type wire CatalogueImportPreviewInput
	return json.Marshal(struct {
		wire
		MappingProfile *CatalogueImportMappingReference `json:"mapping_profile,omitempty"`
	}{wire: wire(in), MappingProfile: in.MappingProfile})
}

// MarshalJSON preserves the original receipt shape for manually mapped previews.
func (in CatalogueImportPreview) MarshalJSON() ([]byte, error) {
	type wire CatalogueImportPreview
	return json.Marshal(struct {
		wire
		MappingProfile *CatalogueImportMappingReference `json:"mapping_profile,omitempty"`
	}{wire: wire(in), MappingProfile: in.MappingProfile})
}
