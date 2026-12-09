package release

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

//go:embed database_schema.sql
var databaseSchema string

var ErrPolicyConflict = errors.New("release policy command or version conflict")
var ErrInvalidPolicy = errors.New("invalid release policy command")

type DatabasePolicy struct {
	Values map[string]bool `json:"values"`
	Pilot  *PilotConfig    `json:"pilot,omitempty"`
}

type PolicyChange struct {
	CommandID       uuid.UUID
	ExpectedVersion int64
	Actor           string
	Reason          string
	Policy          DatabasePolicy
}

type databaseSource struct {
	db          *tenantdb.DB
	environment string
	refresh     chan struct{}
}

// DatabaseMigrations owns only product-wide release configuration and its immutable operator journal.
func DatabaseMigrations() []tenantdb.Migration {
	return []tenantdb.Migration{{ID: "0001_release_database_policy", SQL: databaseSchema}}
}

// DatabaseSchemaSHA256 binds the separate release-metadata schema approval to its immutable SQL.
func DatabaseSchemaSHA256() string {
	digest := sha256.Sum256([]byte(databaseSchema))
	return hex.EncodeToString(digest[:])
}

func validEnvironment(environment string) bool {
	return environment == "development" || environment == "production"
}

// FromDatabase selects a product/environment policy without a provider credential or network SDK.
func FromDatabase(db *tenantdb.DB, environment string) (*Service, error) {
	if db == nil || !validEnvironment(environment) {
		return nil, ErrInvalidPolicy
	}
	return &Service{database: &databaseSource{db: db, environment: environment, refresh: make(chan struct{}, 1)}, now: time.Now}, nil
}

func (s *Service) ensureDatabaseSnapshot(ctx context.Context) {
	fresh := func() bool {
		current := s.current.Load()
		return current != nil && !s.now().Before(current.loadedAt) && s.now().Before(current.loadedAt.Add(RefreshInterval))
	}
	if fresh() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	select {
	case s.database.refresh <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-s.database.refresh }()
	if !fresh() {
		if err := s.Refresh(ctx); err != nil {
			return
		}
	}
}

