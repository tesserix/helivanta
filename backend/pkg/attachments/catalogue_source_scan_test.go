package attachments_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/storage"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/attachments"
	"google.golang.org/api/option"
)

func TestCatalogueSourcePromotionRequiresOwnerPolicyAndCleanPinnedScan(t *testing.T) {
	for _, tc := range []struct {
		name, reply, mime                                  string
		reject, missing, oversize, licence, legacy, mutate bool
	}{
		{name: "clean CSV", reply: "stream: OK\x00", mime: "text/csv"},
		{name: "owner validator mutates bytes", reply: "stream: OK\x00", mime: "text/csv", mutate: true},
		{name: "owner validation rejects", reply: "stream: OK\x00", mime: "text/csv", reject: true},
		{name: "malware", reply: "stream: Eicar-Test-Signature FOUND\x00", mime: "text/csv"},
		{name: "incomplete verdict", reply: "stream: OK", mime: "text/csv"},
		{name: "policy absent", reply: "stream: OK\x00", mime: "text/csv", missing: true},
		{name: "unsupported declared type", reply: "stream: OK\x00", mime: "image/png"},
		{name: "source byte bound", reply: "stream: OK\x00", mime: "text/csv", oversize: true},
		{name: "licence cannot use source policy", reply: "stream: OK\x00", mime: "text/csv", licence: true},
		{name: "source cannot use default image policy", reply: "stream: OK\x00", mime: "image/png", legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := fileScope()
			scope.OwnerKind, scope.HospitalID, scope.RecordKind = "pharmacy_outlet", uuid.Nil, "catalogue_import"
			if tc.licence {
				scope.RecordKind = "licence"
			}
			key, err := attachments.ObjectKey(scope)
			require.NoError(t, err)
			data := []byte("Code,Label\nTEST-1,TEST catalogue source\n")
			if tc.oversize {
				data = make([]byte, 5*1024*1024+1)
			}
			if tc.legacy {
				data = syntheticPNG(t)
			}
			sum := sha256.Sum256(data)
			hash := hex.EncodeToString(sum[:])
			var copies atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				bucket, generation := "helivanta-test-quarantine", "12345"
				if strings.Contains(r.URL.Path, "helivanta-test-released") {
					bucket, generation = "helivanta-test-released", "45678"
				}
				metadata := map[string]string{"source_generation": "12345", "sha256": hash}
				attrs := map[string]any{"name": key, "bucket": bucket, "generation": generation, "size": strconv.Itoa(len(data)), "crc32c": strings.TrimPrefix(crcHeader(string(data)), "crc32c="), "contentType": "text/csv", "metadata": metadata}
				if r.Method == http.MethodPost {
					copies.Add(1)
					require.Contains(t, r.URL.Path, "rewriteTo")
					require.Equal(t, "12345", r.URL.Query().Get("ifSourceGenerationMatch"))
					require.Equal(t, "0", r.URL.Query().Get("ifGenerationMatch"))
					var request struct {
						ContentType  string `json:"contentType"`
						CacheControl string `json:"cacheControl"`
					}
					require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
					require.Equal(t, "text/csv", request.ContentType)
					require.Equal(t, "private, no-store", request.CacheControl)
					_ = json.NewEncoder(w).Encode(map[string]any{"done": true, "totalBytesRewritten": strconv.Itoa(len(data)), "objectSize": strconv.Itoa(len(data)), "resource": attrs})
					return
				}
				require.Equal(t, http.MethodGet, r.Method)
				if r.URL.Query().Get("alt") == "media" {
					w.Header().Set("Content-Length", strconv.Itoa(len(data)))
					w.Header().Set("X-Goog-Generation", generation)
					w.Header().Set("X-Goog-Hash", crcHeader(string(data)))
					_, _ = w.Write(data)
					return
				}
				_ = json.NewEncoder(w).Encode(attrs)
			}))
			t.Cleanup(server.Close)
			client, err := storage.NewClient(t.Context(), option.WithEndpoint(server.URL+"/storage/v1/"), option.WithHTTPClient(server.Client()), option.WithoutAuthentication(), storage.WithJSONReads())
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, client.Close()) })
			store, err := attachments.NewGCS(client, "helivanta-test-quarantine", "helivanta-test-released")
			require.NoError(t, err)
			scanner, err := attachments.NewClamAV(testinfra.ClamAVProtocol(t, tc.reply), time.Second, attachments.MaxFileBytes)
			require.NoError(t, err)
			var policy func([]byte, string) error
			if !tc.missing {
				policy = func(content []byte, declared string) error {
					require.Equal(t, data, content)
					require.Equal(t, "text/csv", declared)
					if tc.mutate {
						content[0] = '='
					}
					if tc.reject {
						return errors.New("PRIVATE validation concern")
					}
					return nil
				}
			}
			var scan *attachments.VerifiedScan
			if tc.legacy {
				scan, err = store.ScanQuarantine(t.Context(), scope, 12345, tc.mime, scanner)
			} else {
				scan, err = store.ScanCatalogueSourceQuarantine(t.Context(), scope, 12345, tc.mime, scanner, policy)
			}
			if tc.name != "clean CSV" {
				want := attachments.ErrUnsupportedContent
				if tc.name == "malware" {
					want = attachments.ErrInfected
				}
				if tc.name == "incomplete verdict" {
					want = attachments.ErrScannerUnavailable
				}
				require.ErrorIs(t, err, want)
				require.NotContains(t, err.Error(), "PRIVATE")
				require.Nil(t, scan)
				require.Zero(t, copies.Load())
				return
			}
			require.NoError(t, err)
			require.True(t, scan.Matches(12345, int64(len(data)), hash))
			release, err := store.Promote(t.Context(), scan)
			require.NoError(t, err)
			require.Equal(t, "text/csv", release.ContentType)
			require.EqualValues(t, 12345, release.SourceGeneration)
			require.EqualValues(t, 45678, release.Object.Generation)
			require.Equal(t, hash, release.Object.SHA256)
			require.Equal(t, "1.5.1", release.Scanner.EngineVersion)
			require.EqualValues(t, 1, copies.Load())
		})
	}
}
