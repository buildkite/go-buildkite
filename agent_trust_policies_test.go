package buildkite

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

const (
	testTrustPolicyClusterID = "b7c9bc4f-526f-4c18-a3be-dc854ab75d57"
	testTrustPolicyID        = "0193b2c4-1d2e-7f00-8a6d-f16efba96342"
	testTrustPolicyQueueID   = "0192a1b2-3c4d-7e5f-8a9b-0c1d2e3f4a5b"
	testTrustPoliciesPath    = "/v2/organizations/acme/clusters/" + testTrustPolicyClusterID + "/agent-trust-policies"
)

func TestAgentTrustPoliciesService_CreateRequests(t *testing.T) {
	t.Parallel()

	required := AgentTrustPolicyCreate{Name: "CI", OIDCIssuer: "https://issuer.example.com", OIDCSubject: "repo:acme/*"}
	for _, tt := range []struct {
		name  string
		input func(*AgentTrustPolicyCreate)
		want  string
	}{
		{
			name:  "server defaults",
			input: func(*AgentTrustPolicyCreate) {},
			want:  `{"name":"CI","oidc_issuer":"https://issuer.example.com","oidc_subject":"repo:acme/*"}`,
		},
		{
			name: "every field",
			input: func(c *AgentTrustPolicyCreate) {
				c.OIDCClaims = Some(map[string]any{"repository_owner_id": "123"})
				c.OIDCClaimConditions = Some(`claims.ref == "refs/heads/main"`)
				c.Permissions = Some([]string{"run_jobs"})
				c.AllowedIPAddresses = Some("192.0.2.0/24")
				c.AllowAllQueues = Some(false)
				c.AllowedQueueIDs = Some([]string{testTrustPolicyQueueID})
				c.Enabled = Some(false)
			},
			want: `{"name":"CI","oidc_issuer":"https://issuer.example.com","oidc_subject":"repo:acme/*",
				"oidc_claims":{"repository_owner_id":"123"},"oidc_claim_conditions":"claims.ref == \"refs/heads/main\"",
				"permissions":["run_jobs"],"allowed_ip_addresses":"192.0.2.0/24",
				"allow_all_queues":false,"allowed_queue_ids":["` + testTrustPolicyQueueID + `"],"enabled":false}`,
		},
		{
			name: "explicit empty values",
			input: func(c *AgentTrustPolicyCreate) {
				c.OIDCClaims = Some(map[string]any{})
				c.Permissions = Some([]string{})
				c.AllowAllQueues = Some(false)
				c.AllowedQueueIDs = Some([]string{})
			},
			want: `{"name":"CI","oidc_issuer":"https://issuer.example.com","oidc_subject":"repo:acme/*",
				"oidc_claims":{},"permissions":[],"allow_all_queues":false,"allowed_queue_ids":[]}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)

			server.HandleFunc(testTrustPoliciesPath, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "POST")
				assertRequestJSON(t, r, tt.want)
				w.WriteHeader(http.StatusCreated)
				_, _ = fmt.Fprintf(w, `{"id":%q}`, testTrustPolicyID)
			})

			input := required
			tt.input(&input)
			got, _, err := client.AgentTrustPolicies.Create(context.Background(), "acme", testTrustPolicyClusterID, input)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}

			if got.ID != testTrustPolicyID {
				t.Errorf("ID = %q, want %q", got.ID, testTrustPolicyID)
			}
		})
	}
}

func TestAgentTrustPoliciesService_UpdateRequests(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		input AgentTrustPolicyUpdate
		want  string
	}{
		{name: "nothing", want: `{}`},
		{
			name:  "disable",
			input: AgentTrustPolicyUpdate{Enabled: Some(false)},
			want:  `{"enabled":false}`,
		},
		{
			name:  "any IP address and no claim conditions",
			input: AgentTrustPolicyUpdate{AllowedIPAddresses: Null[string](), OIDCClaimConditions: Null[string]()},
			want:  `{"allowed_ip_addresses":null,"oidc_claim_conditions":null}`,
		},
		{
			name:  "remove all permissions and claims",
			input: AgentTrustPolicyUpdate{Permissions: Some([]string{}), OIDCClaims: Some(map[string]any{})},
			want:  `{"permissions":[],"oidc_claims":{}}`,
		},
		{
			name:  "restrict to queues",
			input: AgentTrustPolicyUpdate{AllowedQueueIDs: Some([]string{testTrustPolicyQueueID})},
			want:  `{"allowed_queue_ids":["` + testTrustPolicyQueueID + `"]}`,
		},
		{
			name:  "allow all queues",
			input: AgentTrustPolicyUpdate{AllowAllQueues: Some(true)},
			want:  `{"allow_all_queues":true}`,
		},
		{
			name:  "allow no queues",
			input: AgentTrustPolicyUpdate{AllowAllQueues: Some(false), AllowedQueueIDs: Some([]string{})},
			want:  `{"allow_all_queues":false,"allowed_queue_ids":[]}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)

			server.HandleFunc(testTrustPoliciesPath+"/"+testTrustPolicyID, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "PATCH")
				assertRequestJSON(t, r, tt.want)
				_, _ = fmt.Fprintf(w, `{"id":%q}`, testTrustPolicyID)
			})

			_, _, err := client.AgentTrustPolicies.Update(context.Background(), "acme", testTrustPolicyClusterID, testTrustPolicyID, tt.input)
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
		})
	}
}

