package buildkite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestExchangeOIDCToken(t *testing.T) {
	t.Parallel()

	const wantAssertion = "header.payload.signature"
	wantToken := &OAuthToken{
		AccessToken: "bkwi_" + "exchanged",
		TokenType:   "Bearer",
		ExpiresIn:   1200,
		Scope:       "read_builds write_builds",
	}

	t.Run("omits optional fields and sends no Authorization header", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("Method = %q, want POST", r.Method)
			}
			if r.URL.Path != "/oauth/token" {
				t.Errorf("URL.Path = %q, want /oauth/token", r.URL.Path)
			}
			if auth := r.Header.Get("Authorization"); auth != "" {
				t.Errorf("Authorization = %q, want empty", auth)
			}
			if accept := r.Header.Get("Accept"); accept != "application/json" {
				t.Errorf("Accept = %q, want application/json", accept)
			}
			if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
				t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", ct)
			}
			if ua := r.Header.Get("User-Agent"); ua != DefaultUserAgent {
				t.Errorf("User-Agent = %q, want %q", ua, DefaultUserAgent)
			}

			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("io.ReadAll = %v", err)
			}
			gotForm, err := url.ParseQuery(string(body))
			if err != nil {
				t.Fatalf("url.ParseQuery = %v", err)
			}
			wantForm := url.Values{
				"grant_type":            {"client_credentials"},
				"client_id":             {"client-123"},
				"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
				"client_assertion":      {wantAssertion},
			}
			if diff := cmp.Diff(gotForm, wantForm); diff != "" {
				t.Errorf("form diff (-got +want):\n%s", diff)
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":1200,"scope":"read_builds write_builds"}`, wantToken.AccessToken)
		}))
		defer server.Close()

		got, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: wantAssertion,
			Endpoint:        server.URL + "/oauth/token",
		})
		if err != nil {
			t.Fatalf("ExchangeOIDCToken() error = %v", err)
		}
		if diff := cmp.Diff(got, wantToken); diff != "" {
			t.Errorf("token diff (-got +want):\n%s", diff)
		}
	})

	t.Run("sends scopes in caller order with custom lifetime, user agent, and HTTP client", func(t *testing.T) {
		t.Parallel()

		var customTransportUsed atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ua := r.Header.Get("User-Agent"); ua != "custom-agent/1.0" {
				t.Errorf("User-Agent = %q, want custom-agent/1.0", ua)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("io.ReadAll = %v", err)
			}
			gotForm, err := url.ParseQuery(string(body))
			if err != nil {
				t.Fatalf("url.ParseQuery = %v", err)
			}
			wantForm := url.Values{
				"grant_type":            {"client_credentials"},
				"client_id":             {"client-123"},
				"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
				"client_assertion":      {wantAssertion},
				"scope":                 {"write_builds read_builds read_organizations"},
				"expires_in":            {"600"},
			}
			if diff := cmp.Diff(gotForm, wantForm); diff != "" {
				t.Errorf("form diff (-got +want):\n%s", diff)
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":600,"scope":"write_builds read_builds read_organizations"}`, wantToken.AccessToken)
		}))
		defer server.Close()

		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				customTransportUsed.Store(true)
				return http.DefaultTransport.RoundTrip(req)
			}),
		}

		got, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: wantAssertion,
			Scopes:          []string{" write_builds ", "", "read_builds", "read_organizations"},
			ExpiresIn:       600,
			Endpoint:        server.URL + "/oauth/token",
			HTTPClient:      httpClient,
			UserAgent:       "custom-agent/1.0",
		})
		if err != nil {
			t.Fatalf("ExchangeOIDCToken() error = %v", err)
		}
		if !customTransportUsed.Load() {
			t.Error("expected custom HTTPClient transport to be used")
		}
		if got.ExpiresIn != 600 {
			t.Errorf("ExpiresIn = %d, want 600", got.ExpiresIn)
		}
	})

	t.Run("rejects invalid request fields before making HTTP calls", func(t *testing.T) {
		t.Parallel()

		if _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientAssertion: wantAssertion,
		}); err == nil || !strings.Contains(err.Error(), "client_id") {
			t.Errorf("empty client_id error = %v, want client_id error", err)
		}

		if _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID: "client-123",
		}); err == nil || !strings.Contains(err.Error(), "client_assertion") {
			t.Errorf("empty client_assertion error = %v, want client_assertion error", err)
		}

		if _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: wantAssertion,
			ExpiresIn:       -1,
		}); err == nil || !strings.Contains(err.Error(), "expires_in") {
			t.Errorf("negative expires_in error = %v, want expires_in error", err)
		}

		if _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: wantAssertion,
			Endpoint:        "ftp://buildkite.com/oauth/token",
		}); err == nil || !strings.Contains(err.Error(), "invalid OAuth endpoint") {
			t.Errorf("ftp endpoint error = %v, want invalid OAuth endpoint error", err)
		}

		if _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: wantAssertion,
			Endpoint:        "http://:8080/oauth/token",
		}); err == nil || !strings.Contains(err.Error(), "invalid OAuth endpoint") {
			t.Errorf("empty hostname error = %v, want invalid OAuth endpoint error", err)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestExchangeOIDCTokenErrors(t *testing.T) {
	t.Parallel()

	t.Run("prefers error_description and omits extra JSON fields", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"error":"invalid_client","error_description":"Token audience does not match","message":"fallback","access_token":"bkwi_secret_must_stay_hidden"}`)
		}))
		defer server.Close()

		_, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        server.URL + "/oauth/token",
		})
		if err == nil {
			t.Fatal("ExchangeOIDCToken() error = nil, want non-nil")
		}

		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) {
			t.Fatalf("err = %T, want *OAuthError", err)
		}
		if oauthErr.StatusCode != http.StatusUnauthorized {
			t.Errorf("StatusCode = %d, want 401", oauthErr.StatusCode)
		}
		if oauthErr.Message != "Token audience does not match" {
			t.Errorf("Message = %q, want %q", oauthErr.Message, "Token audience does not match")
		}
		if want := fmt.Sprintf("POST %s/oauth/token: 401 Token audience does not match", server.URL); err.Error() != want {
			t.Errorf("Error() = %q, want %q", err.Error(), want)
		}
		if strings.Contains(err.Error(), "bkwi_secret_must_stay_hidden") {
			t.Errorf("Error() leaked hidden field: %q", err.Error())
		}
	})

	t.Run("falls back to error code then message", func(t *testing.T) {
		t.Parallel()

		errorOnlyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"error":"invalid_client"}`)
		}))
		defer errorOnlyServer.Close()

		_, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        errorOnlyServer.URL + "/oauth/token",
		})
		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) || oauthErr.Message != "invalid_client" {
			t.Fatalf("error-only Message = %v, want invalid_client", err)
		}

		messageOnlyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("RateLimit-WorkloadIdentityTokenExchange-Reset", "4")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = fmt.Fprint(w, `{"message":"You have exceeded your workload-identity-token-exchange API rate limit."}`)
		}))
		defer messageOnlyServer.Close()

		_, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        messageOnlyServer.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) {
			t.Fatalf("err = %T, want *OAuthError", err)
		}
		if oauthErr.Message != "You have exceeded your workload-identity-token-exchange API rate limit." {
			t.Errorf("Message = %q", oauthErr.Message)
		}
		if oauthErr.RetryAfter == nil || *oauthErr.RetryAfter != 4*time.Second {
			t.Errorf("RetryAfter = %v, want 4s", oauthErr.RetryAfter)
		}
	})

	t.Run("prefers Retry-After over rate limit reset and supports zero and HTTP-date values", func(t *testing.T) {
		t.Parallel()

		bothServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "0")
			w.Header().Set("RateLimit-WorkloadIdentityTokenExchange-Reset", "12")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer bothServer.Close()

		_, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        bothServer.URL + "/oauth/token",
		})
		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) || oauthErr.RetryAfter == nil || *oauthErr.RetryAfter != 0 {
			t.Fatalf("RetryAfter = %v, want 0s", oauthErr)
		}
		if want := fmt.Sprintf("POST %s/oauth/token: 429", bothServer.URL); err.Error() != want {
			t.Errorf("Error() without message = %q, want %q", err.Error(), want)
		}

		pastDateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", time.Now().Add(-10*time.Second).UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer pastDateServer.Close()

		_, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        pastDateServer.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) || oauthErr.RetryAfter == nil || *oauthErr.RetryAfter != 0 {
			t.Fatalf("past HTTP-date RetryAfter = %v, want 0s", oauthErr)
		}
	})

	t.Run("truncates long error messages cleanly and omits raw non-JSON or oversized error bodies", func(t *testing.T) {
		t.Parallel()

		longDesc := strings.Repeat("a", 511) + "éextra"
		longMsgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"error_description":%q}`, longDesc)
		}))
		defer longMsgServer.Close()

		_, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        longMsgServer.URL + "/oauth/token",
		})
		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) {
			t.Fatalf("err = %T, want *OAuthError", err)
		}
		if want := strings.Repeat("a", 511) + "…"; oauthErr.Message != want {
			t.Errorf("truncated Message len=%d %q, want len=%d", len(oauthErr.Message), oauthErr.Message, len(want))
		}

		htmlServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprint(w, "<html><body>gateway secret</body></html>")
		}))
		defer htmlServer.Close()

		_, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        htmlServer.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) || oauthErr.Message != "" || strings.Contains(err.Error(), "gateway secret") {
			t.Errorf("HTML error = %q, want empty message without raw HTML", err)
		}
	})

	t.Run("omits malformed 200 body and rejects empty access_token", func(t *testing.T) {
		t.Parallel()

		partial := "bkwi_" + "partial_value"
		malformedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, `{"access_token":%q`, partial)
		}))
		defer malformedServer.Close()

		_, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        malformedServer.URL + "/oauth/token",
		})
		if err == nil {
			t.Fatal("malformed 200 error = nil, want non-nil")
		}
		if strings.Contains(err.Error(), partial) {
			t.Errorf("error leaked partial body: %q", err.Error())
		}

		emptyTokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{"access_token":"","token_type":"Bearer","expires_in":600}`)
		}))
		defer emptyTokenServer.Close()

		_, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        emptyTokenServer.URL + "/oauth/token",
		})
		if err == nil || !strings.Contains(err.Error(), "empty access_token") {
			t.Errorf("empty access_token error = %v, want empty access_token error", err)
		}
	})
}

