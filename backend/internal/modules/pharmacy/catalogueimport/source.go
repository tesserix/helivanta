package catalogueimport

// InspectSource checks bounded source/container syntax without selecting a sheet or approving rows.
func InspectSource(input []byte, contentType string) error {
	switch contentType {
	case "text/csv":
		_, err := ParseCSV(input)
		return err
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		_, err := XLSXSheetNames(input)
		return err
	default:
		return ErrInvalidSource
	}
}
