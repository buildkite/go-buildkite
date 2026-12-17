package buildkite

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/buildkite/roko"
)

const (
	DefaultOAuthEndpoint   = "https://buildkite.com/oauth/token"
	maxOAuthErrorBodyBytes = 2048
)

type OAuthToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

type OIDCTokenExchangeRequest struct {
	ClientID        string
	ClientAssertion string
	Scopes          []string
	ExpiresIn       int
	Endpoint        string
	HTTPClient      *http.Client
	UserAgent       string
}

type OAuthError struct {
	Method     string
	URL        string
	StatusCode int
	Message    string
	RetryAfter *time.Duration
}

func (e *OAuthError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s %s: %d %s", e.Method, e.URL, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("%s %s: %d", e.Method, e.URL, e.StatusCode)
}

func IsTokenRefused(err error) bool {
	var oauthErr *OAuthError
	if !errors.As(err, &oauthErr) {
		return false
	}
	switch oauthErr.StatusCode {
	case http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusGone,
		http.StatusUnprocessableEntity:
		return true
	default:
		return false
	}
}

type nonRetryableError struct {
	err error
}

func (e *nonRetryableError) Error() string { return e.err.Error() }
func (e *nonRetryableError) Unwrap() error { return e.err }

func NonRetryableError(err error) error {
	if err == nil {
		return nil
	}
	return &nonRetryableError{err: err}
}

func ExchangeOIDCToken(ctx context.Context, req OIDCTokenExchangeRequest) (*OAuthToken, error) {
	if req.ClientID == "" {
		return nil, errors.New("client_id must not be empty")
	}
	if req.ClientAssertion == "" {
		return nil, errors.New("client_assertion must not be empty")
	}
	if req.ExpiresIn < 0 {
		return nil, fmt.Errorf("expires_in %d must not be negative", req.ExpiresIn)
	}

	endpoint := cmp.Or(req.Endpoint, DefaultOAuthEndpoint)
	if err := validateOAuthEndpoint(endpoint); err != nil {
		return nil, err
	}

	form := url.Values{
		"grant_type":            {"client_credentials"},
		"client_id":             {req.ClientID},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {req.ClientAssertion},
	}
	var scopes []string
	for _, s := range req.Scopes {
		if s = strings.TrimSpace(s); s != "" {
			scopes = append(scopes, s)
		}
	}
	if len(scopes) > 0 {
		form.Set("scope", strings.Join(scopes, " "))
	}
	if req.ExpiresIn > 0 {
		form.Set("expires_in", strconv.Itoa(req.ExpiresIn))
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("User-Agent", cmp.Or(req.UserAgent, DefaultUserAgent))

	resp, err := cmp.Or(req.HTTPClient, http.DefaultClient).Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<10))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, parseOAuthError(resp)
	}

	var tok OAuthToken
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&tok); err != nil {
		return nil, errors.New("could not decode OAuth token response")
	}
	if tok.AccessToken == "" {
		return nil, errors.New("OAuth token response contained an empty access_token")
	}

	return &tok, nil
}

type OIDCTokenSourceConfig struct {
	ClientID      string
	OIDCTokenFunc func(context.Context) (string, error)
	Scopes        []string
	ExpiresIn     int
	Endpoint      string
	HTTPClient    *http.Client
	UserAgent     string
}

type OIDCTokenSource struct {
	cfg       OIDCTokenSourceConfig
	mu        sync.Mutex
	cached    *OAuthToken
	renewAt   time.Time
	nowFunc   func() time.Time
	sleepFunc func(time.Duration)
}

func NewOIDCTokenSource(cfg OIDCTokenSourceConfig) (*OIDCTokenSource, error) {
	if cfg.ClientID == "" {
		return nil, errors.New("client_id must not be empty")
	}
	if cfg.OIDCTokenFunc == nil {
		return nil, errors.New("OIDC token function must not be nil")
	}
	if cfg.ExpiresIn < 0 {
		return nil, fmt.Errorf("expires_in %d must not be negative", cfg.ExpiresIn)
	}
	cfg.Endpoint = cmp.Or(cfg.Endpoint, DefaultOAuthEndpoint)
	if err := validateOAuthEndpoint(cfg.Endpoint); err != nil {
		return nil, err
	}
	cfg.Scopes = slices.Clone(cfg.Scopes)

	return &OIDCTokenSource{
		cfg:     cfg,
		nowFunc: time.Now,
	}, nil
}

