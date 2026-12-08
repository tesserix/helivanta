package events_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	awsEvents "github.com/aws/aws-lambda-go/events"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

const sqsQueueARN = "arn:aws:sqs:ap-south-1:737498657979:helivanta-development-test"
const sqsSubject = "helivanta.in.test.completed.v1"

func sqsRecord(t *testing.T, evt events.Event) awsEvents.SQSMessage {
	t.Helper()
	body, err := json.Marshal(evt)
	require.NoError(t, err)
	return awsEvents.SQSMessage{
		MessageId: uuid.NewString(), Body: string(body), EventSource: "aws:sqs",
		EventSourceARN: sqsQueueARN, AWSRegion: "ap-south-1",
		MessageAttributes: map[string]awsEvents.SQSMessageAttribute{
			"subject": {DataType: "String", StringValue: pointer(sqsSubject)},
		},
	}
}

func pointer(v string) *string { return &v }

func sqsDatabase(t *testing.T) *tenantdb.DB {
	t.Helper()
	app, owner, system := testinfra.StartPostgres(t)
	db, err := tenantdb.OpenWithSystem(app, owner, system)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.Migrate(t.Context(), append(tenantdb.Migrations(), events.Migrations()...)))
	require.NoError(t, db.WithAdmin(t.Context(), func(tx *gorm.DB) error {
		return tx.Exec(`CREATE TABLE sqs_test_effects (tenant_id uuid NOT NULL, event_id uuid NOT NULL, PRIMARY KEY(tenant_id,event_id));
		 ALTER TABLE sqs_test_effects ENABLE ROW LEVEL SECURITY;
		 ALTER TABLE sqs_test_effects FORCE ROW LEVEL SECURITY;
		 CREATE POLICY tenant_isolation ON sqs_test_effects
		 USING (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)
		 WITH CHECK (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
		 GRANT SELECT,INSERT ON sqs_test_effects TO hms_app;
		 GRANT SELECT ON sqs_test_effects TO helivanta_system;`).Error
	}))
	return db
}