// DecodeDatabasePolicy rejects ambiguous or unrecognized policy documents before storage or evaluation.
func DecodeDatabasePolicy(raw []byte) (DatabasePolicy, error) {
	var policy DatabasePolicy
	if len(raw) > maxPayloadBytes || !unambiguousJSON(raw) {
		return policy, ErrInvalidPolicy
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&policy) != nil || policy.Values == nil || len(policy.Values) > 100 {
		return policy, ErrInvalidPolicy
	}
	if decoder.Decode(new(any)) != io.EOF {
		return policy, ErrInvalidPolicy
	}
	var envelope struct {
		Values map[string]json.RawMessage `json:"values"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return policy, ErrInvalidPolicy
	}
	for _, value := range envelope.Values {
		if !jsonBoolean(value) {
			return policy, ErrInvalidPolicy
		}
	}
	return policy, nil
}

func validateDatabasePolicy(policy DatabasePolicy, now time.Time, operator bool) error {
	known := make(map[string]Definition, len(definitions))
	for _, definition := range definitions {
		known[definition.Key] = definition
	}
	if policy.Values == nil || len(policy.Values) > 100 {
		return ErrInvalidPolicy
	}
	for key, value := range policy.Values {
		definition, exists := known[key]
		if !exists {
			if operator || value || !futureFlagKey.MatchString(flagPrefix+key) {
				return ErrInvalidPolicy
			}
			continue
		}
		if operator && value && !definition.Eligible && !definition.PilotEligible {
			return ErrInvalidPolicy
		}
	}
	_, err := copyPilot(policy.Pilot, now)
	if err != nil {
		return ErrInvalidPolicy
	}
	return nil
}

func (s *Service) refreshDatabase(ctx context.Context) error {
	raw, version, err := s.database.db.ReadReleasePolicy(ctx, s.database.environment)
	if err != nil || version < 1 {
		return ErrUnavailable
	}
	policy, err := DecodeDatabasePolicy(raw)
	now := s.now().UTC()
	if err != nil || validateDatabasePolicy(policy, now, false) != nil || ctx.Err() != nil {
		return ErrUnavailable
	}
	digest := sha256.Sum256(raw)
	next := &providerSnapshot{loadedAt: now, databasePolicy: &policy, databaseVersion: version, databaseDigest: digest}
	for {
		old := s.current.Load()
		if old != nil && (version < old.databaseVersion || version == old.databaseVersion && digest != old.databaseDigest || now.Before(old.loadedAt)) {
			return ErrUnavailable
		}
		if s.current.CompareAndSwap(old, next) {
			return nil
		}
	}
}

func operatorText(value string, max int) bool {
	return len(value) > 0 && len(value) <= max && strings.TrimSpace(value) == value && utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl)
}

// ChangeDatabasePolicy requires the operator's owner transaction; the application role cannot mutate either table.
func ChangeDatabasePolicy(ctx context.Context, tx *gorm.DB, environment string, change PolicyChange) (int64, error) {
	if tx == nil || tx.Statement == nil || !validEnvironment(environment) || change.CommandID.Version() != 7 || change.CommandID.Variant() != uuid.RFC4122 || change.ExpectedVersion < 1 || !operatorText(change.Actor, 200) || !operatorText(change.Reason, 500) {
		return 0, ErrInvalidPolicy
	}
	if _, transaction := tx.Statement.ConnPool.(gorm.TxCommitter); !transaction {
		return 0, ErrInvalidPolicy
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx = tx.WithContext(ctx)
	var now time.Time
	if tx.Raw(`SELECT clock_timestamp()`).Scan(&now).Error != nil || validateDatabasePolicy(change.Policy, now, true) != nil {
		return 0, ErrInvalidPolicy
	}
	document, err := json.Marshal(change.Policy)
	if err != nil || len(document) > maxPayloadBytes {
		return 0, ErrInvalidPolicy
	}
	var state struct {
		Version  int64
		Document json.RawMessage
	}
	result := tx.Raw(`SELECT version,document FROM public.release_policy_state WHERE environment=? FOR UPDATE`, environment).Scan(&state)
	if result.Error != nil || result.RowsAffected != 1 {
		return 0, ErrUnavailable
	}
	var receipt struct {
		Version int64
		Matches bool
	}
	result = tx.Raw(`SELECT version,(expected_version=? AND actor=? AND reason=? AND after_document=?::jsonb) AS matches FROM public.release_policy_changes WHERE environment=? AND command_id=?`, change.ExpectedVersion, change.Actor, change.Reason, string(document), environment, change.CommandID).Scan(&receipt)
	if result.Error != nil {
		return 0, ErrUnavailable
	}
	if result.RowsAffected == 1 {
		if !receipt.Matches {
			return 0, ErrPolicyConflict
		}
		return receipt.Version, nil
	}
	if state.Version != change.ExpectedVersion {
		return 0, ErrPolicyConflict
	}
	result = tx.Exec(`INSERT INTO public.release_policy_changes(environment,command_id,expected_version,version,actor,reason,before_document,after_document) VALUES(?,?,?,?,?,?,?::jsonb,?::jsonb)`, environment, change.CommandID, state.Version, state.Version+1, change.Actor, change.Reason, string(state.Document), string(document))
	if result.Error != nil || result.RowsAffected != 1 {
		return 0, ErrUnavailable
	}
	result = tx.Exec(`UPDATE public.release_policy_state SET version=?,document=?::jsonb,command_id=? WHERE environment=? AND version=?`, state.Version+1, string(document), change.CommandID, environment, state.Version)
	if result.Error != nil || result.RowsAffected != 1 {
		return 0, ErrUnavailable
	}
	return state.Version + 1, nil
}
