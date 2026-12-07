package contract

const SubjectCatalogueSourceScanRequested = "helivanta.in.pharmacy.catalogue_source_scan_requested.v1"

type CatalogueSourceScanRequestedData struct {
	OutletID    string `json:"outlet_id"`
	BatchID     string `json:"batch_id"`
	FileID      string `json:"file_id"`
	ScanAttempt int64  `json:"scan_attempt"`
}

const SubjectCatalogueSourceChanged = "helivanta.in.pharmacy.catalogue_source_changed.v1"

type CatalogueSourceScanInput struct {
	TenantID    string `json:"tenant_id"`
	OutletID    string `json:"outlet_id"`
	BatchID     string `json:"batch_id"`
	FileID      string `json:"file_id"`
	ScanAttempt int64  `json:"scan_attempt"`
}

type CatalogueSourceChangedData struct {
	CatalogueSourceScanRequestedData
	SourceVersion int64  `json:"source_version"`
	Status        string `json:"status"`
}