func TestAgentTrustPoliciesService_Get(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc(testTrustPoliciesPath+"/"+testTrustPolicyID, func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{"include_deleted": "true"})
		_, _ = fmt.Fprint(w, `{
			"id": "`+testTrustPolicyID+`",
			"name": "GitHub Actions deploy agents",
			"url": "https://api.buildkite.com/v2/organizations/acme/clusters/`+testTrustPolicyClusterID+`/agent-trust-policies/`+testTrustPolicyID+`",
			"web_url": null,
			"cluster_url": "https://api.buildkite.com/v2/organizations/acme/clusters/`+testTrustPolicyClusterID+`",
			"oidc_audience": "urn:buildkite:agent:organization:org-uuid:trust-policy:`+testTrustPolicyID+`",
			"oidc_issuer": "https://token.actions.githubusercontent.com",
			"oidc_subject": "repo:acme/deploy:environment:production",
			"oidc_claims": {"repository_owner_id": "123456", "runner_environment": ["github-hosted"]},
			"oidc_claim_conditions": "claims.ref == \"refs/heads/main\"",
			"permissions": ["run_jobs"],
			"allowed_ip_addresses": null,
			"allow_all_queues": false,
			"allowed_queue_ids": ["`+testTrustPolicyQueueID+`"],
			"enabled": false,
			"signing_keys": {
				"usable": false,
				"fetched_at": "2026-12-07T04:00:00.000Z",
				"expires_at": "2026-12-07T05:00:00.000Z",
				"last_error": "HTTP 500"
			},
			"last_used_at": null,
			"created_at": "2026-12-01T00:00:00.000Z",
			"updated_at": "2026-12-07T04:00:00.000Z",
			"deleted_at": "2026-12-07T04:30:00.123456Z",
			"agent_access_revoked_at": "2026-12-07T04:30:00.123456Z",
			"agent_access_revocation_completed_at": null
		}`)
	})

	got, _, err := client.AgentTrustPolicies.Get(context.Background(), "acme", testTrustPolicyClusterID, testTrustPolicyID, &AgentTrustPolicyGetOptions{IncludeDeleted: true})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	conditions, lastError := `claims.ref == "refs/heads/main"`, "HTTP 500"
	deletedAt := NewTimestamp(time.Date(2026, 12, 7, 4, 30, 0, 123456000, time.UTC))
	want := AgentTrustPolicy{
		ID:                  testTrustPolicyID,
		Name:                "GitHub Actions deploy agents",
		URL:                 "https://api.buildkite.com/v2/organizations/acme/clusters/" + testTrustPolicyClusterID + "/agent-trust-policies/" + testTrustPolicyID,
		ClusterURL:          "https://api.buildkite.com/v2/organizations/acme/clusters/" + testTrustPolicyClusterID,
		OIDCAudience:        "urn:buildkite:agent:organization:org-uuid:trust-policy:" + testTrustPolicyID,
		OIDCIssuer:          "https://token.actions.githubusercontent.com",
		OIDCSubject:         "repo:acme/deploy:environment:production",
		OIDCClaims:          map[string]any{"repository_owner_id": "123456", "runner_environment": []any{"github-hosted"}},
		OIDCClaimConditions: &conditions,
		Permissions:         []string{"run_jobs"},
		AllowAllQueues:      false,
		AllowedQueueIDs:     []string{testTrustPolicyQueueID},
		Enabled:             false,
		SigningKeys: AgentTrustPolicySigningKeys{
			Usable:    false,
			FetchedAt: NewTimestamp(time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)),
			ExpiresAt: NewTimestamp(time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC)),
			LastError: &lastError,
		},
		CreatedAt:            NewTimestamp(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)),
		UpdatedAt:            NewTimestamp(time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)),
		DeletedAt:            deletedAt,
		AgentAccessRevokedAt: deletedAt,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Get diff (-want +got):\n%s", diff)
	}
}

