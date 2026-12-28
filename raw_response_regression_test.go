package stripe

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

type rawResponseCloseTracker struct {
	io.ReadCloser
	count *atomic.Int32
}

func (r *rawResponseCloseTracker) Close() error {
	r.count.Add(1)
	return r.ReadCloser.Close()
}

type rawResponseTrackingTransport struct {
	transport http.RoundTripper
	count     *atomic.Int32
}

func (t rawResponseTrackingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := t.transport.RoundTrip(r)
	if err == nil {
		res.Body = &rawResponseCloseTracker{ReadCloser: res.Body, count: t.count}
	}
	return res, err
}

func TestRawRequestResponseBodyLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name         string
		failures     int
		maxRetries   int64
		wantAttempts int
		wantErr      bool
	}{
		{"complete_response", 0, 2, 1, false},
		{"truncated_then_complete", 1, 2, 2, false},
		{"retry_budget_exhausted", 3, 2, 3, true},
		{"retries_disabled", 1, 0, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var keys, bodies []string
			var closes atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestBody, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				keys = append(keys, r.Header.Get("Idempotency-Key"))
				bodies = append(bodies, string(requestBody))
				attempt := len(keys)
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if attempt <= tc.failures {
					w.Header().Set("Content-Length", "100")
					_, _ = io.WriteString(w, `{"id":`)
					return
				}
				_, _ = io.WriteString(w, `{"id":"ch_test","object":"charge"}`)
			}))
			defer server.Close()
			transport := http.DefaultTransport.(*http.Transport).Clone()
			defer transport.CloseIdleConnections()
			backend := GetBackendWithConfig(APIBackend, &BackendConfig{
				URL: String(server.URL), MaxNetworkRetries: Int64(tc.maxRetries),
				HTTPClient:    &http.Client{Transport: rawResponseTrackingTransport{transport, &closes}},
				LeveledLogger: nullLeveledLogger,
			}).(*BackendImplementation)
			backend.SetNetworkRetriesSleep(false)
			response, err := backend.RawRequest(http.MethodPost, "/v1/charges", "sk_test_fake", "amount=100&currency=usd", nil)
			mu.Lock()
			defer mu.Unlock()
			t.Logf("attempts=%d closes=%d err=%v", len(keys), closes.Load(), err)
			if len(keys) != tc.wantAttempts {
				t.Errorf("attempts=%d want=%d", len(keys), tc.wantAttempts)
			}
			if closes.Load() != int32(len(keys)) {
				t.Errorf("closed %d of %d response bodies", closes.Load(), len(keys))
			}
			if tc.wantErr {
				if !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Errorf("expected unexpected EOF, got %v", err)
				}
			} else if err != nil || response == nil || string(response.RawJSON) != `{"id":"ch_test","object":"charge"}` {
				t.Errorf("expected complete response, got %v %v", response, err)
			}
			for i, k := range keys {
				if k == "" || k != keys[0] || bodies[i] != "amount=100&currency=usd" {
					t.Errorf("attempt %d changed idempotency key or request body", i+1)
				}
			}
		})
	}
}
