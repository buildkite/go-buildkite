package buildkite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestRateLimitService_Get(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/mock-kite/rate_limit", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `{
	"scopes": {
		"rest": {
			"limit": 200,
			"current": 10,
			"reset": 30,
			"reset_at": "2025-12-15T05:40:00Z",
			"enforced": true
		},
		"rest_user": {
			"limit": 50,
			"current": 0,
			"reset": 0,
			"reset_at": "2025-12-15T05:39:30Z",
			"enforced": true
		},
		"mcp": {
			"limit": 50,
			"current": 3,
			"reset": 12,
			"reset_at": "2025-12-15T05:39:42Z",
			"enforced": true
		},
		"graphql": {
			"limit": 20000,
			"current": 10000,
			"reset": 263,
			"reset_at": "2025-12-15T05:44:33Z",
			"enforced": true
		}
	}
}
`)
	})

	limit, _, err := client.RateLimit.Get(context.Background(), "mock-kite")
	if err != nil {
		t.Fatalf("RateLimit.Get returned error: %v", err)
	}

	want := RateLimit{&RateLimitScopes{
		REST: &RateLimitDetails{
			Limit:    200,
			Current:  10,
			Reset:    30,
			ResetAt:  time.Date(2025, time.December, 15, 5, 40, 0, 0, time.UTC),
			Enforced: true,
		},
		RESTUser: &RateLimitDetails{
			Limit:    50,
			Current:  0,
			Reset:    0,
			ResetAt:  time.Date(2025, time.December, 15, 5, 39, 30, 0, time.UTC),
			Enforced: true,
		},
		MCP: &RateLimitDetails{
			Limit:    50,
			Current:  3,
			Reset:    12,
			ResetAt:  time.Date(2025, time.December, 15, 5, 39, 42, 0, time.UTC),
			Enforced: true,
		},
		GraphQL: &RateLimitDetails{
			Limit:    20000,
			Current:  10000,
			Reset:    263,
			ResetAt:  time.Date(2025, time.December, 15, 5, 44, 33, 0, time.UTC),
			Enforced: true,
		},
	}}
	if diff := cmp.Diff(limit, want); diff != "" {
		t.Errorf("RateLimit.Get diff: (-got +want)\n%s", diff)
	}
}

func TestRateLimitService_GetWithoutCallerScopes(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name         string
		callerScopes string
	}{
		{name: "null", callerScopes: `, "rest_user": null, "mcp": null`},
		{name: "omitted"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)

			server.HandleFunc("/v2/organizations/mock-kite/rate_limit", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				_, _ = fmt.Fprintf(w, `{"scopes": {
	"rest": {"limit": 200, "current": 0, "reset": 0, "reset_at": "2025-12-15T05:39:30Z", "enforced": true},
	"graphql": {"limit": 20000, "current": 0, "reset": 0, "reset_at": "2025-12-15T05:39:30Z", "enforced": true}%s
}}`, tt.callerScopes)
			})

			limit, _, err := client.RateLimit.Get(context.Background(), "mock-kite")
			if err != nil {
				t.Fatalf("RateLimit.Get returned error: %v", err)
			}
			if limit.Scopes == nil || limit.Scopes.REST == nil || limit.Scopes.GraphQL == nil {
				t.Fatalf("RateLimit.Get returned no organization scopes: %+v", limit.Scopes)
			}
			if limit.Scopes.RESTUser != nil || limit.Scopes.MCP != nil {
				t.Errorf("RateLimit.Get caller scopes: got RESTUser=%+v, MCP=%+v; want both nil", limit.Scopes.RESTUser, limit.Scopes.MCP)
			}

			encoded, err := json.Marshal(limit)
			if err != nil {
				t.Fatalf("json.Marshal returned error: %v", err)
			}
			var reencoded struct {
				Scopes map[string]json.RawMessage `json:"scopes"`
			}
			if err := json.Unmarshal(encoded, &reencoded); err != nil {
				t.Fatalf("json.Unmarshal returned error: %v", err)
			}
			for _, scope := range []string{"rest_user", "mcp"} {
				if got, ok := reencoded.Scopes[scope]; !ok || string(got) != "null" {
					t.Errorf("json.Marshal(RateLimit) = %s, want %q: null", encoded, scope)
				}
			}
		})
	}
}
