package buildkite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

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

		got, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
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

		got, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: wantAssertion,
			Scopes:          []string{"write_builds", "read_builds", "read_organizations"},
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

	t.Run("does not follow 307 redirects with default HTTP client", func(t *testing.T) {
		t.Parallel()

		var targetHit atomic.Bool
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			targetHit.Store(true)
			w.WriteHeader(http.StatusOK)
		}))
		defer target.Close()

		redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL+"/steal", http.StatusTemporaryRedirect)
		}))
		defer redirectServer.Close()

		_, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: wantAssertion,
			Endpoint:        redirectServer.URL + "/oauth/token",
		})
		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) || oauthErr.StatusCode != http.StatusTemporaryRedirect {
			t.Fatalf("redirect err = %v, want 307 OAuthError", err)
		}
		if targetHit.Load() {
			t.Error("redirect target received request")
		}
	})
}

func TestExchangeOIDCTokenErrors(t *testing.T) {
	t.Parallel()

	t.Run("prefers error_description and omits extra JSON fields and non-JSON bodies", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"error":"invalid_client","error_description":"Token audience does not match","message":"fallback","access_token":"bkwi_hidden"}`)
		}))
		defer server.Close()

		_, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        server.URL + "/oauth/token",
		})
		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) {
			t.Fatalf("err = %v (%T), want *OAuthError", err, err)
		}
		if oauthErr.StatusCode != http.StatusUnauthorized {
			t.Errorf("StatusCode = %d, want 401", oauthErr.StatusCode)
		}
		if want := fmt.Sprintf("POST %s/oauth/token: 401 Token audience does not match", server.URL); err.Error() != want {
			t.Errorf("Error() = %q, want %q", err.Error(), want)
		}
		if strings.Contains(err.Error(), "bkwi_hidden") {
			t.Errorf("Error() leaked hidden field: %q", err.Error())
		}

		htmlServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprint(w, "<html><body>gateway detail</body></html>")
		}))
		defer htmlServer.Close()

		_, _, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        htmlServer.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) || oauthErr.Message != "" || strings.Contains(err.Error(), "gateway detail") {
			t.Errorf("HTML error = %q, want empty message without raw HTML", err)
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

		_, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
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

		_, resp, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        messageOnlyServer.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) {
			t.Fatalf("err = %T, want *OAuthError", err)
		}
		if resp == nil || resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "4" {
			t.Errorf("response = %+v, want 429 with Retry-After 4", resp)
		}
		if oauthErr.Message != "You have exceeded your workload-identity-token-exchange API rate limit." {
			t.Errorf("Message = %q", oauthErr.Message)
		}
		if oauthErr.RetryAfter == nil || *oauthErr.RetryAfter != 4*time.Second {
			t.Errorf("RetryAfter = %v, want 4s", oauthErr.RetryAfter)
		}
	})

	t.Run("clamps Retry-After to 1s..2m and ignores rate limit reset header on non-429 responses", func(t *testing.T) {
		t.Parallel()

		zeroServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "0")
			w.Header().Set("RateLimit-WorkloadIdentityTokenExchange-Reset", "12")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer zeroServer.Close()

		_, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        zeroServer.URL + "/oauth/token",
		})
		var oauthErr *OAuthError
		if !errors.As(err, &oauthErr) || oauthErr.RetryAfter == nil || *oauthErr.RetryAfter != time.Second {
			t.Fatalf("zero Retry-After = %v, want 1s", oauthErr)
		}

		largeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "99999")
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer largeServer.Close()

		_, _, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        largeServer.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) || oauthErr.RetryAfter == nil || *oauthErr.RetryAfter != 2*time.Minute {
			t.Fatalf("large Retry-After = %v, want 2m", oauthErr)
		}

		pastDateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", time.Now().Add(-10*time.Second).UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer pastDateServer.Close()

		_, _, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        pastDateServer.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) || oauthErr.RetryAfter == nil || *oauthErr.RetryAfter != time.Second {
			t.Fatalf("past HTTP-date RetryAfter = %v, want 1s", oauthErr)
		}

		server500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("RateLimit-WorkloadIdentityTokenExchange-Reset", "58")
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server500.Close()

		_, _, err = ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        server500.URL + "/oauth/token",
		})
		if !errors.As(err, &oauthErr) || oauthErr.RetryAfter != nil {
			t.Fatalf("500 with rate-limit reset RetryAfter = %v, want nil", oauthErr.RetryAfter)
		}
	})

	t.Run("omits malformed 200 body and rejects empty access_token or non-positive expires_in", func(t *testing.T) {
		t.Parallel()

		partial := "bkwi_" + "partial_value"
		malformedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, `{"access_token":%q`, partial)
		}))
		defer malformedServer.Close()

		_, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        malformedServer.URL + "/oauth/token",
		})
		if err == nil || strings.Contains(err.Error(), partial) {
			t.Fatalf("malformed 200 error = %v, want non-nil without partial body", err)
		}

		emptyTokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{"access_token":"","token_type":"Bearer","expires_in":600}`)
		}))
		defer emptyTokenServer.Close()

		if _, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        emptyTokenServer.URL + "/oauth/token",
		}); err == nil || !strings.Contains(err.Error(), "empty access_token") {
			t.Errorf("empty access_token error = %v, want empty access_token error", err)
		}

		zeroExpiresServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{"access_token":"bkwi_ok","token_type":"Bearer","expires_in":0}`)
		}))
		defer zeroExpiresServer.Close()

		if _, _, err := ExchangeOIDCToken(context.Background(), OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			Endpoint:        zeroExpiresServer.URL + "/oauth/token",
		}); err == nil || !strings.Contains(err.Error(), "invalid expires_in") {
			t.Errorf("zero expires_in error = %v, want invalid expires_in error", err)
		}
	})

	t.Run("returns the context error when cancelled while reading the body", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		httpClient := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				cancel()
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"access_token":`)),
					Request:    req,
				}, nil
			}),
		}

		_, _, err := ExchangeOIDCToken(ctx, OIDCTokenExchangeRequest{
			ClientID:        "client-123",
			ClientAssertion: "assertion",
			HTTPClient:      httpClient,
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})
}