func TestSQSConsumerCommitsOnceAndRetriesRequiredExternalEffects(t *testing.T) {
	db := sqsDatabase(t)
	writes, starts := 0, 0
	consumer := events.Consumer{Name: "test-completed", Subject: sqsSubject,
		Handle: func(ctx context.Context, tx *gorm.DB, evt events.Event) error {
			var tenant string
			require.NoError(t, tx.Raw(`SELECT current_setting('app.tenant_id')`).Scan(&tenant).Error)
			require.Equal(t, evt.TenantID, tenant)
			writes++
			return tx.Exec(`INSERT INTO sqs_test_effects(tenant_id,event_id) VALUES(?,?)`, evt.TenantID, evt.ID).Error
		},
		AfterCommit: func(ctx context.Context, evt events.Event) error {
			var claims int64
			require.NoError(t, db.WithSystem(ctx, func(tx *gorm.DB) error {
				return tx.Raw(`SELECT count(*) FROM processed_events WHERE consumer=? AND event_id=?`, "test-completed", evt.ID).Scan(&claims).Error
			}))
			require.EqualValues(t, 1, claims, "external effects require a committed inbox claim")
			starts++
			if starts == 1 {
				return errors.New("synthetic unavailable dependency")
			}
			return nil
		},
	}
	handler, err := events.NewSQSHandler(db, consumer, sqsQueueARN)
	require.NoError(t, err)
	evt := events.Event{ID: uuid.NewString(), Type: "Completed", Version: 1, TenantID: uuid.NewString(), OccurredAt: time.Now().UTC(), Data: json.RawMessage(`{}`)}
	record := sqsRecord(t, evt)
	for attempt := 0; attempt < 3; attempt++ {
		result, err := handler(t.Context(), awsEvents.SQSEvent{Records: []awsEvents.SQSMessage{record}})
		require.NoError(t, err)
		if attempt == 0 {
			require.Equal(t, []awsEvents.SQSBatchItemFailure{{ItemIdentifier: record.MessageId}}, result.BatchItemFailures)
		} else {
			require.Empty(t, result.BatchItemFailures)
		}
	}
	require.Equal(t, 1, writes)
	require.Equal(t, 3, starts, "redelivery retries external work after the existing claim")
	evt.Data = json.RawMessage(`{"different":"command"}`)
	result, err := handler(t.Context(), awsEvents.SQSEvent{Records: []awsEvents.SQSMessage{sqsRecord(t, evt)}})
	require.NoError(t, err)
	require.Len(t, result.BatchItemFailures, 1)
	require.Equal(t, 3, starts, "a conflicting duplicate must never start external work")
	var effects int64
	require.NoError(t, db.WithTenant(t.Context(), evt.TenantID, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM sqs_test_effects`).Scan(&effects).Error
	}))
	require.EqualValues(t, 1, effects)
}

func TestSQSConsumerRollsBackClaimAndEffectAndKeepsOtherRecords(t *testing.T) {
	db := sqsDatabase(t)
	failingID := uuid.NewString()
	fail := true
	consumer := events.Consumer{Name: "test-completed", Subject: sqsSubject,
		Handle: func(ctx context.Context, tx *gorm.DB, evt events.Event) error {
			if err := tx.Exec(`INSERT INTO sqs_test_effects(tenant_id,event_id) VALUES(?,?)`, evt.TenantID, evt.ID).Error; err != nil {
				return err
			}
			if evt.ID == failingID && fail {
				return errors.New("synthetic failed effect")
			}
			return nil
		},
	}
	handler, err := events.NewSQSHandler(db, consumer, sqsQueueARN)
	require.NoError(t, err)
	evt := events.Event{ID: failingID, Type: "Completed", Version: 1, TenantID: uuid.NewString(), OccurredAt: time.Now().UTC(), Data: json.RawMessage(`{}`)}
	failed := sqsRecord(t, evt)
	evt.ID = uuid.NewString()
	other := sqsRecord(t, evt)
	result, err := handler(t.Context(), awsEvents.SQSEvent{Records: []awsEvents.SQSMessage{failed, other}})
	require.NoError(t, err)
	require.Equal(t, []awsEvents.SQSBatchItemFailure{{ItemIdentifier: failed.MessageId}}, result.BatchItemFailures)
	var effects, claims int64
	check := func() {
		require.NoError(t, db.WithAllTenants(t.Context(), func(tx *gorm.DB) error {
			if err := tx.Raw(`SELECT count(*) FROM sqs_test_effects`).Scan(&effects).Error; err != nil {
				return err
			}
			return tx.Raw(`SELECT count(*) FROM processed_events WHERE consumer=?`, consumer.Name).Scan(&claims).Error
		}))
	}
	check()
	require.EqualValues(t, 1, effects)
	require.EqualValues(t, 1, claims)
	fail = false
	result, err = handler(t.Context(), awsEvents.SQSEvent{Records: []awsEvents.SQSMessage{failed}})
	require.NoError(t, err)
	require.Empty(t, result.BatchItemFailures)
	check()
	require.EqualValues(t, 2, effects)
	require.EqualValues(t, 2, claims)
}

func TestSQSConsumerRefusesForeignSourcesAndMalformedWorkBeforeEffects(t *testing.T) {
	db := sqsDatabase(t)
	calls := 0
	consumer := events.Consumer{Name: "test-completed", Subject: sqsSubject,
		Handle: func(context.Context, *gorm.DB, events.Event) error { calls++; return nil },
	}
	handler, err := events.NewSQSHandler(db, consumer, sqsQueueARN)
	require.NoError(t, err)
	evt := events.Event{ID: uuid.NewString(), Type: "Completed", Version: 1, TenantID: uuid.NewString(), OccurredAt: time.Now().UTC(), Data: json.RawMessage(`{}`)}
	for name, mutate := range map[string]func(*awsEvents.SQSMessage){
		"foreign queue":            func(r *awsEvents.SQSMessage) { r.EventSourceARN += "-foreign" },
		"foreign region":           func(r *awsEvents.SQSMessage) { r.AWSRegion = "us-east-1" },
		"wrong source":             func(r *awsEvents.SQSMessage) { r.EventSource = "aws:sns" },
		"missing message identity": func(r *awsEvents.SQSMessage) { r.MessageId = "" },
		"wrong subject": func(r *awsEvents.SQSMessage) {
			r.MessageAttributes["subject"] = awsEvents.SQSMessageAttribute{DataType: "String", StringValue: pointer("helivanta.in.other.completed.v1")}
		},
		"missing subject":  func(r *awsEvents.SQSMessage) { delete(r.MessageAttributes, "subject") },
		"poison JSON":      func(r *awsEvents.SQSMessage) { r.Body = `TEST-private-invalid` },
		"oversized":        func(r *awsEvents.SQSMessage) { r.Body = string(make([]byte, (256<<10)+1)) },
		"missing envelope": func(r *awsEvents.SQSMessage) { r.Body = `{}` },
		"wrong version":    func(r *awsEvents.SQSMessage) { evt := evt; evt.Version = 2; *r = sqsRecord(t, evt) },
		"invalid tenant": func(r *awsEvents.SQSMessage) {
			evt := evt
			evt.TenantID = "foreign-private-value"
			*r = sqsRecord(t, evt)
		},
		"undeclared destination": func(r *awsEvents.SQSMessage) {
			evt := evt
			evt.DestinationTenantID = uuid.NewString()
			*r = sqsRecord(t, evt)
		},
	} {
		t.Run(name, func(t *testing.T) {
			record := sqsRecord(t, evt)
			mutate(&record)
			result, err := handler(t.Context(), awsEvents.SQSEvent{Records: []awsEvents.SQSMessage{record}})
			require.True(t, err != nil || len(result.BatchItemFailures) == 1)
			require.Zero(t, calls)
		})
	}
}

func TestSQSDirectedConsumerUsesOnlyDeclaredDestinationScope(t *testing.T) {
	db := sqsDatabase(t)
	origin, destination := uuid.NewString(), uuid.NewString()
	consumer := events.Consumer{Name: "test-completed", Subject: sqsSubject,
		Handle: func(ctx context.Context, tx *gorm.DB, evt events.Event) error {
			require.Equal(t, origin, evt.TenantID)
			return tx.Exec(`INSERT INTO sqs_test_effects(tenant_id,event_id) VALUES(?,?)`, destination, evt.ID).Error
		},
	}
	handler, err := events.NewSQSHandler(db, consumer, sqsQueueARN, sqsSubject)
	require.NoError(t, err)
	evt := events.Event{ID: uuid.NewString(), Type: "Completed", Version: 1, TenantID: origin, DestinationTenantID: destination, OccurredAt: time.Now().UTC(), Data: json.RawMessage(`{}`)}
	result, err := handler(t.Context(), awsEvents.SQSEvent{Records: []awsEvents.SQSMessage{sqsRecord(t, evt)}})
	require.NoError(t, err)
	require.Empty(t, result.BatchItemFailures)
	for tenant, want := range map[string]int64{origin: 0, destination: 1} {
		var count int64
		require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error { return tx.Raw(`SELECT count(*) FROM sqs_test_effects`).Scan(&count).Error }))
		require.Equal(t, want, count)
	}
}