func TestIsTokenRefused(t *testing.T) {
	t.Parallel()

	if !IsTokenRefused(&OAuthError{StatusCode: http.StatusBadRequest}) {
		t.Error("400 should be refused")
	}
	if !IsTokenRefused(fmt.Errorf("wrapped: %w", &OAuthError{StatusCode: http.StatusUnauthorized})) {
		t.Error("wrapped 401 should be refused")
	}
	if !IsTokenRefused(&OAuthError{StatusCode: http.StatusForbidden}) {
		t.Error("403 should be refused")
	}
	if !IsTokenRefused(&OAuthError{StatusCode: http.StatusNotFound}) {
		t.Error("404 should be refused")
	}
	if !IsTokenRefused(&OAuthError{StatusCode: http.StatusGone}) {
		t.Error("410 should be refused")
	}
	if !IsTokenRefused(&OAuthError{StatusCode: http.StatusUnprocessableEntity}) {
		t.Error("422 should be refused")
	}
	if IsTokenRefused(&OAuthError{StatusCode: http.StatusRequestTimeout}) {
		t.Error("408 should not be refused")
	}
	if IsTokenRefused(&OAuthError{StatusCode: http.StatusTooManyRequests}) {
		t.Error("429 should not be refused")
	}
	if IsTokenRefused(&OAuthError{StatusCode: http.StatusInternalServerError}) {
		t.Error("500 should not be refused")
	}
	if IsTokenRefused(&OAuthError{StatusCode: http.StatusServiceUnavailable}) {
		t.Error("503 should not be refused")
	}
	if IsTokenRefused(errors.New("network failure")) {
		t.Error("non-OAuth error should not be refused")
	}
	if IsTokenRefused(nil) {
		t.Error("nil should not be refused")
	}
}

