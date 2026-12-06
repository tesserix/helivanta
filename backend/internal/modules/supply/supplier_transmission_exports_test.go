package supply

var TestReferenceSourceOrderAt = referenceApprovedSourceOrderAt
var TestPrepareReferenceTransmission = prepareReferenceSupplierTransmission
var TestInsertReferenceTransmission = insertReferenceSupplierTransmission

var TestLoadReferenceTransmission = loadReferenceSupplierTransmission

var TestPrepareOrRecoverReferenceTransmission = prepareOrRecoverReferenceTransmission

var TestRecordReferenceAcknowledgement = recordReferenceSupplierAcknowledgement

var TestStartReferenceSupplier = startReferenceSupplierSimulator
var TestTransmitReferenceSupplier = (*referenceSupplierClient).transmit
var TestRecoverReferenceSupplier = (*referenceSupplierClient).recover

var TestReferenceSupplierEndpoint = func(c *referenceSupplierClient) string { return c.endpoint }
