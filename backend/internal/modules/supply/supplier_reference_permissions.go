package supply

import "github.com/tesserix/helivanta/pkg/authz"

const (
	PermSupplierConnectionSelect    authz.Permission = "supply.supplier_connection.select"
	PermSupplierConnectionRead      authz.Permission = "supply.supplier_connection.read"
	PermSupplierConnectionConfigure authz.Permission = "supply.supplier_connection.configure"
	PermSupplierTransmissionRead    authz.Permission = "supply.supplier_transmission.read"
	PermSupplierTransmissionPrepare authz.Permission = "supply.supplier_transmission.prepare"
)
