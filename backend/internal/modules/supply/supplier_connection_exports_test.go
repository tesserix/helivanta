package supply

import "github.com/google/uuid"

type TestReferenceConnectionInput = referenceSupplierConnectionInput

var TestWriteReferenceConnection = writeReferenceSupplierConnection
var TestLoadReferenceConnection = loadReferenceSupplierConnection

type TestReferenceConnection = referenceSupplierConnection

var TestHospitalReferenceConnectionScope = func(s sellerOrderScope, h, d uuid.UUID) sellerOrderScope {
	s.product = "pharmacy"
	s.hospital = h
	s.department = d
	return s
}

var TestReferenceConnectionConflict = errSupplierExchangeConflict

var TestIndependentReferenceConnectionScope = func(s sellerOrderScope, product string) sellerOrderScope {
	s.product = product
	s.hospital = uuid.Nil
	s.department = uuid.Nil
	return s
}
