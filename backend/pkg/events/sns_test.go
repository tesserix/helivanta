package events_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

const snsTopic = "arn:aws:sns:ap-south-1:737498657979:helivanta-development-events"

type snsStub func(context.Context, *sns.PublishInput) (*sns.PublishOutput, error)

func (stub snsStub) Publish(ctx context.Context, input *sns.PublishInput, _ ...func(*sns.Options)) (*sns.PublishOutput, error) {
	return stub(ctx, input)
}

func snsDatabase(t *testing.T) *tenantdb.DB {
	t.Helper()
	app, owner, system := testinfra.StartPostgres(t)
	db, err := tenantdb.OpenWithSystem(app, owner, system)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Migrate(t.Context(), append(tenantdb.Migrations(), events.Migrations()...)))
	return db
}

func snsEvent(t *testing.T, db *tenantdb.DB, tenant string) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		return events.Enqueue(tx, sqsSubject, events.Event{ID: id, Type: "Completed", Version: 1, TenantID: tenant, Data: json.RawMessage(`{"reference":"synthetic"}`)})
	}))
	return id
}

func snsUnpublished(t *testing.T, db *tenantdb.DB, tenant string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM outbox_events WHERE published_at IS NULL`).Scan(&count).Error
	}))
	return count
}

func TestSNSDispatcherPublishesCommittedEnvelopesWithoutDatabaseLocks(t *testing.T) {
	db := snsDatabase(t)
	tenant := uuid.NewString()
	id := snsEvent(t, db, tenant)
	var publisher *events.SNSPublisher
	var err error
	calls := 0
	publisher, err = events.NewSNSPublisher(snsStub(func(ctx context.Context, input *sns.PublishInput) (*sns.PublishOutput, error) {
		calls++
		require.Equal(t, snsTopic, aws.ToString(input.TopicArn))
		require.Equal(t, sqsSubject, aws.ToString(input.MessageAttributes["subject"].StringValue))
		require.Equal(t, "String", aws.ToString(input.MessageAttributes["subject"].DataType))
		var envelope events.Event
		require.NoError(t, json.Unmarshal([]byte(aws.ToString(input.Message)), &envelope))
		require.Equal(t, id, envelope.ID)
		require.Equal(t, tenant, envelope.TenantID)
		require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
			return tx.Exec(`SELECT id FROM outbox_events WHERE id=? FOR UPDATE NOWAIT`, id).Error
		}), "SNS must never execute while holding the outbox transaction/row lock")
		other, err := events.DispatchSNS(ctx, db, publisher)
		require.NoError(t, err)
		require.Zero(t, other.Claimed, "a concurrent dispatcher must respect the active lease")
		return &sns.PublishOutput{MessageId: aws.String("synthetic-provider-ack")}, nil
	}), snsTopic)
	require.NoError(t, err)
	result, err := events.DispatchSNS(t.Context(), db, publisher)
	require.NoError(t, err)
	require.Equal(t, 1, result.Claimed)
	require.Equal(t, 1, result.Published)
	require.Zero(t, result.Failed)
	require.Equal(t, 1, calls)
	require.Zero(t, snsUnpublished(t, db, tenant))
}

func TestSNSDispatcherRetriesUncertainPublishWithoutChangingBusinessIdentity(t *testing.T) {
	db := snsDatabase(t)
	tenant := uuid.NewString()
	id := snsEvent(t, db, tenant)
	calls := 0
	publisher, err := events.NewSNSPublisher(snsStub(func(_ context.Context, input *sns.PublishInput) (*sns.PublishOutput, error) {
		calls++
		var evt events.Event
		require.NoError(t, json.Unmarshal([]byte(aws.ToString(input.Message)), &evt))
		require.Equal(t, id, evt.ID)
		if calls == 1 {
			return nil, errors.New("synthetic-private-provider-response")
		}
		return &sns.PublishOutput{MessageId: aws.String("ack")}, nil
	}), snsTopic)
	require.NoError(t, err)
	result, err := events.DispatchSNS(t.Context(), db, publisher)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "synthetic-private-provider-response")
	require.Equal(t, 1, result.Failed)
	require.EqualValues(t, 1, snsUnpublished(t, db, tenant))
	delayed, err := events.DispatchSNS(t.Context(), db, publisher)
	require.NoError(t, err)
	require.Zero(t, delayed.Claimed, "failed publishes must wait for the bounded retry interval")
	require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE outbox_events SET publish_lease_until=now()-interval '1 second' WHERE id=?`, id).Error
	}))
	result, err = events.DispatchSNS(t.Context(), db, publisher)
	require.NoError(t, err)
	require.Equal(t, 1, result.Published)
	require.Equal(t, 2, calls)
	require.Zero(t, snsUnpublished(t, db, tenant))
}