func TestIsTokenRefused(t *testing.T) {
	t.Parallel()

	if !IsTokenRefused(&OAuthError{StatusCode: http.StatusForbidden}) {
		t.Error("403 should be refused")
	}
	if !IsTokenRefused(fmt.Errorf("wrapped: %w", &OAuthError{StatusCode: http.StatusUnauthorized})) {
		t.Error("wrapped 401 should be refused")
	}
	if IsTokenRefused(&OAuthError{StatusCode: http.StatusTooManyRequests}) {
		t.Error("429 should not be refused")
	}
	if IsTokenRefused(&OAuthError{StatusCode: http.StatusInternalServerError}) {
		t.Error("500 should not be refused")
	}
	if IsTokenRefused(errors.New("network failure")) {
		t.Error("non-OAuth error should not be refused")
	}
}

func TestOIDCTokenSource(t *testing.T) {
	t.Parallel()

	t.Run("validates config", func(t *testing.T) {
		t.Parallel()

		validFunc := func(context.Context) (string, error) { return "tok", nil }

		if _, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{}, validFunc); err == nil || !strings.Contains(err.Error(), "client_id") {
			t.Errorf("empty client_id error = %v, want client_id error", err)
		}
		if _, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{ClientID: "client-123"}, nil); err == nil || !strings.Contains(err.Error(), "OIDC token function") {
			t.Errorf("nil oidcTokenFunc error = %v, want OIDC token function error", err)
		}
		if _, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{ClientID: "client-123", ExpiresIn: -5}, validFunc); err == nil || !strings.Contains(err.Error(), "expires_in") {
			t.Errorf("negative expires_in error = %v, want expires_in error", err)
		}
		if _, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{ClientID: "client-123", Endpoint: "http://:8080/oauth/token"}, validFunc); err == nil || !strings.Contains(err.Error(), "invalid OAuth endpoint") {
			t.Errorf("empty hostname error = %v, want invalid OAuth endpoint error", err)
		}
		if _, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{ClientID: "client-123", Endpoint: "https://buildkite.com/oauth/token#frag"}, validFunc); err == nil || !strings.Contains(err.Error(), "invalid OAuth endpoint") {
			t.Errorf("fragment endpoint error = %v, want invalid OAuth endpoint error", err)
		}
	})

	t.Run("caches until 60s before expiry and uses ttl/2 buffer for short-lived tokens", func(t *testing.T) {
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
			expiresIn := 180
			if n == 2 {
				expiresIn = 10
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"access_token":"bkwi_%d","token_type":"Bearer","expires_in":%d,"scope":"read_builds"}`, n, expiresIn)
		}))
		defer server.Close()

		src, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: server.URL,
		}, func(context.Context) (string, error) {
			return fmt.Sprintf("jti-%d", oidcCalls.Add(1)), nil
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

		now = now.Add(120*time.Second - time.Nanosecond)
		tokCached, err := src.Token(context.Background())
		if err != nil || tokCached.AccessToken != "bkwi_1" {
			t.Fatalf("cached Token() before 60s buffer = (%v, %v), want bkwi_1", tokCached, err)
		}
		if oidcCalls.Load() != 1 || oauthCalls.Load() != 1 {
			t.Fatalf("calls before 60s buffer = (%d, %d), want (1, 1)", oidcCalls.Load(), oauthCalls.Load())
		}

		now = now.Add(time.Nanosecond)
		tok2, err := src.Token(context.Background())
		if err != nil || tok2.AccessToken != "bkwi_2" {
			t.Fatalf("renewed Token() at 60s buffer = (%v, %v), want bkwi_2", tok2, err)
		}

		now = now.Add(5*time.Second - time.Nanosecond)
		tokShortCached, err := src.Token(context.Background())
		if err != nil || tokShortCached.AccessToken != "bkwi_2" {
			t.Fatalf("cached short-TTL Token() before ttl/2 = (%v, %v), want bkwi_2", tokShortCached, err)
		}
		if oidcCalls.Load() != 2 || oauthCalls.Load() != 2 {
			t.Fatalf("calls during short-TTL cache = (%d, %d), want (2, 2)", oidcCalls.Load(), oauthCalls.Load())
		}

		now = now.Add(time.Nanosecond)
		tok3, err := src.Token(context.Background())
		if err != nil || tok3.AccessToken != "bkwi_3" {
			t.Fatalf("renewed Token() after ttl/2 = (%v, %v), want bkwi_3", tok3, err)
		}
	})

	t.Run("serializes concurrent callers and honors waiter context deadlines", func(t *testing.T) {
		t.Parallel()

		var oauthCalls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := oauthCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"access_token":"bkwi_%d","token_type":"Bearer","expires_in":600}`, n)
		}))
		defer server.Close()

		src, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: server.URL,
		}, func(context.Context) (string, error) { return "jti-once", nil })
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

		started := make(chan struct{})
		release := make(chan struct{})
		slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-release
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"access_token":"bkwi_slow","token_type":"Bearer","expires_in":600}`)
		}))
		defer slowServer.Close()

		slowSrc, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: slowServer.URL,
		}, func(context.Context) (string, error) { return "jti-slow", nil })
		if err != nil {
			t.Fatal(err)
		}

		leaderDone := make(chan error, 1)
		go func() {
			_, err := slowSrc.Token(context.Background())
			leaderDone <- err
		}()
		<-started

		waiterCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		waitStart := time.Now()
		_, waiterErr := slowSrc.Token(waiterCtx)
		if !errors.Is(waiterErr, context.DeadlineExceeded) {
			t.Fatalf("waiterErr = %v, want context.DeadlineExceeded", waiterErr)
		}
		if elapsed := time.Since(waitStart); elapsed > 500*time.Millisecond {
			t.Errorf("waiter blocked for %s, want prompt deadline exit", elapsed)
		}

		close(release)
		if err := <-leaderDone; err != nil {
			t.Fatalf("leader err = %v", err)
		}
	})

	t.Run("retries http.Client.Timeout, transient errors, and Retry-After with fresh OIDC tokens", func(t *testing.T) {
		t.Parallel()

		var timeoutCalls atomic.Int32
		timeoutServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if timeoutCalls.Add(1) == 1 {
				time.Sleep(100 * time.Millisecond)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"access_token":"bkwi_after_timeout","token_type":"Bearer","expires_in":600}`)
		}))
		defer timeoutServer.Close()

		timeoutSrc, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID:   "client-123",
			Endpoint:   timeoutServer.URL,
			HTTPClient: &http.Client{Timeout: 25 * time.Millisecond},
		}, func(context.Context) (string, error) { return "jti-timeout", nil })
		if err != nil {
			t.Fatal(err)
		}
		timeoutSrc.sleepFunc = func(time.Duration) {}

		tok, err := timeoutSrc.Token(context.Background())
		if err != nil || tok.AccessToken != "bkwi_after_timeout" {
			t.Fatalf("Client.Timeout Token() = (%v, %v), want bkwi_after_timeout", tok, err)
		}
		if timeoutCalls.Load() != 2 {
			t.Errorf("timeoutCalls = %d, want 2", timeoutCalls.Load())
		}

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

		src, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: server.URL,
		}, func(context.Context) (string, error) {
			n := oidcCalls.Add(1)
			if n == 1 {
				return "", io.ErrUnexpectedEOF
			}
			return fmt.Sprintf("fresh-jti-%d", n), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		src.sleepFunc = func(d time.Duration) {
			sleeps = append(sleeps, d)
		}

		tok, err = src.Token(context.Background())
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

	t.Run("fails immediately on refusals, local supplier errors, TLS errors, and cancelled context", func(t *testing.T) {
		t.Parallel()

		var refusalCalls atomic.Int32
		refusalServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			refusalCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"error":"access_denied","error_description":"Disallowed scope"}`)
		}))
		defer refusalServer.Close()

		refusalSrc, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: refusalServer.URL,
		}, func(context.Context) (string, error) { return "jti-1", nil })
		if err != nil {
			t.Fatal(err)
		}
		refusalSrc.sleepFunc = func(d time.Duration) {
			t.Errorf("unexpected sleep %s on refusal", d)
		}

		if _, err := refusalSrc.Token(context.Background()); !IsTokenRefused(err) {
			t.Fatalf("refusal err = %v, want IsTokenRefused=true", err)
		}
		if refusalCalls.Load() != 1 {
			t.Errorf("refusalCalls = %d, want 1", refusalCalls.Load())
		}

		sentinel := errors.New("missing OIDC token file")
		var supplierCalls atomic.Int32
		localErrSrc, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: refusalServer.URL,
		}, func(context.Context) (string, error) {
			supplierCalls.Add(1)
			return "", sentinel
		})
		if err != nil {
			t.Fatal(err)
		}
		localErrSrc.sleepFunc = func(d time.Duration) {
			t.Errorf("unexpected sleep %s on local supplier error", d)
		}

		if _, err := localErrSrc.Token(context.Background()); !errors.Is(err, sentinel) {
			t.Fatalf("local supplier err = %v, want %v", err, sentinel)
		}
		if supplierCalls.Load() != 1 {
			t.Errorf("supplierCalls = %d, want 1", supplierCalls.Load())
		}

		var tlsCalls atomic.Int32
		tlsServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tlsCalls.Add(1)
		}))
		tlsServer.Config.ErrorLog = log.New(io.Discard, "", 0)
		tlsServer.StartTLS()
		defer tlsServer.Close()

		var tlsAttempts atomic.Int32
		tlsSrc, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: tlsServer.URL,
		}, func(context.Context) (string, error) {
			tlsAttempts.Add(1)
			return "jti-tls", nil
		})
		if err != nil {
			t.Fatal(err)
		}
		tlsSrc.sleepFunc = func(d time.Duration) {
			t.Errorf("unexpected sleep %s on TLS verification error", d)
		}

		if _, err := tlsSrc.Token(context.Background()); err == nil {
			t.Fatal("self-signed TLS Token() = nil, want error")
		}
		if tlsAttempts.Load() != 1 || tlsCalls.Load() != 0 {
			t.Errorf("TLS attempts=%d serverCalls=%d, want 1 and 0", tlsAttempts.Load(), tlsCalls.Load())
		}

		transientServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer transientServer.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancelDuringBackoffSrc, err := NewOIDCTokenSource(OIDCTokenExchangeRequest{
			ClientID: "client-123",
			Endpoint: transientServer.URL,
		}, func(context.Context) (string, error) { return "jti-1", nil })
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
