package storage

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go/logging"
	"github.com/stretchr/testify/require"
)

func newS3TestClient(t testing.TB, handler http.Handler) *S3Storage {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := s3.NewFromConfig(aws.Config{
		Region: "us-east-1", Credentials: aws.AnonymousCredentials{},
		HTTPClient: server.Client(), RetryMaxAttempts: 1, Logger: logging.Nop{},
	}, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(server.URL)
		o.UsePathStyle = true
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	return &S3Storage{svc: client, bucket: "pastes"}
}

func TestS3StorageGet(t *testing.T) {
	for _, tc := range []struct {
		name, expiry     string
		status           int
		wantErr, missing bool
		deletes          int
	}{
		{name: "permanent", status: 200},
		{name: "unexpired", expiry: strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10), status: 200},
		{name: "expired", expiry: "1", status: 200, wantErr: true, missing: true, deletes: 1},
		{name: "invalid metadata", expiry: "invalid", status: 200, wantErr: true},
		{name: "missing", status: 404, wantErr: true, missing: true},
		{name: "missing without XML", status: 404, wantErr: true, missing: true},
		{name: "upstream error", status: 500, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var reads, deletes atomic.Int32
			store := newS3TestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					deletes.Add(1)
					w.WriteHeader(http.StatusNoContent)
					return
				}
				reads.Add(1)
				if tc.expiry != "" {
					w.Header().Set("X-Amz-Meta-Expires-At", tc.expiry)
				}
				w.WriteHeader(tc.status)
				if tc.status == 404 && tc.name != "missing without XML" {
					io.WriteString(w, "<Error><Code>NoSuchKey</Code></Error>")
					return
				}
				if r.Method == http.MethodGet {
					io.WriteString(w, "content")
				}
			}))
			value, err := store.Get("key", false)
			if tc.wantErr {
				require.Error(t, err)
				require.Empty(t, value)
			} else {
				require.NoError(t, err)
				require.Equal(t, "content", value)
			}
			if tc.missing {
				require.ErrorIs(t, err, ErrNotFound)
			}
			require.EqualValues(t, 1, reads.Load(), "GET already carries object metadata")
			require.EqualValues(t, tc.deletes, deletes.Load())
		})
	}
}

func BenchmarkS3StorageGet(b *testing.B) {
	for _, size := range []int{1024, 64 << 10, 4 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			payload := strings.Repeat("x", size)
			var requests atomic.Int64
			store := newS3TestClient(b, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
				if r.Method == http.MethodGet {
					io.WriteString(w, payload)
				}
			}))
			b.ReportAllocs()
			b.SetBytes(int64(size))
			for b.Loop() {
				value, err := store.Get("key", false)
				if err != nil {
					b.Fatal(err)
				}
				if len(value) != size {
					b.Fatalf("length = %d, want %d", len(value), size)
				}
			}
			b.ReportMetric(float64(requests.Load())/float64(b.N), "requests/op")
		})
	}
}