func (s *OIDCTokenSource) Token(ctx context.Context) (*OAuthToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if s.cached != nil && s.nowFunc().Before(s.renewAt) {
		tok := *s.cached
		return &tok, nil
	}
	s.cached = nil

	retrierOpts := []roko.RetrierOpt{
		roko.WithMaxAttempts(5),
		roko.WithStrategy(roko.Exponential(2*time.Second, 0)),
	}
	if s.sleepFunc != nil {
		retrierOpts = append(retrierOpts, roko.WithSleepFunc(s.sleepFunc))
	}
	retrier := roko.NewRetrier(retrierOpts...)

	var (
		exchanged *OAuthToken
		issuedAt  time.Time
		lastErr   error
	)
	err := retrier.DoWithContext(ctx, func(rt *roko.Retrier) error {
		tok, mintedAt, err := s.exchange(ctx)
		if err == nil {
			exchanged = tok
			issuedAt = mintedAt
			return nil
		}

		lastErr = err
		if !isRetryableTokenError(err) {
			rt.Break()
			return err
		}
		var oauthErr *OAuthError
		if errors.As(err, &oauthErr) && oauthErr.RetryAfter != nil {
			rt.SetNextInterval(*oauthErr.RetryAfter)
		}
		return err
	})
	if err != nil {
		if lastErr != nil && !errors.Is(lastErr, err) {
			return nil, errors.Join(lastErr, err)
		}
		return nil, err
	}

	s.cached = exchanged
	s.renewAt = issuedAt.Add(time.Duration(exchanged.ExpiresIn)*time.Second - 15*time.Second)

	tok := *s.cached
	return &tok, nil
}

func (s *OIDCTokenSource) exchange(ctx context.Context) (*OAuthToken, time.Time, error) {
	assertion, err := s.cfg.OIDCTokenFunc(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	if assertion == "" {
		return nil, time.Time{}, NonRetryableError(errors.New("OIDC token must not be empty"))
	}

	issuedAt := s.nowFunc()
	tok, err := ExchangeOIDCToken(ctx, OIDCTokenExchangeRequest{
		ClientID:        s.cfg.ClientID,
		ClientAssertion: assertion,
		Scopes:          s.cfg.Scopes,
		ExpiresIn:       s.cfg.ExpiresIn,
		Endpoint:        s.cfg.Endpoint,
		HTTPClient:      s.cfg.HTTPClient,
		UserAgent:       s.cfg.UserAgent,
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	return tok, issuedAt, nil
}

func validateOAuthEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("invalid OAuth endpoint %q: must be an http or https URL", endpoint)
	}
	return nil
}

func parseOAuthError(resp *http.Response) *OAuthError {
	retryAfter := parseRetryAfter(cmp.Or(
		resp.Header.Get("Retry-After"),
		resp.Header.Get("RateLimit-WorkloadIdentityTokenExchange-Reset"),
	))

	var message string
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxOAuthErrorBodyBytes+1))
	if err == nil && len(data) > 0 && len(data) <= maxOAuthErrorBodyBytes {
		var errBody struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
			Message          string `json:"message"`
		}
		if json.Unmarshal(data, &errBody) == nil {
			message = cmp.Or(errBody.ErrorDescription, errBody.Error, errBody.Message)
			if len(message) > 512 {
				message = strings.ToValidUTF8(message[:512], "") + "…"
			}
		}
	}

	method := http.MethodPost
	var reqURL string
	if resp.Request != nil {
		method = resp.Request.Method
		if resp.Request.URL != nil {
			reqURL = resp.Request.URL.Redacted()
		}
	}

	return &OAuthError{
		Method:     method,
		URL:        reqURL,
		StatusCode: resp.StatusCode,
		Message:    message,
		RetryAfter: retryAfter,
	}
}

func parseRetryAfter(header string) *time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return nil
	}
	if seconds, err := strconv.ParseUint(header, 10, 32); err == nil {
		d := time.Duration(seconds) * time.Second
		return &d
	}
	if date, err := http.ParseTime(header); err == nil {
		d := max(time.Until(date), 0)
		return &d
	}
	return nil
}

func isRetryableTokenError(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var nonRetryable *nonRetryableError
	if errors.As(err, &nonRetryable) {
		return false
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return false
	}
	if IsTokenRefused(err) {
		return false
	}
	return true
}
