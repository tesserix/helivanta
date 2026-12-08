package events

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	awsEvents "github.com/aws/aws-lambda-go/events"
	"github.com/google/uuid"
)

var sqsARNPattern = regexp.MustCompile(`^arn:aws:sqs:([a-z]{2}(?:-[a-z0-9]+)+-[0-9]+):[0-9]{12}:[A-Za-z0-9_-]{1,80}$`)
var sqsSubjectPattern = regexp.MustCompile(`^helivanta\.(in|out)\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.v[1-9][0-9]*$`)
var sqsConsumerPattern = regexp.MustCompile(`^[a-z]+-[a-z-]+$`)

// NewSQSHandler binds one registered consumer to one standard queue with raw SNS delivery.
// The event-source mapping must enable ReportBatchItemFailures and an SQS redrive policy.
func NewSQSHandler(db OutboxStore, consumer Consumer, queueARN string, directedSubjects ...string) (func(context.Context, awsEvents.SQSEvent) (awsEvents.SQSEventResponse, error), error) {
	queue := sqsARNPattern.FindStringSubmatch(queueARN)
	if db == nil || len(queue) != 2 || !sqsConsumerPattern.MatchString(consumer.Name) || !sqsSubjectPattern.MatchString(consumer.Subject) || consumer.Handle == nil {
		return nil, errors.New("events: invalid SQS consumer binding")
	}
	directed := false
	for _, subject := range directedSubjects {
		if !sqsSubjectPattern.MatchString(subject) {
			return nil, errors.New("events: invalid directed subject")
		}
		if subject == consumer.Subject {
			directed = true
		}
	}
	return func(ctx context.Context, batch awsEvents.SQSEvent) (awsEvents.SQSEventResponse, error) {
		result := awsEvents.SQSEventResponse{BatchItemFailures: []awsEvents.SQSBatchItemFailure{}}
		if len(batch.Records) > 10 {
			return result, errors.New("events: SQS batch exceeds configured bound")
		}
		seen := make(map[string]bool, len(batch.Records))
		for _, record := range batch.Records {
			// Only the configured event source is accepted; message attributes cannot select a consumer.
			if record.EventSource != "aws:sqs" || record.EventSourceARN != queueARN || record.AWSRegion != queue[1] || record.MessageId == "" || len(record.MessageId) > 128 || seen[record.MessageId] {
				return result, errors.New("events: SQS source or message identity refused")
			}
			seen[record.MessageId] = true
		}
		for _, record := range batch.Records {
			if err := consumeSQSRecord(ctx, db, consumer, directed, record); err != nil {
				// Returning the original message ID keeps poison and uncertain work in SQS for retry/DLQ.
				result.BatchItemFailures = append(result.BatchItemFailures, awsEvents.SQSBatchItemFailure{ItemIdentifier: record.MessageId})
			}
		}
		return result, nil
	}, nil
}

func consumeSQSRecord(ctx context.Context, db OutboxStore, consumer Consumer, directed bool, record awsEvents.SQSMessage) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("events: SQS consumer failed")
		}
	}()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	subject := record.MessageAttributes["subject"]
	if subject.DataType != "String" || subject.StringValue == nil || *subject.StringValue != consumer.Subject || len(record.Body) > 256<<10 {
		return errors.New("events: SQS payload or subject refused")
	}
	var evt Event
	if json.Unmarshal([]byte(record.Body), &evt) != nil || evt.Type == "" || evt.Version < 1 || evt.OccurredAt.IsZero() || len(evt.Data) == 0 || string(evt.Data) == "null" {
		return errors.New("events: SQS event envelope refused")
	}
	id, parseErr := uuid.Parse(evt.ID)
	if parseErr != nil || id == uuid.Nil {
		return errors.New("events: SQS event identity refused")
	}
	for _, tenant := range []string{evt.TenantID, evt.DestinationTenantID} {
		if tenant == "" {
			continue
		}
		id, err := uuid.Parse(tenant)
		if err != nil || id == uuid.Nil {
			return errors.New("events: SQS tenant identity refused")
		}
	}
	if evt.DestinationTenantID != "" && (!directed || evt.TenantID == "") {
		return errors.New("events: SQS directed event refused")
	}
	// A subject's version is part of the reviewed contract, never selected by its payload.
	if !strings.HasSuffix(consumer.Subject, ".v"+strconv.Itoa(evt.Version)) {
		return errors.New("events: SQS event version refused")
	}
	if err := runConsumerTx(ctx, db, consumer, evt); err != nil {
		return err
	}
	if consumer.AfterCommit != nil {
		externalCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return consumer.AfterCommit(externalCtx, evt)
	}
	return nil
}