func TestSNSDispatcherReclaimsExpiredLeasesAndBoundsEachInvocation(t *testing.T) {
	db := snsDatabase(t)
	tenant := uuid.NewString()
	for range 21 {
		snsEvent(t, db, tenant)
	}
	require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE outbox_events SET publish_lease_id=?,publish_lease_until=now()-interval '1 second'`, uuid.NewString()).Error
	}))
	publisher, err := events.NewSNSPublisher(snsStub(func(context.Context, *sns.PublishInput) (*sns.PublishOutput, error) {
		return &sns.PublishOutput{MessageId: aws.String("ack")}, nil
	}), snsTopic)
	require.NoError(t, err)
	result, err := events.DispatchSNS(t.Context(), db, publisher)
	require.NoError(t, err)
	require.Equal(t, 20, result.Claimed)
	require.Equal(t, 20, result.Published)
	require.EqualValues(t, 1, snsUnpublished(t, db, tenant))
	result, err = events.DispatchSNS(t.Context(), db, publisher)
	require.NoError(t, err)
	require.Equal(t, 1, result.Published)
	require.Zero(t, snsUnpublished(t, db, tenant))
}

func TestSNSDispatcherDoesNotStarveNewWorkBehindAnExpiredPoisonBatch(t *testing.T) {
	db := snsDatabase(t)
	tenant := uuid.NewString()
	for range 20 {
		snsEvent(t, db, tenant)
	}
	healthy := snsEvent(t, db, tenant)
	require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE outbox_events SET created_at=now()-interval '1 hour' WHERE id<>?`, healthy).Error
	}))
	var seen []string
	publisher, err := events.NewSNSPublisher(snsStub(func(_ context.Context, input *sns.PublishInput) (*sns.PublishOutput, error) {
		var evt events.Event
		require.NoError(t, json.Unmarshal([]byte(aws.ToString(input.Message)), &evt))
		seen = append(seen, evt.ID)
		if evt.ID != healthy {
			return nil, errors.New("synthetic permanent refusal")
		}
		return &sns.PublishOutput{MessageId: aws.String("ack")}, nil
	}), snsTopic)
	require.NoError(t, err)
	first, err := events.DispatchSNS(t.Context(), db, publisher)
	require.Error(t, err)
	require.Equal(t, 20, first.Failed)
	require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE outbox_events SET publish_lease_until=now()-interval '1 second' WHERE publish_lease_id IS NOT NULL`).Error
	}))
	second, err := events.DispatchSNS(t.Context(), db, publisher)
	require.Error(t, err)
	require.Equal(t, 1, second.Published, "a complete failed batch must not block later valid events")
	// UPDATE RETURNING has no delivery-order guarantee; durable inclusion is the contract.
	require.Contains(t, seen[20:], healthy)
	var published bool
	require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT published_at IS NOT NULL FROM outbox_events WHERE id=?`, healthy).Scan(&published).Error
	}))
	require.True(t, published)
}

func TestSNSDispatcherDoesNotSettleMissingProviderAcknowledgments(t *testing.T) {
	for _, ack := range []*sns.PublishOutput{nil, {}} {
		db := snsDatabase(t)
		tenant := uuid.NewString()
		snsEvent(t, db, tenant)
		publisher, err := events.NewSNSPublisher(snsStub(func(context.Context, *sns.PublishInput) (*sns.PublishOutput, error) { return ack, nil }), snsTopic)
		require.NoError(t, err)
		result, err := events.DispatchSNS(t.Context(), db, publisher)
		require.Error(t, err)
		require.Zero(t, result.Published)
		require.EqualValues(t, 1, snsUnpublished(t, db, tenant))
	}
}

func TestSNSDispatcherRefusesOversizedAndUndeclaredDirectedEnvelopesWithoutDiscardingWork(t *testing.T) {
	for _, oversized := range []bool{false, true} {
		db := snsDatabase(t)
		tenant := uuid.NewString()
		evt := events.Event{ID: uuid.NewString(), Type: "Completed", Version: 1, TenantID: tenant, DestinationTenantID: uuid.NewString(), Data: json.RawMessage(`{}`)}
		if oversized {
			evt.DestinationTenantID = ""
			evt.Data = json.RawMessage(`{"reference":"` + strings.Repeat("x", 256<<10) + `"}`)
		}
		require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error { return events.Enqueue(tx, sqsSubject, evt) }))
		calls := 0
		publisher, err := events.NewSNSPublisher(snsStub(func(context.Context, *sns.PublishInput) (*sns.PublishOutput, error) {
			calls++
			return &sns.PublishOutput{MessageId: aws.String("ack")}, nil
		}), snsTopic)
		require.NoError(t, err)
		result, err := events.DispatchSNS(t.Context(), db, publisher)
		require.Error(t, err)
		require.Zero(t, calls)
		require.Zero(t, result.Published)
		require.EqualValues(t, 1, snsUnpublished(t, db, tenant))
	}
}