func TestOIDCTokenSource(t *testing.T) {
	t.Parallel()

	t.Run("validates config and clones scopes", func(t *testing.T) {
		t.Parallel()

		if _, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			OIDCTokenFunc: func(context.Context) (string, error) { return "tok", nil },
		}); err == nil || !strings.Contains(err.Error(), "client_id") {
			t.Errorf("empty client_id error = %v, want client_id error", err)
		}

		if _, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID: "client-123",
		}); err == nil || !strings.Contains(err.Error(), "OIDC token function") {
			t.Errorf("nil OIDCTokenFunc error = %v, want OIDC token function error", err)
		}

		if _, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID:      "client-123",
			OIDCTokenFunc: func(context.Context) (string, error) { return "tok", nil },
			ExpiresIn:     -5,
		}); err == nil || !strings.Contains(err.Error(), "expires_in") {
			t.Errorf("negative expires_in error = %v, want expires_in error", err)
		}

		if _, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID:      "client-123",
			OIDCTokenFunc: func(context.Context) (string, error) { return "tok", nil },
			Endpoint:      "://bad-url",
		}); err == nil || !strings.Contains(err.Error(), "invalid OAuth endpoint") {
			t.Errorf("invalid endpoint error = %v, want invalid OAuth endpoint error", err)
		}

		var gotScope string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(body))
			gotScope = form.Get("scope")
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"access_token":"bkwi_1","token_type":"Bearer","expires_in":60}`)
		}))
		defer server.Close()

		callerScopes := []string{"read_builds"}
		src, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID:      "client-123",
			OIDCTokenFunc: func(context.Context) (string, error) { return "assertion-1", nil },
			Scopes:        callerScopes,
			Endpoint:      server.URL,
		})
		if err != nil {
			t.Fatalf("NewOIDCTokenSource() error = %v", err)
		}
		callerScopes[0] = "mutated_scope"

		if _, err := src.Token(context.Background()); err != nil {
			t.Fatalf("Token() error = %v", err)
		}
		if gotScope != "read_builds" {
			t.Errorf("scope = %q, want read_builds", gotScope)
		}
	})

	t.Run("caches until 15s before expiry, renews with fresh OIDC token, and never caches zero expires_in", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
		var oidcCalls atomic.Int32
		var oauthCalls atomic.Int32

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := oauthCalls.Add(1)
			body, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(body))
			if want := fmt.Sprintf("jti-%d", n); form.Get("client_assertion") != want {
				t.Errorf("client_assertion = %q, want %q", form.Get("client_assertion"), want)
			}
			expiresIn := 30
			if n == 2 {
				expiresIn = 0
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"access_token":"bkwi_%d","token_type":"Bearer","expires_in":%d,"scope":"read_builds"}`, n, expiresIn)
		}))
		defer server.Close()

		src, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID: "client-123",
			Endpoint: server.URL,
			OIDCTokenFunc: func(context.Context) (string, error) {
				n := oidcCalls.Add(1)
				return fmt.Sprintf("jti-%d", n), nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		src.nowFunc = func() time.Time { return now }

		tok1, err := src.Token(context.Background())
		if err != nil || tok1.AccessToken != "bkwi_1" {
			t.Fatalf("first Token() = (%v, %v), want bkwi_1", tok1, err)
		}
		tok1.AccessToken = "caller_mutated"

		now = now.Add(15*time.Second - time.Nanosecond)
		tokCached, err := src.Token(context.Background())
		if err != nil || tokCached.AccessToken != "bkwi_1" {
			t.Fatalf("cached Token() before 15s buffer = (%v, %v), want bkwi_1", tokCached, err)
		}
		if oidcCalls.Load() != 1 || oauthCalls.Load() != 1 {
			t.Fatalf("calls before buffer = (%d, %d), want (1, 1)", oidcCalls.Load(), oauthCalls.Load())
		}

		now = now.Add(time.Nanosecond)
		tok2, err := src.Token(context.Background())
		if err != nil || tok2.AccessToken != "bkwi_2" {
			t.Fatalf("renewed Token() at 15s buffer = (%v, %v), want bkwi_2", tok2, err)
		}

		tok3, err := src.Token(context.Background())
		if err != nil || tok3.AccessToken != "bkwi_3" {
			t.Fatalf("Token() after expires_in=0 = (%v, %v), want bkwi_3", tok3, err)
		}
		if oidcCalls.Load() != 3 || oauthCalls.Load() != 3 {
			t.Errorf("total calls = (%d, %d), want (3, 3)", oidcCalls.Load(), oauthCalls.Load())
		}
	})

	t.Run("serializes concurrent callers onto one exchange", func(t *testing.T) {
		t.Parallel()

		var oauthCalls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := oauthCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"access_token":"bkwi_%d","token_type":"Bearer","expires_in":600}`, n)
		}))
		defer server.Close()

		src, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID:      "client-123",
			Endpoint:      server.URL,
			OIDCTokenFunc: func(context.Context) (string, error) { return "jti-once", nil },
		})
		if err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				tok, err := src.Token(context.Background())
				if err != nil {
					errs <- err
					return
				}
				if tok.AccessToken != "bkwi_1" {
					errs <- fmt.Errorf("AccessToken = %q, want bkwi_1", tok.AccessToken)
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Error(err)
		}
		if oauthCalls.Load() != 1 {
			t.Errorf("oauthCalls = %d, want 1", oauthCalls.Load())
		}
	})

	t.Run("retries transient failures with fresh OIDC tokens and honors Retry-After headers", func(t *testing.T) {
		t.Parallel()

		var (
			oidcCalls      atomic.Int32
			oauthCalls     atomic.Int32
			mu             sync.Mutex
			seenAssertions = map[string]bool{}
			sleeps         []time.Duration
		)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(body))
			assertion := form.Get("client_assertion")

			mu.Lock()
			reused := seenAssertions[assertion]
			seenAssertions[assertion] = true
			mu.Unlock()
			if reused {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = fmt.Fprint(w, `{"error":"invalid_client","error_description":"jti already consumed"}`)
				return
			}

			switch oauthCalls.Add(1) {
			case 1:
				w.Header().Set("RateLimit-WorkloadIdentityTokenExchange-Reset", "7")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = fmt.Fprint(w, `{"message":"rate limited"}`)
			case 2:
				w.WriteHeader(http.StatusServiceUnavailable)
			case 3:
				w.WriteHeader(http.StatusOK)
				_, _ = fmt.Fprint(w, `{"access_token":"partial`)
			default:
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, `{"access_token":"bkwi_recovered","token_type":"Bearer","expires_in":600}`)
			}
		}))
		defer server.Close()

		src, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID: "client-123",
			Endpoint: server.URL,
			OIDCTokenFunc: func(context.Context) (string, error) {
				n := oidcCalls.Add(1)
				if n == 1 {
					return "", errors.New("temporary OIDC mint timeout")
				}
				return fmt.Sprintf("fresh-jti-%d", n), nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		src.sleepFunc = func(d time.Duration) {
			sleeps = append(sleeps, d)
		}

		tok, err := src.Token(context.Background())
		if err != nil {
			t.Fatalf("Token() error = %v", err)
		}
		if tok.AccessToken != "bkwi_recovered" {
			t.Errorf("AccessToken = %q, want bkwi_recovered", tok.AccessToken)
		}
		if oidcCalls.Load() != 5 || oauthCalls.Load() != 4 {
			t.Errorf("calls = (%d oidc, %d oauth), want (5, 4)", oidcCalls.Load(), oauthCalls.Load())
		}
		wantSleeps := []time.Duration{1 * time.Second, 7 * time.Second, 4 * time.Second, 8 * time.Second}
		if diff := cmp.Diff(sleeps, wantSleeps); diff != "" {
			t.Errorf("sleeps diff (-got +want):\n%s", diff)
		}
	})

	t.Run("fails immediately on refusals, NonRetryableError, empty assertion, and cancelled context", func(t *testing.T) {
		t.Parallel()

		var refusalCalls atomic.Int32
		refusalServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			refusalCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"error":"access_denied","error_description":"Disallowed scope"}`)
		}))
		defer refusalServer.Close()

		refusalSrc, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID:      "client-123",
			Endpoint:      refusalServer.URL,
			OIDCTokenFunc: func(context.Context) (string, error) { return "jti-1", nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		refusalSrc.sleepFunc = func(d time.Duration) {
			t.Errorf("unexpected sleep %s on refusal", d)
		}

		_, err = refusalSrc.Token(context.Background())
		if !IsTokenRefused(err) {
			t.Fatalf("refusal err = %v, want IsTokenRefused=true", err)
		}
		if refusalCalls.Load() != 1 {
			t.Errorf("refusalCalls = %d, want 1", refusalCalls.Load())
		}

		sentinel := errors.New("missing OIDC token file")
		var supplierCalls atomic.Int32
		nonRetrySrc, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID: "client-123",
			Endpoint: refusalServer.URL,
			OIDCTokenFunc: func(context.Context) (string, error) {
				supplierCalls.Add(1)
				return "", NonRetryableError(sentinel)
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		nonRetrySrc.sleepFunc = func(d time.Duration) {
			t.Errorf("unexpected sleep %s on NonRetryableError", d)
		}

		if _, err := nonRetrySrc.Token(context.Background()); !errors.Is(err, sentinel) {
			t.Fatalf("NonRetryableError err = %v, want wrapping %v", err, sentinel)
		}
		if supplierCalls.Load() != 1 {
			t.Errorf("supplierCalls = %d, want 1", supplierCalls.Load())
		}
		if NonRetryableError(nil) != nil {
			t.Error("NonRetryableError(nil) != nil")
		}

		var emptyCalls atomic.Int32
		emptySrc, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID: "client-123",
			Endpoint: refusalServer.URL,
			OIDCTokenFunc: func(context.Context) (string, error) {
				emptyCalls.Add(1)
				return "", nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := emptySrc.Token(context.Background()); err == nil || !strings.Contains(err.Error(), "must not be empty") {
			t.Fatalf("empty assertion err = %v, want must not be empty", err)
		}
		if emptyCalls.Load() != 1 {
			t.Errorf("emptyCalls = %d, want 1", emptyCalls.Load())
		}

		transientServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer transientServer.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancelDuringBackoffSrc, err := NewOIDCTokenSource(OIDCTokenSourceConfig{
			ClientID:      "client-123",
			Endpoint:      transientServer.URL,
			OIDCTokenFunc: func(context.Context) (string, error) { return "jti-1", nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		cancelDuringBackoffSrc.sleepFunc = func(time.Duration) {
			cancel()
		}

		_, err = cancelDuringBackoffSrc.Token(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled backoff err = %v, want context.Canceled", err)
		}
		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) || oauthErr.StatusCode != http.StatusBadGateway {
			t.Errorf("cancelled backoff err = %v, want preserved 502 OAuthError", err)
		}
	})
}
