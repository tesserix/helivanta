package events

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"
	"github.com/google/uuid"
)

var errSNSUnavailable = errors.New("events: SNS publication unavailable")
var errOutboxUnavailable = errors.New("events: outbox dispatch unavailable")

// SNSAPI is the workload-identity SNS operation used by the outbox dispatcher.
type SNSAPI interface {
	Publish(context.Context, *sns.PublishInput, ...func(*sns.Options)) (*sns.PublishOutput, error)
}

// SNSPublisher targets only Helivanta's development event topic, never SMS or email destinations.
type SNSPublisher struct {
	client   SNSAPI
	topic    string
	directed map[string]bool
}

// NewSNSPublisher binds delivery to the dev topic and the registry's immutable directed-subject allowlist.
func NewSNSPublisher(client SNSAPI, topic string, directedSubjects ...string) (*SNSPublisher, error) {
	if client == nil || topic != "arn:aws:sns:ap-south-1:737498657979:helivanta-development-events" {
		return nil, errors.New("events: invalid development SNS binding")
	}
	directed := make(map[string]bool, len(directedSubjects))
	for _, subject := range directedSubjects {
		if !sqsSubjectPattern.MatchString(subject) {
			return nil, errors.New("events: invalid directed subject")
		}
		directed[subject] = true
	}
	return &SNSPublisher{client: client, topic: topic, directed: directed}, nil
}

func (p *SNSPublisher) publish(ctx context.Context, row outboxRow) error {
	if !sqsSubjectPattern.MatchString(row.Subject) || !utf8.Valid(row.Payload) || len(row.Payload)+len(row.Subject)+len("subject")+len("String") > 256<<10 {
		return errSNSUnavailable
	}
	var evt Event
	if json.Unmarshal(row.Payload, &evt) != nil || evt.Type == "" || evt.OccurredAt.IsZero() || evt.Version < 1 || !strings.HasSuffix(row.Subject, ".v"+strconv.Itoa(evt.Version)) || len(evt.Data) == 0 || string(evt.Data) == "null" {
		return errSNSUnavailable
	}
	id, err := uuid.Parse(evt.ID)
	if err != nil || id == uuid.Nil || id != row.ID {
		return errSNSUnavailable
	}
	if evt.TenantID == "" {
		if row.TenantID != nil {
			return errSNSUnavailable
		}
	} else {
		tenant, err := uuid.Parse(evt.TenantID)
		if err != nil || tenant == uuid.Nil || row.TenantID == nil || tenant != *row.TenantID {
			return errSNSUnavailable
		}
	}
	if evt.DestinationTenantID != "" {
		destination, err := uuid.Parse(evt.DestinationTenantID)
		if err != nil || destination == uuid.Nil || evt.TenantID == "" || !p.directed[row.Subject] {
			return errSNSUnavailable
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result, err := p.client.Publish(ctx, &sns.PublishInput{
		TopicArn: aws.String(p.topic), Message: aws.String(string(row.Payload)),
		MessageAttributes: map[string]types.MessageAttributeValue{"subject": {DataType: aws.String("String"), StringValue: aws.String(row.Subject)}},
	})
	if err != nil || result == nil || aws.ToString(result.MessageId) == "" {
		return errSNSUnavailable
	}
	return nil
}
