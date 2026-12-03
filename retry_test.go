package buildkite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// newRetryTestClient is like newMockServerAndClient but stubs the retry backoff
// sleep to a no-op so retry tests run instantly. Use it for all retry tests
// except TestDo_ContextCancelledDuringRetryWait, which needs a real sleep.
func newRetryTestClient(t *testing.T) (*mockServer, *Client, func()) {
	t.Helper()
	ms, client, teardown := newMockServerAndClient(t)
	client.sleepFunc = func(time.Duration) {}
	return ms, client, teardown
}

// TestDo_POST_IsRetriedOn429 verifies that POST requests are retried on 429.
// The old Do() only retried GET requests; this confirms all methods are retried.
// Intentionally omits RateLimit-Reset to exercise the exponential fallback path.
func TestDo_POST_IsRetriedOn429(t *testing.T) {
	callCount := 0

	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	req, err := client.NewRequest(context.Background(), http.MethodPost, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	_, err = client.Do(req, nil)
	if err != nil {
		t.Errorf("expected POST to be retried after 429, got error: %v", err)
	}
	if callCount != 2 {
		t.Errorf("expected 2 server calls (initial + 1 retry), got %d", callCount)
	}
}

// TestWithMaxRetries_Negative verifies that WithMaxRetries rejects negative values.
func TestWithMaxRetries_Negative(t *testing.T) {
	_, client, teardown := newMockServerAndClient(t)
	defer teardown()

	if err := WithMaxRetries(-1)(client); err == nil {
		t.Error("expected error for negative maxRetries, got nil")
	}
}

// TestWithRateLimitNotify_NilClears verifies that passing nil to WithRateLimitNotify
// clears any previously registered callback and does not panic on a retried request.
func TestWithRateLimitNotify_NilClears(t *testing.T) {
	callCount := 0

	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.Header().Set("RateLimit-Reset", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	// Register a callback, then clear it with nil.
	if err := WithRateLimitNotify(func(_ int, _ time.Duration) {
		t.Error("notify should not fire after being cleared with nil")
	})(client); err != nil {
		t.Fatalf("WithRateLimitNotify: %v", err)
	}
	if err := WithRateLimitNotify(nil)(client); err != nil {
		t.Fatalf("WithRateLimitNotify(nil): %v", err)
	}

	req, err := client.NewRequest(context.Background(), http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	// Should retry and succeed without panicking.
	if _, err = client.Do(req, nil); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestWithMaxRetries_Zero verifies that WithMaxRetries(0) disables retries entirely
// and that the notify callback still fires once (attempt=1) even though no retry follows.
func TestWithMaxRetries_Zero(t *testing.T) {
	callCount := 0
	var notifyAttempts []int

	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("RateLimit-Reset", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	if err := WithMaxRetries(0)(client); err != nil {
		t.Fatalf("WithMaxRetries(0): %v", err)
	}
	if err := WithRateLimitNotify(func(attempt int, _ time.Duration) {
		notifyAttempts = append(notifyAttempts, attempt)
	})(client); err != nil {
		t.Fatalf("WithRateLimitNotify: %v", err)
	}

	req, err := client.NewRequest(context.Background(), http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	_, _ = client.Do(req, nil)

	if callCount != 1 {
		t.Errorf("expected exactly 1 HTTP call (no retries when maxRetries=0), got %d", callCount)
	}
	if len(notifyAttempts) != 1 || notifyAttempts[0] != 1 {
		t.Errorf("expected notify called once with attempt=1, got %v", notifyAttempts)
	}
}

// TestWithMaxRetries_LimitsRetries verifies the client stops retrying after the configured limit.
func TestWithMaxRetries_LimitsRetries(t *testing.T) {
	callCount := 0

	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("RateLimit-Reset", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	if err := WithMaxRetries(2)(client); err != nil {
		t.Fatalf("WithMaxRetries(2): %v", err)
	}

	req, err := client.NewRequest(context.Background(), http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	_, err = client.Do(req, nil)
	if err == nil {
		t.Fatal("expected error after exhausting retries, got nil")
	}
	// 1 initial + 2 retries = 3 total
	if callCount != 3 {
		t.Errorf("expected 3 server calls (1 initial + 2 retries), got %d", callCount)
	}
}

// TestDo_POST_BodyIntactOnRetry verifies the request body is fully replayed on each retry.
func TestDo_POST_BodyIntactOnRetry(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}

	callCount := 0
	var receivedBodies []string

	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		body, _ := io.ReadAll(r.Body)
		receivedBodies = append(receivedBodies, string(body))
		if callCount == 1 {
			w.Header().Set("RateLimit-Reset", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	req, err := client.NewRequest(context.Background(), http.MethodPost, "/test", payload{Name: "my-pipeline"})
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	_, err = client.Do(req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 server calls, got %d", callCount)
	}
	for i, body := range receivedBodies {
		if body == "" {
			t.Errorf("call %d received empty body — request body was not replayed on retry", i+1)
		}
		if receivedBodies[0] != body {
			t.Errorf("call %d body %q differs from call 1 body %q", i+1, body, receivedBodies[0])
		}
	}
}

// TestDo_GetBodyError verifies that if GetBody returns an error on a retry attempt,
// the client stops immediately and surfaces that error rather than panicking or retrying.
func TestDo_GetBodyError(t *testing.T) {
	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("RateLimit-Reset", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	req, err := client.NewRequest(context.Background(), http.MethodPost, "/test", strings.NewReader("body"))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	// Override GetBody to fail on the second call (i.e. the first retry).
	calls := 0
	req.GetBody = func() (io.ReadCloser, error) {
		calls++
		if calls > 1 {
			return nil, errors.New("simulated GetBody failure")
		}
		return io.NopCloser(strings.NewReader("body")), nil
	}

	_, err = client.Do(req, nil)
	if err == nil {
		t.Fatal("expected error from GetBody failure, got nil")
	}
	if !strings.Contains(err.Error(), "rewinding request body for retry") {
		t.Errorf("expected rewind error, got: %v", err)
	}
}

// TestDo_ContextCancelledDuringRetryWait verifies a cancelled context interrupts
// the retry sleep promptly.
func TestDo_ContextCancelledDuringRetryWait(t *testing.T) {
	ms, client, teardown := newMockServerAndClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("RateLimit-Reset", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	req, err := client.NewRequest(ctx, http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	start := time.Now()
	_, err = client.Do(req, nil)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected error after context cancellation, got nil")
	}
	if elapsed > 2*time.Second {
		t.Errorf("expected prompt return on context cancel, took %v", elapsed)
	}
}

// TestDo_ExhaustedRetries_ReturnsFinal429AsErrorResponse verifies the final 429
// flows through as a proper *ErrorResponse, not a generic string error.
func TestDo_ExhaustedRetries_ReturnsFinal429AsErrorResponse(t *testing.T) {
	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	const body = `{"message":"rate limit exceeded","scope":"rest_user","reset":30}`
	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("RateLimit-Reset", "0")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprint(w, body)
	})

	if err := WithMaxRetries(1)(client); err != nil {
		t.Fatalf("WithMaxRetries(1): %v", err)
	}

	req, err := client.NewRequest(context.Background(), http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	resp, err := client.Do(req, nil)
	if err == nil {
		t.Fatal("expected error after retry exhaustion, got nil")
	}
	errResp, ok := err.(*ErrorResponse)
	if !ok {
		t.Fatalf("expected *ErrorResponse, got %T: %v", err, err)
	}
	if errResp.Response.StatusCode != http.StatusTooManyRequests {
		t.Errorf("expected 429 status in ErrorResponse, got %d", errResp.Response.StatusCode)
	}
	if got := string(errResp.RawBody); got != body {
		t.Errorf("final 429 body = %q, want %q", got, body)
	}
	if resp == nil {
		t.Error("expected non-nil Response returned alongside error")
	}
}

func TestDo_RetriesOnRejectingScopeReset(t *testing.T) {
	for _, tt := range []struct {
		name    string
		method  string
		body    string
		headers map[string]string
		wantMin time.Duration
	}{
		{
			name:    "caller reset from body takes precedence over both headers",
			body:    `{"scope":"rest_user","reset":18}`,
			wantMin: 18500 * time.Millisecond,
		},
		{
			name:    "body reset is capped at 120 seconds before buffer and jitter",
			body:    `{"scope":"rest_user","reset":999}`,
			wantMin: 120*time.Second + 500*time.Millisecond,
		},
		{
			name:    "valid zero from body is not missing",
			body:    `{"scope":"rest_user","reset":0}`,
			headers: map[string]string{"RateLimit-Reset": "9"},
			wantMin: 500 * time.Millisecond,
		},
		{
			name:    "caller reset header when body reset is missing",
			body:    `{"scope":"rest_user"}`,
			wantMin: 30500 * time.Millisecond,
		},
		{
			name:    "organization reset even when caller reset is longer",
			body:    `{"scope":"rest"}`,
			headers: map[string]string{"RateLimit-Reset": "7"},
			wantMin: 7500 * time.Millisecond,
		},
		{
			name: "deep builds reset header when body reset is invalid",
			body: `{"scope":"rest_deep_builds_list","reset":"invalid"}`,
			headers: map[string]string{
				"RateLimit-DeepBuildsList-Scope": "rest_deep_builds_list",
				"RateLimit-DeepBuildsList-Reset": "12",
			},
			wantMin: 12500 * time.Millisecond,
		},
		{
			name: "bounded backoff when matching reset is invalid even with Retry-After",
			body: `{"scope":"rest_user","reset":null}`,
			headers: map[string]string{
				"RateLimit-User-Reset": "-1",
				"Retry-After":          "5",
			},
			wantMin: time.Second,
		},
		{
			name:    "bounded backoff instead of another bucket's reset",
			body:    `{"scope":"rest_deep_builds_list"}`,
			headers: map[string]string{"RateLimit-Reset": "7"},
			wantMin: time.Second,
		},
		{
			name:    "unscoped JSON without warnings uses the base reset",
			body:    `{"message":"rate limit exceeded"}`,
			headers: map[string]string{"RateLimit-Reset": "7"},
			wantMin: 7500 * time.Millisecond,
		},
		{
			name:   "bodyless HEAD uses the longest warned reset, not an unwarned reset",
			method: http.MethodHead,
			headers: map[string]string{
				"RateLimit-User-Warning":         "limit exceeded",
				"RateLimit-JobLogChunks-Warning": "limit exceeded",
				"RateLimit-JobLogChunks-Reset":   "45",
				"RateLimit-DeepBuildsList-Reset": "60",
			},
			wantMin: 45500 * time.Millisecond,
		},
		{
			name:   "bodyless HEAD with unusable warned reset ignores the base reset",
			method: http.MethodHead,
			headers: map[string]string{
				"RateLimit-Reset":        "7",
				"RateLimit-User-Warning": "limit exceeded",
				"RateLimit-User-Reset":   "invalid",
			},
			wantMin: time.Second,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ms, client, teardown := newRetryTestClient(t)
			defer teardown()
			var waits []time.Duration
			client.sleepFunc = func(delay time.Duration) { waits = append(waits, delay) }
			if err := WithMaxRetries(1)(client); err != nil {
				t.Fatal(err)
			}
			calls := 0
			ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
				calls++
				if calls > 1 {
					w.WriteHeader(http.StatusOK)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("RateLimit-Scope", "rest")
				w.Header().Set("RateLimit-Reset", "0")
				w.Header().Set("RateLimit-User-Scope", "rest_user")
				w.Header().Set("RateLimit-User-Reset", "30")
				for k, v := range tt.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = fmt.Fprint(w, tt.body)
			})

			method := tt.method
			if method == "" {
				method = http.MethodGet
			}
			req, err := client.NewRequest(context.Background(), method, "/test", nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.Do(req, nil); err != nil {
				t.Fatalf("expected successful retry: %v", err)
			}
			if wantMax := tt.wantMin + time.Second; len(waits) != 1 || waits[0] < tt.wantMin || waits[0] >= wantMax {
				t.Errorf("retry waits = %v, want one wait in [%v, %v)", waits, tt.wantMin, wantMax)
			}
		})
	}
}

// TestWithRateLimitNotify_AttemptNumbers verifies the callback fires on each retry
// with 1-based sequential attempt numbers.
func TestWithRateLimitNotify_AttemptNumbers(t *testing.T) {
	callCount := 0

	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount < 3 {
			w.Header().Set("RateLimit-Reset", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	var notifyAttempts []int
	if err := WithRateLimitNotify(func(attempt int, _ time.Duration) {
		notifyAttempts = append(notifyAttempts, attempt)
	})(client); err != nil {
		t.Fatalf("WithRateLimitNotify: %v", err)
	}

	req, err := client.NewRequest(context.Background(), http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	_, err = client.Do(req, nil)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if len(notifyAttempts) != 2 {
		t.Errorf("expected notify called twice (2 retries), got %d times", len(notifyAttempts))
	}
	for i, attempt := range notifyAttempts {
		if want := i + 1; attempt != want {
			t.Errorf("notifyAttempts[%d] = %d, want %d", i, attempt, want)
		}
	}
}

// TestWithRateLimitNotify_FiresOnExhaustedAttempt verifies the callback fires on
// the final exhausted 429, not just on attempts that result in a retry sleep.
func TestWithRateLimitNotify_FiresOnExhaustedAttempt(t *testing.T) {
	ms, client, teardown := newRetryTestClient(t)
	defer teardown()

	ms.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("RateLimit-Reset", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	if err := WithMaxRetries(2)(client); err != nil {
		t.Fatalf("WithMaxRetries(2): %v", err)
	}

	var notifyAttempts []int
	if err := WithRateLimitNotify(func(attempt int, _ time.Duration) {
		notifyAttempts = append(notifyAttempts, attempt)
	})(client); err != nil {
		t.Fatalf("WithRateLimitNotify: %v", err)
	}

	req, err := client.NewRequest(context.Background(), http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	_, _ = client.Do(req, nil)

	// 1 initial + 2 retries = 3 total 429s; notify must fire for all 3.
	if len(notifyAttempts) != 3 {
		t.Errorf("expected notify called 3 times (including exhausted attempt), got %d", len(notifyAttempts))
	}
	for i, attempt := range notifyAttempts {
		if want := i + 1; attempt != want {
			t.Errorf("notifyAttempts[%d] = %d, want %d", i, attempt, want)
		}
	}
}

// TestRetryDelay covers all branches of the retryDelay helper.
func TestRetryDelay(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		attempt int
		wantMin time.Duration
		wantMax time.Duration
	}{
		{
			name:    "RateLimit-Reset:0 gives 500ms buffer + jitter",
			headers: map[string]string{"RateLimit-Reset": "0"},
			attempt: 0,
			wantMin: 500 * time.Millisecond,
			wantMax: 1500 * time.Millisecond,
		},
		{
			name:    "RateLimit-Reset:5 gives 5.5s + jitter",
			headers: map[string]string{"RateLimit-Reset": "5"},
			attempt: 0,
			wantMin: 5500 * time.Millisecond,
			wantMax: 6500 * time.Millisecond,
		},
		{
			name:    "RateLimit-Reset > 120 is clamped to 120s",
			headers: map[string]string{"RateLimit-Reset": "999"},
			attempt: 0,
			wantMin: 120*time.Second + 500*time.Millisecond,
			wantMax: 120*time.Second + 1500*time.Millisecond,
		},
		{
			name:    "negative RateLimit-Reset falls back to exponential",
			headers: map[string]string{"RateLimit-Reset": "-1"},
			attempt: 0,
			wantMin: 1 * time.Second,
			wantMax: 2 * time.Second,
		},
		{
			name:    "Retry-After alone falls back to exponential (not a Buildkite header)",
			headers: map[string]string{"Retry-After": "0"},
			attempt: 0,
			wantMin: 1 * time.Second,
			wantMax: 2 * time.Second,
		},
		{
			name:    "exponential backoff at attempt 0 (no header)",
			headers: map[string]string{},
			attempt: 0,
			wantMin: 1 * time.Second,
			wantMax: 2 * time.Second,
		},
		{
			name:    "exponential backoff capped at 30s (attempt 10)",
			headers: map[string]string{},
			attempt: 10,
			wantMin: 30 * time.Second,
			wantMax: 31 * time.Second,
		},
		{
			name:    "no overflow at high attempt count (attempt 100)",
			headers: map[string]string{},
			attempt: 100,
			wantMin: 30 * time.Second,
			wantMax: 31 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{Header: make(http.Header)}
			for k, v := range tt.headers {
				resp.Header.Set(k, v)
			}
			got := retryDelay(resp, tt.attempt)
			if got < tt.wantMin || got >= tt.wantMax {
				t.Errorf("retryDelay() = %v, want in [%v, %v)", got, tt.wantMin, tt.wantMax)
			}
		})
	}
}
