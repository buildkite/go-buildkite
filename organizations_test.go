package buildkite

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestOrganizationsService_List(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	orgs, _, err := client.Organizations.List(context.Background(), nil)
	if err != nil {
		t.Errorf("Organizations.List returned error: %v", err)
	}

	want := []Organization{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(orgs, want); diff != "" {
		t.Errorf("Organizations.List diff: (-got +want)\n%s", diff)
	}
}

func TestOrganizationsService_Get(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/babelstoemp", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `{"id":"123"}`)
	})

	org, _, err := client.Organizations.Get(context.Background(), "babelstoemp")
	if err != nil {
		t.Errorf("Organizations.Get returned error: %v", err)
	}

	want := Organization{ID: "123"}
	if diff := cmp.Diff(org, want); diff != "" {
		t.Errorf("Organizations.Get diff: (-got +want)\n%s", diff)
	}
}

func TestOrganizationsService_GetHostedAgentLimits(t *testing.T) {
	t.Parallel()

	payload, err := os.ReadFile("testdata/hosted_agent_limits.json")
	if err != nil {
		t.Fatal(err)
	}
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/example/hosted-agent-limits", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = w.Write(payload)
	})

	got, _, err := client.Organizations.GetHostedAgentLimits(t.Context(), "example")
	if err != nil {
		t.Fatal(err)
	}
	ptr := func(n int) *int { return &n }
	want := HostedAgentLimits{
		Status:      "available",
		ObservedAt:  NewTimestamp(time.Date(2026, 12, 22, 10, 15, 30, 0, time.UTC)),
		Source:      "plan_with_overrides",
		Limits:      &HostedAgentLimitValues{Concurrency: ptr(0), VCPUs: ptr(32), MemoryGB: ptr(40)},
		UnsetLimits: []string{"vcpu_minutes"},
		PlatformLimits: map[string]HostedAgentLimitValues{
			"linux_amd64": {VCPUs: ptr(20), MemoryGB: ptr(40), VCPUMinutes: ptr(2000)},
			"linux_arm64": {Concurrency: ptr(3), VCPUs: ptr(8), MemoryGB: ptr(30), VCPUMinutes: ptr(0)},
		},
		AllowedInstanceShapes: []string{"LINUX_AMD64_2X4", "LINUX_ARM64_4X16"},
		DailyUsage: &HostedAgentDailyUsageLinks{
			HostedJobs:             "https://api.buildkite.com/v2/organizations/example/usages/hosted_jobs",
			HostedConcurrentAgents: "https://api.buildkite.com/v2/organizations/example/usages/hosted_concurrent_agents",
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("hosted agent limits mismatch (-want +got):\n%s", diff)
	}
}

func TestOrganizationsService_GetHostedAgentLimits_NotApplicable(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/example/hosted-agent-limits", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"status":"not_applicable","observed_at":"2026-12-22T10:15:30.000Z"}`)
	})
	got, _, err := client.Organizations.GetHostedAgentLimits(t.Context(), "example")
	if err != nil {
		t.Fatal(err)
	}
	want := HostedAgentLimits{Status: "not_applicable", ObservedAt: NewTimestamp(time.Date(2026, 12, 22, 10, 15, 30, 0, time.UTC))}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("hosted agent limits mismatch (-want +got):\n%s", diff)
	}
}
