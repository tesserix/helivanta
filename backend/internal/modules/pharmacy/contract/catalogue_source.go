package pharmacycontract

const SubjectCatalogueSourceScanRequested = "helivanta.in.pharmacy.catalogue_source_scan_requested.v1"

type CatalogueSourceScanRequestedData struct {
	OutletID    string `json:"outlet_id"`
	BatchID     string `json:"batch_id"`
	FileID      string `json:"file_id"`
	ScanAttempt int64  `json:"scan_attempt"`
}
