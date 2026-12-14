package buildkite

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestClusterTokensService_ScopeRequests(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		permissions    Optional[[]string]
		allowAllQueues Optional[bool]
		queueIDs       Optional[[]string]
		want           string
	}{
		{name: "omitted", want: `{}`},
		{
			name:        "no actions",
			permissions: Some([]string{}),
			want:        `{"permissions":[]}`,
		},
		{
			name:           "no queues",
			allowAllQueues: Some(false),
			queueIDs:       Some([]string{}),
			want:           `{"allow_all_queues":false,"allowed_queue_ids":[]}`,
		},
		{
			name:           "restricted queues",
			permissions:    Some([]string{"run_jobs", "upload_artifacts"}),
			allowAllQueues: Some(false),
			queueIDs:       Some([]string{"b7c9bc4f-526f-4c18-a3be-dc854ab75d57"}),
			want:           `{"permissions":["run_jobs","upload_artifacts"],"allow_all_queues":false,"allowed_queue_ids":["b7c9bc4f-526f-4c18-a3be-dc854ab75d57"]}`,
		},
		{
			name:           "all queues and clear bindings",
			allowAllQueues: Some(true),
			queueIDs:       Some([]string{}),
			want:           `{"allow_all_queues":true,"allowed_queue_ids":[]}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)

			server.HandleFunc("/v2/organizations/org/clusters/cluster/tokens", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "POST")
				assertRequestJSON(t, r, tt.want)
				_, _ = fmt.Fprint(w, `{}`)
			})
			server.HandleFunc("/v2/organizations/org/clusters/cluster/tokens/token", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "PATCH")
				assertRequestJSON(t, r, tt.want)
				_, _ = fmt.Fprint(w, `{}`)
			})

			_, _, err := client.ClusterTokens.Create(context.Background(), "org", "cluster", ClusterTokenCreate{
				Permissions: tt.permissions, AllowAllQueues: tt.allowAllQueues, AllowedQueueIDs: tt.queueIDs,
			})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			_, _, err = client.ClusterTokens.Update(context.Background(), "org", "cluster", "token", ClusterTokenUpdate{
				Permissions: tt.permissions, AllowAllQueues: tt.allowAllQueues, AllowedQueueIDs: tt.queueIDs,
			})
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
		})
	}
}

func TestClusterTokensService_ScopeResponses(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		`{}`,
		`{"permissions":[]}`,
		`{"permissions":[],"allow_all_queues":false,"allowed_queue_ids":[]}`,
		`{"permissions":["run_jobs"],"allow_all_queues":true,"allowed_queue_ids":[]}`,
		`{"permissions":["upload_artifacts","run_jobs"],"allow_all_queues":false,"allowed_queue_ids":["b7c9bc4f-526f-4c18-a3be-dc854ab75d57"]}`,
	} {
		t.Run(body, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/org/clusters/cluster/tokens", func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					_, _ = fmt.Fprintf(w, "[%s]", body)
				} else {
					_, _ = fmt.Fprint(w, body)
				}
			})
			server.HandleFunc("/v2/organizations/org/clusters/cluster/tokens/token", func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprint(w, body)
			})

			tokens, _, err := client.ClusterTokens.List(context.Background(), "org", "cluster", nil)
			if err != nil || len(tokens) != 1 {
				t.Fatalf("List: tokens=%v, err=%v", tokens, err)
			}
			got, _, err := client.ClusterTokens.Get(context.Background(), "org", "cluster", "token")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			created, _, err := client.ClusterTokens.Create(context.Background(), "org", "cluster", ClusterTokenCreate{})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			updated, _, err := client.ClusterTokens.Update(context.Background(), "org", "cluster", "token", ClusterTokenUpdate{})
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
			for name, token := range map[string]ClusterToken{"List": tokens[0], "Get": got, "Create": created, "Update": updated} {
				t.Run(name, func(t *testing.T) {
					encoded, err := json.Marshal(token)
					if err != nil {
						t.Fatal(err)
					}
					var fields map[string]json.RawMessage
					if err := json.Unmarshal(encoded, &fields); err != nil {
						t.Fatal(err)
					}
					scopes := make(map[string]json.RawMessage)
					for _, key := range []string{"permissions", "allow_all_queues", "allowed_queue_ids"} {
						if value, ok := fields[key]; ok {
							scopes[key] = value
						}
					}
					assertJSONEqual(t, string(must(json.Marshal(scopes))), body)
				})
			}
		})
	}
}

func TestClusterTokensService_List(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w,
			`
			[
				{
					"id": "38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
					"graphql_id": "Q2x1c3RlclRva2VuLS0tMzhlOGZkYjAtNTJiZi00ZTczLWFkODItY2U5M2NmYmFhNzI0",
					"description": "Development cluster token",
					"url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
					"cluster_url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57",
					"created_at": "2023-06-07T08:01:02.951Z",
					"created_by": {
						"id": "7da07e25-0383-4aff-a7cf-14d1a9aa098f",
						"graphql_id": "VXNlci0tLTdkYTA3ZTI1LTAzODMtNGFmZi1hN2NmLTE0ZDFhOWFhMDk4Zg==",
						"name": "Joe Smith",
						"email": "jsmith@example.com",
						"avatar_url": "https://www.gravatar.com/avatar/593nf93m405mf744n3kg9456jjph9grt4",
						"created_at": "2023-02-20T03:00:05.824Z"
					},
					"allowed_ip_addresses": "99.26.83.126/24 220.189.137.145/32"
				},
				{
					"id": "218baae1-3e70-44f4-9d52-2e578536693e",
					"graphql_id": "Q2x1c3RlclRva2VuLS0tMjE4YmFhZTEtM2U3MC00NGY0LTlkNTItMmU1Nzg1MzY2OTNl",
					"description": "Test cluster token",
					"url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/218baae1-3e70-44f4-9d52-2e578536693e",
					"cluster_url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57",
					"created_at": "2023-06-07T08:05:00.755Z",
					"created_by": {
						"id": "7da07e25-0383-4aff-a7cf-14d1a9aa098f",
						"graphql_id": "VXNlci0tLTdkYTA3ZTI1LTAzODMtNGFmZi1hN2NmLTE0ZDFhOWFhMDk4Zg==",
						"name": "Joe Smith",
						"email": "jsmith@example.com",
						"avatar_url": "https://www.gravatar.com/avatar/593nf93m405mf744n3kg9456jjph9grt4",
						"created_at": "2023-02-20T03:00:05.824Z"
					}
				}
			]`)
	})

	tokens, _, err := client.ClusterTokens.List(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", nil)
	if err != nil {
		t.Errorf("TestClusterTokens.List returned error: %v", err)
	}

	developmentTokenCreatedAt := must(time.Parse(BuildKiteDateFormat, "2023-06-07T08:01:02.951Z"))
	testTokenCreatedAt := must(time.Parse(BuildKiteDateFormat, "2023-06-07T08:05:00.755Z"))
	userCreatedAt := must(time.Parse(BuildKiteDateFormat, "2023-02-20T03:00:05.824Z"))

	clusterCreator := ClusterCreator{
		ID:        "7da07e25-0383-4aff-a7cf-14d1a9aa098f",
		GraphQLID: "VXNlci0tLTdkYTA3ZTI1LTAzODMtNGFmZi1hN2NmLTE0ZDFhOWFhMDk4Zg==",
		Name:      "Joe Smith",
		Email:     "jsmith@example.com",
		AvatarURL: "https://www.gravatar.com/avatar/593nf93m405mf744n3kg9456jjph9grt4",
		CreatedAt: NewTimestamp(userCreatedAt),
	}

	want := []ClusterToken{
		{
			ID:                 "38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
			GraphQLID:          "Q2x1c3RlclRva2VuLS0tMzhlOGZkYjAtNTJiZi00ZTczLWFkODItY2U5M2NmYmFhNzI0",
			Description:        "Development cluster token",
			URL:                "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
			ClusterURL:         "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57",
			CreatedAt:          NewTimestamp(developmentTokenCreatedAt),
			CreatedBy:          clusterCreator,
			AllowedIPAddresses: "99.26.83.126/24 220.189.137.145/32",
		},
		{
			ID:          "218baae1-3e70-44f4-9d52-2e578536693e",
			GraphQLID:   "Q2x1c3RlclRva2VuLS0tMjE4YmFhZTEtM2U3MC00NGY0LTlkNTItMmU1Nzg1MzY2OTNl",
			Description: "Test cluster token",
			URL:         "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/218baae1-3e70-44f4-9d52-2e578536693e",
			ClusterURL:  "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57",
			CreatedAt:   NewTimestamp(testTokenCreatedAt),
			CreatedBy:   clusterCreator,
		},
	}

	if diff := cmp.Diff(tokens, want); diff != "" {
		t.Errorf("TestClusterTokens.List diff: (-got +want)\n%s", diff)
	}
}

func TestClusterTokensService_Get(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/38e8fdb0-52bf-4e73-ad82-ce93cfbaa724", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w,
			`
			{
				"id": "38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
				"graphql_id": "Q2x1c3RlclRva2VuLS0tMzhlOGZkYjAtNTJiZi00ZTczLWFkODItY2U5M2NmYmFhNzI0",
				"description": "Development cluster token",
				"url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
				"cluster_url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57",
				"created_at": "2023-06-07T08:01:02.951Z",
				"created_by": {
					"id": "7da07e25-0383-4aff-a7cf-14d1a9aa098f",
					"graphql_id": "VXNlci0tLTdkYTA3ZTI1LTAzODMtNGFmZi1hN2NmLTE0ZDFhOWFhMDk4Zg==",
					"name": "Joe Smith",
					"email": "jsmith@example.com",
					"avatar_url": "https://www.gravatar.com/avatar/593nf93m405mf744n3kg9456jjph9grt4",
					"created_at": "2023-02-20T03:00:05.824Z"
				},
				"allowed_ip_addresses": "99.26.83.126/24 220.189.137.145/32"
			}`)
	})

	token, _, err := client.ClusterTokens.Get(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", "38e8fdb0-52bf-4e73-ad82-ce93cfbaa724")
	if err != nil {
		t.Errorf("TestClusterTokens.Get returned error: %v", err)
	}

	developmentTokenCreatedAt := must(time.Parse(BuildKiteDateFormat, "2023-06-07T08:01:02.951Z"))
	userCreatedAt := must(time.Parse(BuildKiteDateFormat, "2023-02-20T03:00:05.824Z"))

	clusterCreator := ClusterCreator{
		ID:        "7da07e25-0383-4aff-a7cf-14d1a9aa098f",
		GraphQLID: "VXNlci0tLTdkYTA3ZTI1LTAzODMtNGFmZi1hN2NmLTE0ZDFhOWFhMDk4Zg==",
		Name:      "Joe Smith",
		Email:     "jsmith@example.com",
		AvatarURL: "https://www.gravatar.com/avatar/593nf93m405mf744n3kg9456jjph9grt4",
		CreatedAt: NewTimestamp(userCreatedAt),
	}

	want := ClusterToken{
		ID:                 "38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
		GraphQLID:          "Q2x1c3RlclRva2VuLS0tMzhlOGZkYjAtNTJiZi00ZTczLWFkODItY2U5M2NmYmFhNzI0",
		Description:        "Development cluster token",
		URL:                "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/38e8fdb0-52bf-4e73-ad82-ce93cfbaa724",
		ClusterURL:         "https://api.buildkite.com/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57",
		CreatedAt:          NewTimestamp(developmentTokenCreatedAt),
		CreatedBy:          clusterCreator,
		AllowedIPAddresses: "99.26.83.126/24 220.189.137.145/32",
	}

	if diff := cmp.Diff(token, want); diff != "" {
		t.Errorf("TestClusterTokens.Get diff: (-got +want)\n%s", diff)
	}
}

func TestClusterTokensService_Create(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	expiresAt := must(time.Parse(BuildKiteDateFormat, "2026-11-01T09:30:00Z"))
	input := ClusterTokenCreate{
		Description: "Development 2 cluster token",
		ExpiresAt:   NewTimestamp(expiresAt),
	}

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "POST")
		assertRequestJSON(t, r, `{"description":"Development 2 cluster token","expires_at":"2026-11-01T09:30:00Z"}`)

		_, _ = fmt.Fprint(w,
			`
			{
				"id": "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
				"description": "Development 2 cluster token",
				"expires_at": "2026-11-01T09:30:00.000Z"
			}`)
	})

	token, _, err := client.ClusterTokens.Create(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", input)
	if err != nil {
		t.Errorf("TestClusterTokens.Create returned error: %v", err)
	}

	want := ClusterToken{
		ID:          "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
		Description: "Development 2 cluster token",
		ExpiresAt:   NewTimestamp(expiresAt),
	}
	if diff := cmp.Diff(token, want); diff != "" {
		t.Errorf("TestClusterTokens.Create diff: (-got +want)\n%s", diff)
	}
}

func TestClusterTokensService_CreateWithoutExpiry(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "POST")
		assertRequestJSON(t, r, `{"description":"Development 2 cluster token"}`)

		_, _ = fmt.Fprint(w, `{"description": "Development 2 cluster token"}`)
	})

	_, _, err := client.ClusterTokens.Create(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", ClusterTokenCreate{Description: "Development 2 cluster token"})
	if err != nil {
		t.Errorf("TestClusterTokens.Create returned error: %v", err)
	}
}

func TestClusterTokensService_Update(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/9cb33339-1c4a-4020-9aeb-3319b2e1f054", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PATCH")
		assertRequestJSON(t, r, `{"description":"Development 1 agent token"}`)

		_, _ = fmt.Fprint(w,
			`
			{
				"id": "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
				"description" : "Development 1 agent token"
			}`)
	})

	tokenUpdate := ClusterTokenUpdate{Description: Some("Development 1 agent token")}

	got, _, err := client.ClusterTokens.Update(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", "9cb33339-1c4a-4020-9aeb-3319b2e1f054", tokenUpdate)
	if err != nil {
		t.Errorf("TestClusterTokens.Update returned error: %v", err)
	}

	want := ClusterToken{
		ID:          "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
		Description: "Development 1 agent token",
	}

	if diff := cmp.Diff(got, want); diff != "" {
		t.Errorf("TestClusterTokens.Update diff: (-got +want)\n%s", diff)
	}
}

func TestClusterTokensService_UpdateClearsAllowedIPAddresses(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/9cb33339-1c4a-4020-9aeb-3319b2e1f054", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PATCH")
		assertRequestJSON(t, r, `{"allowed_ip_addresses":""}`)

		_, _ = fmt.Fprint(w,
			`
			{
				"id": "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
				"allowed_ip_addresses" : ""
			}`)
	})

	got, _, err := client.ClusterTokens.Update(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", "9cb33339-1c4a-4020-9aeb-3319b2e1f054", ClusterTokenUpdate{
		AllowedIPAddresses: Some(""),
	})
	if err != nil {
		t.Errorf("TestClusterTokens.Update returned error: %v", err)
	}

	if got.AllowedIPAddresses != "" {
		t.Errorf("AllowedIPAddresses = %q, want empty string", got.AllowedIPAddresses)
	}
}

func TestClusterTokensService_Delete(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/9cb33339-1c4a-4020-9aeb-3319b2e1f054", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "DELETE")
	})

	_, err := client.ClusterTokens.Delete(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", "9cb33339-1c4a-4020-9aeb-3319b2e1f054")
	if err != nil {
		t.Errorf("TestClusterTokens.Delete returned error: %v", err)
	}
}

func TestClusterTokensService_RevokeAgentAccess(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens/9cb33339-1c4a-4020-9aeb-3319b2e1f054/agent-access-revocation", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		if body, _ := io.ReadAll(r.Body); len(body) != 0 {
			t.Errorf("request body = %q, want none", body)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprint(w, `{
			"id": "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
			"revoked_at": "2026-12-07T04:30:00.123456Z",
			"agent_access_revoked_at": "2026-12-07T04:30:01.654321Z",
			"agent_access_revocation_completed_at": null
		}`)
	})

	got, resp, err := client.ClusterTokens.RevokeAgentAccess(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", "9cb33339-1c4a-4020-9aeb-3319b2e1f054")
	if err != nil {
		t.Fatalf("RevokeAgentAccess returned error: %v", err)
	}

	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusAccepted)
	}

	want := ClusterTokenAgentAccessRevocation{
		ID:                   "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
		RevokedAt:            NewTimestamp(time.Date(2026, 12, 7, 4, 30, 0, 123456000, time.UTC)),
		AgentAccessRevokedAt: NewTimestamp(time.Date(2026, 12, 7, 4, 30, 1, 654321000, time.UTC)),
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("RevokeAgentAccess diff (-want +got):\n%s", diff)
	}
}

func TestClusterTokensService_ListIncludeRevoked(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/clusters/b7c9bc4f-526f-4c18-a3be-dc854ab75d57/tokens", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{"include_revoked": "true", "page": "2"})
		_, _ = fmt.Fprint(w, `[{
			"id": "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
			"revoked_at": "2026-12-07T04:30:00Z",
			"agent_access_revoked_at": "2026-12-07T04:30:00Z",
			"agent_access_revocation_completed_at": "2026-12-07T04:35:00Z"
		}]`)
	})

	got, _, err := client.ClusterTokens.List(context.Background(), "my-great-org", "b7c9bc4f-526f-4c18-a3be-dc854ab75d57", &ClusterTokensListOptions{
		ListOptions:    ListOptions{Page: 2},
		IncludeRevoked: true,
	})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}

	revokedAt := NewTimestamp(time.Date(2026, 12, 7, 4, 30, 0, 0, time.UTC))
	want := []ClusterToken{{
		ID:                               "9cb33339-1c4a-4020-9aeb-3319b2e1f054",
		RevokedAt:                        revokedAt,
		AgentAccessRevokedAt:             revokedAt,
		AgentAccessRevocationCompletedAt: NewTimestamp(time.Date(2026, 12, 7, 4, 35, 0, 0, time.UTC)),
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("List diff (-want +got):\n%s", diff)
	}
}
