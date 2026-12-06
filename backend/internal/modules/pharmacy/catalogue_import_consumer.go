package pharmacy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract" //nolint:depguard // own data-only contract
	"github.com/tesserix/helivanta/pkg/events"
	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"gorm.io/gorm"
)

// CatalogueSourceWorkflowID includes exact origin scope and a committed retry attempt.
func CatalogueSourceWorkflowID(in pharmacycontract.CatalogueSourceScanInput) (string, error) {
	if !validCatalogueSourceScanInput(in) {
		return "", ErrCatalogueSourceNotReady
	}
	return fmt.Sprintf("pharmacy-catalogue-source-%s-%s-%s-%s-a%d", in.TenantID, in.OutletID, in.BatchID, in.FileID, in.ScanAttempt), nil
}

func catalogueSourceEventInput(evt events.Event) (pharmacycontract.CatalogueSourceScanInput, error) {
	if evt.Type != pharmacycontract.SubjectCatalogueSourceScanRequested || evt.Version != 1 || evt.DestinationTenantID != "" || len(evt.Data) > 1024 {
		return pharmacycontract.CatalogueSourceScanInput{}, errors.New("evidence scan envelope invalid")
	}
	var data pharmacycontract.CatalogueSourceScanRequestedData
	dec := json.NewDecoder(bytes.NewReader(evt.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&data); err != nil {
		return pharmacycontract.CatalogueSourceScanInput{}, errors.New("evidence scan payload invalid")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return pharmacycontract.CatalogueSourceScanInput{}, errors.New("evidence scan payload invalid")
	}
	in := pharmacycontract.CatalogueSourceScanInput{TenantID: evt.TenantID, OutletID: data.OutletID, BatchID: data.BatchID, FileID: data.FileID, ScanAttempt: data.ScanAttempt}
	if !validCatalogueSourceScanInput(in) {
		return pharmacycontract.CatalogueSourceScanInput{}, errors.New("evidence scan scope invalid")
	}
	return in, nil
}

// CatalogueSourceScanConsumer acknowledges only an accepted, matching durable execution.
func CatalogueSourceScanConsumer(c client.Client) events.Consumer {
	return events.Consumer{
		Name: "pharmacy-catalogue-source-scan", Subject: pharmacycontract.SubjectCatalogueSourceScanRequested,
		Handle: func(_ context.Context, _ *gorm.DB, evt events.Event) error {
			_, err := catalogueSourceEventInput(evt)
			return err
		},
		AfterCommit: func(ctx context.Context, evt events.Event) error {
			in, err := catalogueSourceEventInput(evt)
			if err != nil {
				return err
			}
			if c == nil {
				return errors.New("evidence workflow client unavailable")
			}
			id, err := CatalogueSourceWorkflowID(in)
			if err != nil {
				return err
			}
			_, err = c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
				ID: id, TaskQueue: CatalogueSourceTaskQueue,
				WorkflowExecutionTimeout:                 45 * time.Minute,
				WorkflowIDReusePolicy:                    enums.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,
				WorkflowIDConflictPolicy:                 enums.WORKFLOW_ID_CONFLICT_POLICY_FAIL,
				WorkflowExecutionErrorWhenAlreadyStarted: true,
			}, CatalogueSourceWorkflowName, in)
			if err == nil {
				return nil
			}
			var duplicate *serviceerror.WorkflowExecutionAlreadyStarted
			if !errors.As(err, &duplicate) || duplicate.RunId == "" {
				return errors.New("evidence workflow start unavailable")
			}
			it := c.GetWorkflowHistory(ctx, id, duplicate.RunId, false, enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
			if !it.HasNext() {
				return errors.New("evidence workflow receipt unavailable")
			}
			first, err := it.Next()
			if err != nil {
				return errors.New("evidence workflow receipt unavailable")
			}
			started := first.GetWorkflowExecutionStartedEventAttributes()
			if started == nil || started.GetWorkflowType().GetName() != CatalogueSourceWorkflowName || started.GetTaskQueue().GetName() != CatalogueSourceTaskQueue {
				return errors.New("evidence workflow receipt mismatch")
			}
			var previous pharmacycontract.CatalogueSourceScanInput
			if err := converter.GetDefaultDataConverter().FromPayloads(started.GetInput(), &previous); err != nil || previous != in {
				return errors.New("evidence workflow receipt mismatch")
			}
			return nil
		},
	}
}