func TestAgentTrustPoliciesService_GetWithoutOptions(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc(testTrustPoliciesPath+"/"+testTrustPolicyID, func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{})
		_, _ = fmt.Fprintf(w, `{"id":%q,"allowed_ip_addresses":"192.0.2.0/24","allow_all_queues":true,"enabled":true}`, testTrustPolicyID)
	})

	got, _, err := client.AgentTrustPolicies.Get(context.Background(), "acme", testTrustPolicyClusterID, testTrustPolicyID, nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	ips := "192.0.2.0/24"
	want := AgentTrustPolicy{ID: testTrustPolicyID, AllowedIPAddresses: &ips, AllowAllQueues: true, Enabled: true}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Get diff (-want +got):\n%s", diff)
	}
}

func TestAgentTrustPoliciesService_List(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	base := "https://api.buildkite.com" + testTrustPoliciesPath
	server.HandleFunc(testTrustPoliciesPath, func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{"after": "opaque+cursor/=", "per_page": "1", "include_deleted": "true"})
		_, _ = fmt.Fprintf(w, `{
			"items": [{"id": %q}],
			"links": {
				"self": "%[2]s?after=opaque%%2Bcursor%%2F%%3D&include_deleted=true&per_page=1",
				"first": "%[2]s?include_deleted=true&per_page=1",
				"prev": "%[2]s?before=prev-cursor&include_deleted=true&per_page=1",
				"next": "%[2]s?after=next-cursor&include_deleted=true&per_page=1"
			}
		}`, testTrustPolicyID, base)
	})

	got, _, err := client.AgentTrustPolicies.List(context.Background(), "acme", testTrustPolicyClusterID, &AgentTrustPoliciesListOptions{
		After: "opaque+cursor/=", PerPage: 1, IncludeDeleted: true,
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	want := AgentTrustPoliciesList{
		Items: []AgentTrustPolicy{{ID: testTrustPolicyID}},
		Links: AgentTrustPoliciesListLinks{
			Self:     AgentTrustPoliciesListLink(base + "?after=opaque%2Bcursor%2F%3D&include_deleted=true&per_page=1"),
			First:    AgentTrustPoliciesListLink(base + "?include_deleted=true&per_page=1"),
			Previous: AgentTrustPoliciesListLink(base + "?before=prev-cursor&include_deleted=true&per_page=1"),
			Next:     AgentTrustPoliciesListLink(base + "?after=next-cursor&include_deleted=true&per_page=1"),
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("List diff (-want +got):\n%s", diff)
	}

	next, err := got.Links.Next.ToOptions()
	if err != nil {
		t.Fatalf("ToOptions: %v", err)
	}

	if diff := cmp.Diff(&AgentTrustPoliciesListOptions{After: "next-cursor", PerPage: 1, IncludeDeleted: true}, next); diff != "" {
		t.Errorf("ToOptions diff (-want +got):\n%s", diff)
	}
}

func TestAgentTrustPoliciesListLink_ToOptionsRejectsInvalidPerPage(t *testing.T) {
	t.Parallel()

	_, err := AgentTrustPoliciesListLink("https://api.buildkite.com/v2/x?per_page=many").ToOptions()
	if err == nil {
		t.Fatal("ToOptions returned nil error, want invalid per_page error")
	}
}

func TestAgentTrustPoliciesService_Delete(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc(testTrustPoliciesPath+"/"+testTrustPolicyID, func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "DELETE")
		w.WriteHeader(http.StatusNoContent)
	})

	resp, err := client.AgentTrustPolicies.Delete(context.Background(), "acme", testTrustPolicyClusterID, testTrustPolicyID)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}
}

func TestAgentTrustPoliciesService_RevokeAgentAccess(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc(testTrustPoliciesPath+"/"+testTrustPolicyID+"/agent-access-revocation", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		if body, _ := io.ReadAll(r.Body); len(body) != 0 {
			t.Errorf("request body = %q, want none", body)
		}

		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintf(w, `{
			"id": %q,
			"deleted_at": "2026-12-07T04:30:00.123456Z",
			"agent_access_revoked_at": "2026-12-07T04:30:01.654321Z",
			"agent_access_revocation_completed_at": null
		}`, testTrustPolicyID)
	})

	got, resp, err := client.AgentTrustPolicies.RevokeAgentAccess(context.Background(), "acme", testTrustPolicyClusterID, testTrustPolicyID)
	if err != nil {
		t.Fatalf("RevokeAgentAccess: %v", err)
	}

	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusAccepted)
	}

	want := AgentTrustPolicyAgentAccessRevocation{
		ID:                   testTrustPolicyID,
		DeletedAt:            NewTimestamp(time.Date(2026, 12, 7, 4, 30, 0, 123456000, time.UTC)),
		AgentAccessRevokedAt: NewTimestamp(time.Date(2026, 12, 7, 4, 30, 1, 654321000, time.UTC)),
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("RevokeAgentAccess diff (-want +got):\n%s", diff)
	}
}
