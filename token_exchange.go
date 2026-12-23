package buildkite

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/buildkite/roko"
)

const (
	DefaultOAuthEndpoint   = "https://buildkite.com/oauth/token"
	maxOAuthErrorBodyBytes = 2048
)

var defaultOAuthHTTPClient = &http.Client{
	Timeout: 60 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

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

type retryableError struct {
	err error
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

func ExchangeOIDCToken(ctx context.Context, req OIDCTokenExchangeRequest) (*OAuthToken, *Response, error) {
	form := url.Values{
		"grant_type":            {"client_credentials"},
		"client_id":             {req.ClientID},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {req.ClientAssertion},
	}
	if scope := strings.Join(req.Scopes, " "); scope != "" {
		form.Set("scope", scope)
	}
	if req.ExpiresIn > 0 {
		form.Set("expires_in", strconv.Itoa(req.ExpiresIn))
	}

	endpoint := cmp.Or(req.Endpoint, DefaultOAuthEndpoint)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, err
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("User-Agent", cmp.Or(req.UserAgent, DefaultUserAgent))

	resp, err := cmp.Or(req.HTTPClient, defaultOAuthHTTPClient).Do(httpReq)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests && resp.Header.Get("Retry-After") == "" {
		if reset := resp.Header.Get("RateLimit-WorkloadIdentityTokenExchange-Reset"); reset != "" {
			resp.Header.Set("Retry-After", reset)
		}
	}
	response := newResponse(resp)

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, response, parseOAuthError(resp)
	}

	var tok OAuthToken
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		if ctx.Err() != nil {
			return nil, response, ctx.Err()
		}
		return nil, response, &retryableError{err: errors.New("could not decode OAuth token response")}
	}
	if tok.AccessToken == "" {
		return nil, response, &retryableError{err: errors.New("OAuth token response contained an empty access_token")}
	}
	if tok.ExpiresIn <= 0 {
		return nil, response, &retryableError{err: errors.New("OAuth token response contained an invalid expires_in")}
	}

	return &tok, response, nil
}

type OIDCTokenSource struct {
	req           OIDCTokenExchangeRequest
	oidcTokenFunc func(context.Context) (string, error)
	sem           chan struct{}
	cached        *OAuthToken
	renewAt       time.Time
	nowFunc       func() time.Time
	sleepFunc     func(time.Duration)
}

func NewOIDCTokenSource(req OIDCTokenExchangeRequest, oidcTokenFunc func(context.Context) (string, error)) (*OIDCTokenSource, error) {
	if req.ClientID == "" {
		return nil, errors.New("client_id must not be empty")
	}
	if oidcTokenFunc == nil {
		return nil, errors.New("OIDC token function must not be nil")
	}
	if req.ExpiresIn < 0 {
		return nil, fmt.Errorf("expires_in %d must not be negative", req.ExpiresIn)
	}
	req.Endpoint = cmp.Or(req.Endpoint, DefaultOAuthEndpoint)
	u, err := url.Parse(req.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.Fragment != "" {
		return nil, fmt.Errorf("invalid OAuth endpoint %q: must be an http or https URL", req.Endpoint)
	}

	return &OIDCTokenSource{
		req:           req,
		oidcTokenFunc: oidcTokenFunc,
		sem:           make(chan struct{}, 1),
		nowFunc:       time.Now,
	}, nil
}

func (s *OIDCTokenSource) Token(ctx context.Context) (*OAuthToken, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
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
		issuedAt time.Time
		lastErr  error
	)
	exchanged, err := roko.DoFunc(ctx, retrier, func(rt *roko.Retrier) (*OAuthToken, error) {
		assertion, err := s.oidcTokenFunc(ctx)
		if err == nil {
			req := s.req
			req.ClientAssertion = assertion
			issuedAt = s.nowFunc()
			var tok *OAuthToken
			tok, _, err = ExchangeOIDCToken(ctx, req)
			if err == nil {
				return tok, nil
			}
		}

		lastErr = err
		if ctx.Err() != nil || !isRetryable(err) {
			rt.Break()
			return nil, err
		}
		var oauthErr *OAuthError
		if errors.As(err, &oauthErr) && oauthErr.RetryAfter != nil {
			rt.SetNextInterval(*oauthErr.RetryAfter)
		}
		return nil, err
	})
	if err != nil {
		if lastErr != nil && !errors.Is(lastErr, err) {
			return nil, errors.Join(lastErr, err)
		}
		return nil, err
	}

	ttl := time.Duration(exchanged.ExpiresIn) * time.Second
	s.cached = exchanged
	s.renewAt = issuedAt.Add(ttl - min(time.Minute, ttl/2))

	tok := *s.cached
	return &tok, nil
}

func parseOAuthError(resp *http.Response) *OAuthError {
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
		RetryAfter: parseRetryAfter(resp),
	}
}

func parseRetryAfter(resp *http.Response) *time.Duration {
	header := strings.TrimSpace(resp.Header.Get("Retry-After"))
	if header == "" {
		return nil
	}
	if seconds, err := strconv.ParseUint(header, 10, 32); err == nil {
		d := min(max(time.Duration(seconds)*time.Second, time.Second), 2*time.Minute)
		return &d
	}
	if date, err := http.ParseTime(header); err == nil {
		d := min(max(time.Until(date), time.Second), 2*time.Minute)
		return &d
	}
	return nil
}

func isRetryable(err error) bool {
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return false
	}
	var r *retryableError
	if errors.As(err, &r) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var oauthErr *OAuthError
	if errors.As(err, &oauthErr) {
		return oauthErr.StatusCode >= 400 && !IsTokenRefused(err)
	}
	return false
}
