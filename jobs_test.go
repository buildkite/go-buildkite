package buildkite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestJobsService_ListByBuild(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `{
  "items": [
    {
      "id": "job-1",
      "graphql_id": "Sm9iLS0tam9iLTE=",
      "type": "script",
      "name": ":package: Build",
      "step_key": "build",
      "state": "passed",
      "build_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123",
      "web_url": "https://buildkite.com/my-great-org/sup-keith/builds/123#job-1",
      "log_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log",
      "raw_log_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log.txt",
      "command": "scripts/build.sh",
      "soft_failed": false,
      "exit_status": 0,
      "signal": "SIGTERM",
      "signal_reason": "terminated",
      "artifact_paths": "logs/**/*",
      "agent_query_rules": ["queue=default"],
      "retried": false,
      "retries_count": 0,
      "priority": { "number": 0 },
      "cluster_id": "cluster-1",
      "cluster_url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/cluster-1",
      "cluster_queue_id": "queue-1",
      "cluster_queue_url": "https://api.buildkite.com/v2/organizations/my-great-org/clusters/cluster-1/queues/queue-1"
    }
  ],
  "links": {
    "self": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs?per_page=30",
    "next": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs?after=cursor-1&per_page=30"
  }
}`)
	})

	jobs, _, err := client.Jobs.ListByBuild(context.Background(), "my-great-org", "sup-keith", "123", nil)
	if err != nil {
		t.Errorf("ListByBuild returned error: %v", err)
	}

	exitStatus := 0
	want := JobsList{
		Items: []Job{{
			ID:              "job-1",
			GraphQLID:       "Sm9iLS0tam9iLTE=",
			Type:            "script",
			Name:            ":package: Build",
			StepKey:         "build",
			State:           "passed",
			BuildURL:        "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123",
			WebURL:          "https://buildkite.com/my-great-org/sup-keith/builds/123#job-1",
			LogURL:          "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log",
			RawLogsURL:      "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log.txt",
			Command:         "scripts/build.sh",
			SoftFailed:      false,
			ExitStatus:      &exitStatus,
			Signal:          "SIGTERM",
			SignalReason:    "terminated",
			ArtifactPaths:   "logs/**/*",
			AgentQueryRules: []string{"queue=default"},
			Retried:         false,
			RetriesCount:    0,
			Priority:        &JobPriority{Number: 0},
			ClusterID:       "cluster-1",
			ClusterURL:      "https://api.buildkite.com/v2/organizations/my-great-org/clusters/cluster-1",
			ClusterQueueID:  "queue-1",
			ClusterQueueURL: "https://api.buildkite.com/v2/organizations/my-great-org/clusters/cluster-1/queues/queue-1",
		}},
		Links: JobsListLinks{
			Self: "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs?per_page=30",
			Next: "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs?after=cursor-1&per_page=30",
		},
	}
	if diff := cmp.Diff(jobs, want); diff != "" {
		t.Errorf("ListByBuild diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_ListByBuild_BrokenJob(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `{
  "items": [
    {
      "id": "job-2",
      "type": "script",
      "name": ":rocket: Deploy",
      "step_key": "deploy",
      "state": "broken",
      "broken_reason": "conditional_failed",
      "web_url": "https://buildkite.com/my-great-org/sup-keith/builds/123#job-2",
      "soft_failed": false,
      "retried": false,
      "unblockable": false
    }
  ],
  "links": {
    "self": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs?per_page=30&state[]=broken"
  }
}`)
	})

	jobs, _, err := client.Jobs.ListByBuild(context.Background(), "my-great-org", "sup-keith", "123", &JobsListOptions{State: []string{"broken"}})
	if err != nil {
		t.Errorf("ListByBuild returned error: %v", err)
	}

	want := JobsList{
		Items: []Job{{
			ID:           "job-2",
			Type:         "script",
			Name:         ":rocket: Deploy",
			StepKey:      "deploy",
			State:        "broken",
			BrokenReason: "conditional_failed",
			WebURL:       "https://buildkite.com/my-great-org/sup-keith/builds/123#job-2",
		}},
		Links: JobsListLinks{
			Self: "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs?per_page=30&state[]=broken",
		},
	}
	if diff := cmp.Diff(jobs, want); diff != "" {
		t.Errorf("ListByBuild diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_ListByBuild_TriggerFailedReason(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		fields string
		want   string
	}{
		{"failure", `,"trigger_failed_reason":"Pipeline \"deploy\" does not exist"`, `Pipeline "deploy" does not exist`},
		{"permission", `,"trigger_failed_reason":"Trigger permission denied"`, "Trigger permission denied"},
		{"creator", `,"trigger_failed_reason":"Build creation failed:\ninvalid branch"`, "Build creation failed:\ninvalid branch"},
		{"null", `,"trigger_failed_reason":null`, ""},
		{"absent", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/org/pipelines/pipeline/builds/123/jobs", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				_, _ = fmt.Fprintf(w, `{"items":[{"id":"trigger","type":"trigger","state":"failed"%s}],"links":{}}`, tt.fields)
			})

			jobs, _, err := client.Jobs.ListByBuild(context.Background(), "org", "pipeline", "123", nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(jobs.Items) != 1 {
				t.Fatalf("got %d jobs, want 1", len(jobs.Items))
			}
			if got := jobs.Items[0].TriggerFailedReason; got != tt.want {
				t.Errorf("TriggerFailedReason = %q, want %q", got, tt.want)
			}
			encoded, err := json.Marshal(jobs.Items[0])
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			got, present := fields["trigger_failed_reason"]
			if tt.want == "" {
				if present {
					t.Errorf("empty trigger_failed_reason should be omitted, got %v", got)
				}
			} else if got != tt.want {
				t.Errorf("encoded trigger_failed_reason = %v, want %q", got, tt.want)
			}
		})
	}
}

func TestJobsService_ListByBuild_WithOptions(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValuesList(t, r, valuesList{
			{"state[]", "passed"},
			{"state[]", "failed"},
			{"step_key", "test"},
			{"group_key", "tests"},
			{"include_retried_jobs", "false"},
			{"per_page", "100"},
			{"after", "cursor-1"},
		})
		_, _ = fmt.Fprint(w, `{"items":[],"links":{}}`)
	})

	includeRetriedJobs := false
	opt := &JobsListOptions{
		State:              []string{"passed", "failed"},
		StepKey:            "test",
		GroupKey:           "tests",
		IncludeRetriedJobs: &includeRetriedJobs,
		PerPage:            100,
		After:              "cursor-1",
	}
	_, _, err := client.Jobs.ListByBuild(context.Background(), "my-great-org", "sup-keith", "123", opt)
	if err != nil {
		t.Errorf("ListByBuild returned error: %v", err)
	}
}

func TestJobsListLink_ToOptions(t *testing.T) {
	t.Parallel()

	link := JobsListLink("https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs?state[]=passed&state[]=failed&step_key=test&group_key=tests&include_retried_jobs=false&after=cursor-1&per_page=100")
	opt, err := link.ToOptions()
	if err != nil {
		t.Fatalf("ToOptions returned error: %v", err)
	}

	includeRetriedJobs := false
	want := &JobsListOptions{
		State:              []string{"passed", "failed"},
		StepKey:            "test",
		GroupKey:           "tests",
		IncludeRetriedJobs: &includeRetriedJobs,
		PerPage:            100,
		After:              "cursor-1",
	}
	if diff := cmp.Diff(opt, want); diff != "" {
		t.Errorf("ToOptions diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_GetJob(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `{
  "id": "job-1",
  "graphql_id": "Sm9iLS0tam9iLTE=",
  "type": "script",
  "name": ":package: Build",
  "step_key": "build",
  "state": "passed",
  "build_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123",
  "web_url": "https://buildkite.com/my-great-org/sup-keith/builds/123#job-1",
  "log_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log",
  "raw_log_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log.txt",
  "command": "scripts/build.sh",
  "soft_failed": false,
  "exit_status": 0,
  "signal": "SIGTERM",
  "signal_reason": "terminated",
  "expired_at": "2026-06-03T04:15:41.618Z",
  "matrix": {
    "os": "linux",
    "go": "1.25"
  },
  "retried_by": {
    "id": "user-1",
    "name": "Keith Pitt",
    "email": "keith@buildkite.com"
  }
}`)
	})

	job, _, err := client.Jobs.GetJob(context.Background(), "my-great-org", "sup-keith", "123", "job-1")
	if err != nil {
		t.Errorf("GetJob returned error: %v", err)
	}

	exitStatus := 0
	want := Job{
		ID:           "job-1",
		GraphQLID:    "Sm9iLS0tam9iLTE=",
		Type:         "script",
		Name:         ":package: Build",
		StepKey:      "build",
		State:        "passed",
		BuildURL:     "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123",
		WebURL:       "https://buildkite.com/my-great-org/sup-keith/builds/123#job-1",
		LogURL:       "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log",
		RawLogsURL:   "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log.txt",
		Command:      "scripts/build.sh",
		SoftFailed:   false,
		ExitStatus:   &exitStatus,
		Signal:       "SIGTERM",
		SignalReason: "terminated",
		ExpiredAt:    NewTimestamp(must(time.Parse(BuildKiteDateFormat, "2026-06-03T04:15:41.618Z"))),
		Matrix:       map[string]any{"os": "linux", "go": "1.25"},
		RetriedBy:    &User{ID: "user-1", Name: "Keith Pitt", Email: "keith@buildkite.com"},
	}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("GetJob diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_GetJobByOrg(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/jobs/job-1", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `{
  "id": "job-1",
  "type": "script",
  "name": ":package: Build",
  "state": "passed",
  "build_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123",
  "web_url": "https://buildkite.com/my-great-org/sup-keith/builds/123#job-1",
  "log_url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log",
  "command": "scripts/build.sh",
  "soft_failed": false,
  "exit_status": 0
}`)
	})

	job, _, err := client.Jobs.GetJobByOrg(context.Background(), "my-great-org", "job-1")
	if err != nil {
		t.Errorf("GetJobByOrg returned error: %v", err)
	}

	exitStatus := 0
	want := Job{
		ID:         "job-1",
		Type:       "script",
		Name:       ":package: Build",
		State:      "passed",
		BuildURL:   "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123",
		WebURL:     "https://buildkite.com/my-great-org/sup-keith/builds/123#job-1",
		LogURL:     "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sup-keith/builds/123/jobs/job-1/log",
		Command:    "scripts/build.sh",
		SoftFailed: false,
		ExitStatus: &exitStatus,
	}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("GetJobByOrg diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_UnblockJob(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/unblock", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		_, _ = fmt.Fprint(w, `{
  "id": "awesome-job-id",
  "state": "unblocked"
}`)
	})

	job, _, err := client.Jobs.UnblockJob(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id", nil)
	if err != nil {
		t.Errorf("UnblockJob returned error: %v", err)
	}

	want := Job{ID: "awesome-job-id", State: "unblocked"}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("UnblockJob diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_UnblockJob_SendsFieldsOnlyInBody(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	input := JobUnblockOptions{Fields: map[string]string{"release-notes": "private value"}}

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/unblock", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		if r.URL.RawQuery != "" {
			t.Errorf("query = %q, want empty", r.URL.RawQuery)
		}

		var got JobUnblockOptions
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		if diff := cmp.Diff(got, input); diff != "" {
			t.Errorf("request body diff: (-got +want)\n%s", diff)
		}
		_, _ = fmt.Fprint(w, `{"id": "awesome-job-id", "state": "unblocked"}`)
	})

	if _, _, err := client.Jobs.UnblockJob(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id", &input); err != nil {
		t.Errorf("UnblockJob returned error: %v", err)
	}
}

func TestJobsService_RetryJob(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/retry", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		_, _ = fmt.Fprint(w, `{
  "id": "awesome-job-id",
  "state": "scheduled",
  "retries_count": 1,
  "retried": true
}`)
	})

	job, _, err := client.Jobs.RetryJob(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id")
	if err != nil {
		t.Errorf("RetryJob returned error: %v", err)
	}

	want := Job{ID: "awesome-job-id", State: "scheduled", Retried: true, RetriesCount: 1}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("RetryJob diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_CancelJob(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/cancel", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		if body := must(io.ReadAll(r.Body)); len(body) != 0 {
			t.Errorf("request body = %q, want empty", body)
		}
		_, _ = fmt.Fprint(w, `{
  "id": "awesome-job-id",
  "state": "canceling"
}`)
	})

	job, _, err := client.Jobs.CancelJob(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id")
	if err != nil {
		t.Errorf("CancelJob returned error: %v", err)
	}

	want := Job{ID: "awesome-job-id", State: "canceling"}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("CancelJob diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_CancelJobByOrg(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/jobs/awesome-job-id/cancel", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		if body := must(io.ReadAll(r.Body)); len(body) != 0 {
			t.Errorf("request body = %q, want empty", body)
		}
		_, _ = fmt.Fprint(w, `{
  "id": "awesome-job-id",
  "state": "canceling"
}`)
	})

	job, _, err := client.Jobs.CancelJobByOrg(context.Background(), "my-great-org", "awesome-job-id")
	if err != nil {
		t.Errorf("CancelJobByOrg returned error: %v", err)
	}

	want := Job{ID: "awesome-job-id", State: "canceling"}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("CancelJobByOrg diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_GetJobLog(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `{
  "url": "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sub-keith/builds/awesome-build/jobs/awesome-job-id/log",
  "content": "This is the job's log output",
	"size": 28,
	"header_times": [1563337899810051000,1563337899811015000,1563337905336878000,1563337906589603000,156333791038291900]
}`)
	})

	job, _, err := client.Jobs.GetJobLog(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id")
	if err != nil {
		t.Errorf("GetJobLog returned error: %v", err)
	}

	want := JobLog{
		URL:         "https://api.buildkite.com/v2/organizations/my-great-org/pipelines/sub-keith/builds/awesome-build/jobs/awesome-job-id/log",
		Content:     "This is the job's log output",
		Size:        28,
		HeaderTimes: []int64{1563337899810051000, 1563337899811015000, 1563337905336878000, 1563337906589603000, 156333791038291900},
	}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("GetJobLog diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_DownloadJobLog(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	logBytes := []byte("plain text\n\x1b[31mred\x1b[0m\xff\xfe tail")
	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		if got := r.Header.Get("Accept"); got != "text/plain" {
			t.Errorf("Accept header = %q, want %q", got, "text/plain")
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write(logBytes)
	})

	var buf bytes.Buffer
	_, err := client.Jobs.DownloadJobLog(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id", &buf)
	if err != nil {
		t.Fatalf("DownloadJobLog returned error: %v", err)
	}

	if !bytes.Equal(buf.Bytes(), logBytes) {
		t.Errorf("DownloadJobLog content = %q, want %q", buf.Bytes(), logBytes)
	}
}

func TestJobsService_DownloadJobLogByOrg(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	logBytes := []byte("plain text\n\x1b[31mred\x1b[0m\xff\xfe tail")
	server.HandleFunc("/v2/organizations/my-great-org/jobs/awesome-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		if got := r.Header.Get("Accept"); got != "text/plain" {
			t.Errorf("Accept header = %q, want %q", got, "text/plain")
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write(logBytes)
	})

	var buf bytes.Buffer
	_, err := client.Jobs.DownloadJobLogByOrg(context.Background(), "my-great-org", "awesome-job-id", &buf)
	if err != nil {
		t.Fatalf("DownloadJobLogByOrg returned error: %v", err)
	}

	if !bytes.Equal(buf.Bytes(), logBytes) {
		t.Errorf("DownloadJobLogByOrg content = %q, want %q", buf.Bytes(), logBytes)
	}
}

func TestJobsService_DownloadJobLog_NotFound(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"Not Found"}`)
	})

	var buf bytes.Buffer
	_, err := client.Jobs.DownloadJobLog(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id", &buf)
	if err == nil {
		t.Fatal("DownloadJobLog returned nil error, want error")
	}

	if buf.Len() != 0 {
		t.Errorf("DownloadJobLog wrote %q on error, want empty", buf.Bytes())
	}
}

var errTestWrite = errors.New("write failed")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errTestWrite }

func TestJobsService_DownloadJobLog_WriterErrorReturnsWithoutDraining(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	// Registered after teardown so it runs first and unblocks the handler.
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("first chunk"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})

	done := make(chan error, 1)
	go func() {
		_, err := client.Jobs.DownloadJobLog(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id", failingWriter{})
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, errTestWrite) {
			t.Errorf("DownloadJobLog error = %v, want %v", err, errTestWrite)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("DownloadJobLog did not return after the writer failed")
	}
}

func TestJobsService_JobLogExists(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodHead)
		w.Header().Set("Content-Length", "28")
		w.Header().Set("Accept-Ranges", "bytes")
	})

	exists, resp, err := client.Jobs.JobLogExists(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id")
	if err != nil {
		t.Fatalf("JobLogExists returned error: %v", err)
	}
	if !exists {
		t.Error("JobLogExists returned false, want true")
	}
	if got := resp.Header.Get("Content-Length"); got != "28" {
		t.Errorf("Content-Length = %q, want %q", got, "28")
	}
	if got := resp.Header.Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("Accept-Ranges = %q, want %q", got, "bytes")
	}
}

func TestJobsService_JobLogExists_NotFound(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/missing-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodHead)
		w.WriteHeader(http.StatusNotFound)
	})

	exists, resp, err := client.Jobs.JobLogExists(context.Background(), "my-great-org", "sup-keith", "awesome-build", "missing-job-id")
	if err != nil {
		t.Fatalf("JobLogExists returned error: %v", err)
	}
	if exists {
		t.Error("JobLogExists returned true, want false")
	}
	if resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("response = %#v, want status %d", resp, http.StatusNotFound)
	}
}

func TestJobsService_JobLogExists_ServerError(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodHead)
		w.WriteHeader(http.StatusInternalServerError)
	})

	exists, resp, err := client.Jobs.JobLogExists(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id")
	if err == nil {
		t.Fatal("JobLogExists returned nil error, want an error")
	}
	if exists {
		t.Error("JobLogExists returned true, want false")
	}
	if resp == nil || resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("response = %#v, want status %d", resp, http.StatusInternalServerError)
	}
}

func TestJobsService_GetJobEnvironmentVariables(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	envVars := map[string]string{
		"CI":                              "true",
		"BUILDKITE":                       "true",
		"BUILDKITE_TAG":                   "",
		"BUILDKITE_REPO":                  "git@github.com:my-great-org/my-repo.git",
		"BUILDKITE_BRANCH":                "master",
		"BUILDKITE_COMMIT":                "a65572555600c07c7ee79a2bd909220e1ca5485b",
		"BUILDKITE_JOB_ID":                "bde076a8-bc2c-4fda-9652-10220a56d638",
		"BUILDKITE_COMMAND":               "buildkite-agent pipeline upload",
		"BUILDKITE_MESSAGE":               ":llama:",
		"BUILDKITE_BUILD_ID":              "c4e312cb-e734-4f0a-a5bd-1cac2535c57e",
		"BUILDKITE_BUILD_URL":             "https://buildkite.com/my-great-org/my-pipeline/builds/15",
		"BUILDKITE_AGENT_NAME":            "ci-1",
		"BUILDKITE_BUILD_NUMBER":          "15",
		"BUILDKITE_ORGANIZATION_SLUG":     "my-great-org",
		"BUILDKITE_PIPELINE_SLUG":         "sup-keith",
		"BUILDKITE_PULL_REQUEST":          "false",
		"BUILDKITE_BUILD_CREATOR":         "Keith Pitt",
		"BUILDKITE_REPO_SSH_HOST":         "github.com",
		"BUILDKITE_ARTIFACT_PATHS":        "",
		"BUILDKITE_PIPELINE_PROVIDER":     "github",
		"BUILDKITE_BUILD_CREATOR_EMAIL":   "keith@buildkite.com",
		"BUILDKITE_AGENT_META_DATA_LOCAL": "true",
	}

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/15/jobs/awesome-job-id/env", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		body := map[string]map[string]string{"env": envVars}
		bytes, err := json.Marshal(body)
		if err != nil {
			t.Errorf("json.Marshal(body) returned error: %v", err)
		}

		_, _ = fmt.Fprint(w, string(bytes))
	})

	jobEnvVars, _, err := client.Jobs.GetJobEnvironmentVariables(context.Background(), "my-great-org", "sup-keith", "15", "awesome-job-id")
	if err != nil {
		t.Errorf("GetJobEnvironmentVariables returned error: %v", err)
	}

	want := JobEnvs{EnvironmentVariables: envVars}
	if diff := cmp.Diff(jobEnvVars, want); diff != "" {
		t.Errorf("GetJobLog diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_ReprioritizeJob(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	input := JobReprioritizationOptions{Priority: 10}

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/awesome-build/jobs/awesome-job-id/reprioritize", func(w http.ResponseWriter, r *http.Request) {
		var v JobReprioritizationOptions
		err := json.NewDecoder(r.Body).Decode(&v)
		if err != nil {
			t.Fatalf("Error parsing json body: %v", err)
		}

		testMethod(t, r, "PUT")

		if diff := cmp.Diff(v, input); diff != "" {
			t.Errorf("Request body diff: (-got +want)\n%s", diff)
		}

		_, _ = fmt.Fprint(w, `{
  "id": "awesome-job-id",
  "state": "scheduled",
  "priority": {"number": 10}
}`)
	})

	job, _, err := client.Jobs.ReprioritizeJob(context.Background(), "my-great-org", "sup-keith", "awesome-build", "awesome-job-id", &input)
	if err != nil {
		t.Errorf("ReprioritizeJob returned error: %v", err)
	}

	want := Job{ID: "awesome-job-id", State: "scheduled", Priority: &JobPriority{Number: 10}}
	if diff := cmp.Diff(job, want); diff != "" {
		t.Errorf("ReprioritizeJob diff: (-got +want)\n%s", diff)
	}
}

func TestJobsService_Delete(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/my-great-pipeline-slug/builds/69/jobs/420/log", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "DELETE")
	})

	_, err := client.Jobs.DeleteJobLog(context.Background(), "my-great-org", "my-great-pipeline-slug", "69", "420")
	if err != nil {
		t.Errorf("Jobs.DeleteJobLog returned error: %v", err)
	}
}

func TestJob_PromisedExitStatusJSON(t *testing.T) {
	t.Parallel()

	const payload = `{
  "id": "awesome-job-id",
  "state": "running",
  "promised_exit_status": 1,
  "promised_exit_status_at": "2026-06-03T04:15:41.618Z"
}`

	var job Job
	if err := json.Unmarshal([]byte(payload), &job); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}

	if job.PromisedExitStatus == nil || *job.PromisedExitStatus != 1 {
		t.Errorf("PromisedExitStatus = %v, want 1", job.PromisedExitStatus)
	}
	if job.PromisedExitStatusAt == nil {
		t.Fatal("PromisedExitStatusAt = nil, want a timestamp")
	}
	if got := job.PromisedExitStatusAt.UTC().Format("2006-01-02T15:04:05Z"); got != "2026-06-03T04:15:41Z" {
		t.Errorf("PromisedExitStatusAt = %s, want 2026-06-03T04:15:41Z", got)
	}

	// Absent fields must stay nil (omitempty round-trip).
	var empty Job
	if err := json.Unmarshal([]byte(`{"id":"x","state":"passed"}`), &empty); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}
	if empty.PromisedExitStatus != nil || empty.PromisedExitStatusAt != nil {
		t.Errorf("expected nil promised fields, got %v / %v", empty.PromisedExitStatus, empty.PromisedExitStatusAt)
	}
}

func TestJobPrioritySerialization(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(JobPriority{Number: 0})
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != "{}" {
		t.Fatalf("zero JobPriority JSON = %s, want {} to preserve existing job serialization", encoded)
	}
}

func TestJobsService_GetJobConcurrency(t *testing.T) {
	t.Parallel()

	routes := []struct {
		name string
		path string
		get  func(*Client) (JobConcurrency, *Response, error)
	}{
		{
			name: "build",
			path: "/v2/organizations/my-org/pipelines/my-pipeline/builds/123/jobs/target-id/concurrency",
			get: func(c *Client) (JobConcurrency, *Response, error) {
				return c.Jobs.GetJobConcurrency(context.Background(), "my-org", "my-pipeline", "123", "target-id")
			},
		},
		{
			name: "organization",
			path: "/v2/organizations/my-org/jobs/target-id/concurrency",
			get: func(c *Client) (JobConcurrency, *Response, error) {
				return c.Jobs.GetJobConcurrencyByOrg(context.Background(), "my-org", "target-id")
			},
		},
	}
	limit := 2
	predecessorLimit := 7
	eager, ordered := "eager", "ordered"
	clusterID := "cluster-id"
	group := JobConcurrencyGroup{ID: "group-id", Key: "deploy", Scope: "custom"}
	stepGroup := JobConcurrencyGroup{ID: "step-group-id", Key: "step-key", Scope: "step", ClusterID: &clusterID}
	cases := []struct {
		name  string
		group string
		limit string
		state string
		items string
		want  JobConcurrency
	}{
		{
			name:  "limited with visible predecessors",
			group: `{"id":"group-id","key":"deploy","scope":"custom","cluster_id":null}`,
			limit: "2", state: "limited",
			items: `[
				{"id":"first-job-id","name":"Deploy","state":"limiting","web_url":"https://buildkite.com/my-org/deploy/builds/98#first-job-id","pipeline_name":"Deploy pipeline","build_number":98,"current_state_since":"2026-06-03T04:15:41.618Z","concurrency_limit":7,"concurrency_method":"eager","priority":{"number":-4}},
				{"id":"second-job-id","name":"scripts/deploy.sh","state":"scheduled","web_url":"https://buildkite.com/my-org/other/builds/7#second-job-id","pipeline_name":"Other pipeline","build_number":7,"current_state_since":null,"concurrency_limit":2,"concurrency_method":"ordered","priority":{"number":8}},
				{"id":"historical-job-id","name":"Historical deploy","state":"waiting","web_url":"https://buildkite.com/my-org/deploy/builds/97#historical-job-id","pipeline_name":"Deploy pipeline","build_number":97,"current_state_since":null,"concurrency_limit":null,"concurrency_method":null,"priority":{"number":0}}
			]`,
			want: JobConcurrency{ConcurrencyGroup: &group, ConcurrencyLimit: &limit, State: "limited", JobsAhead: JobConcurrencyJobsAhead{Items: []JobConcurrencyJob{
				{ID: "first-job-id", Name: "Deploy", State: "limiting", WebURL: "https://buildkite.com/my-org/deploy/builds/98#first-job-id", PipelineName: "Deploy pipeline", BuildNumber: 98, CurrentStateSince: NewTimestamp(time.Date(2026, 6, 3, 4, 15, 41, 618000000, time.UTC)), ConcurrencyLimit: &predecessorLimit, ConcurrencyMethod: &eager, Priority: &JobConcurrencyPriority{Number: -4}},
				{ID: "second-job-id", Name: "scripts/deploy.sh", State: "scheduled", WebURL: "https://buildkite.com/my-org/other/builds/7#second-job-id", PipelineName: "Other pipeline", BuildNumber: 7, ConcurrencyLimit: &limit, ConcurrencyMethod: &ordered, Priority: &JobConcurrencyPriority{Number: 8}},
				{ID: "historical-job-id", Name: "Historical deploy", State: "waiting", WebURL: "https://buildkite.com/my-org/deploy/builds/97#historical-job-id", PipelineName: "Deploy pipeline", BuildNumber: 97, Priority: &JobConcurrencyPriority{Number: 0}},
			}}},
		},
		{
			name:  "non-limited retains step configuration",
			group: `{"id":"step-group-id","key":"step-key","scope":"step","cluster_id":"cluster-id"}`,
			limit: "2", state: "running", items: `[]`,
			want: JobConcurrency{ConcurrencyGroup: &stepGroup, ConcurrencyLimit: &limit, State: "running", JobsAhead: JobConcurrencyJobsAhead{Items: []JobConcurrencyJob{}}},
		},
		{
			name: "no concurrency", group: `null`, limit: `null`, state: "scheduled", items: `[]`,
			want: JobConcurrency{State: "scheduled", JobsAhead: JobConcurrencyJobsAhead{Items: []JobConcurrencyJob{}}},
		},
		{
			name:  "first timestamp may be null",
			group: `{"id":"group-id","key":"deploy","scope":"custom","cluster_id":null}`,
			limit: "2", state: "limited",
			items: `[{"id":"waiting-job-id","name":"Wait","state":"waiting","web_url":"https://buildkite.com/my-org/deploy/builds/99#waiting-job-id","pipeline_name":"Deploy pipeline","build_number":99,"current_state_since":null,"concurrency_limit":null,"concurrency_method":null,"priority":{"number":0}}]`,
			want: JobConcurrency{ConcurrencyGroup: &group, ConcurrencyLimit: &limit, State: "limited", JobsAhead: JobConcurrencyJobsAhead{Items: []JobConcurrencyJob{
				{ID: "waiting-job-id", Name: "Wait", State: "waiting", WebURL: "https://buildkite.com/my-org/deploy/builds/99#waiting-job-id", PipelineName: "Deploy pipeline", BuildNumber: 99, Priority: &JobConcurrencyPriority{Number: 0}},
			}}},
		},
		{
			name:  "limited with empty jobs ahead",
			group: `{"id":"group-id","key":"deploy","scope":"custom","cluster_id":null}`,
			limit: "2", state: "limited", items: `[]`,
			want: JobConcurrency{ConcurrencyGroup: &group, ConcurrencyLimit: &limit, State: "limited", JobsAhead: JobConcurrencyJobsAhead{Items: []JobConcurrencyJob{}}},
		},
	}
	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					server, client, teardown := newMockServerAndClient(t)
					t.Cleanup(teardown)
					const notice = "Submission order is not execution order. This is not a complete list of jobs holding up this job because of concurrency limits; an empty list does not establish that there are no blockers."
					payload := fmt.Sprintf(`{"concurrency_group":%s,"concurrency_limit":%s,"state":%q,"jobs_ahead":{"items":%s,"order":["scheduled_at","position","id"],"scope":"subset_of_active_jobs_ahead_within_callers_scope_and_internal_limit","notice":%q}}`, tc.group, tc.limit, tc.state, tc.items, notice)
					server.HandleFunc(route.path, func(w http.ResponseWriter, r *http.Request) {
						testMethod(t, r, "GET")
						if r.URL.RawQuery != "" {
							t.Errorf("unexpected query: %s", r.URL.RawQuery)
						}
						_, _ = fmt.Fprint(w, payload)
					})
					got, resp, err := route.get(client)
					if err != nil {
						t.Fatalf("GetJobConcurrency returned error: %v", err)
					}
					if resp == nil || resp.StatusCode != http.StatusOK {
						t.Fatalf("response = %#v, want status 200", resp)
					}
					want := tc.want
					want.JobsAhead.Order = []string{"scheduled_at", "position", "id"}
					want.JobsAhead.Scope = "subset_of_active_jobs_ahead_within_callers_scope_and_internal_limit"
					want.JobsAhead.Notice = notice
					if diff := cmp.Diff(want, got); diff != "" {
						t.Errorf("GetJobConcurrency diff (-want +got):\n%s", diff)
					}
					// Consumers such as MCP forward this object as JSON: keep nulls and empty arrays.
					encoded, err := json.Marshal(got)
					if err != nil {
						t.Fatal(err)
					}
					var original, roundTrip any
					if err := json.Unmarshal([]byte(payload), &original); err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal(encoded, &roundTrip); err != nil {
						t.Fatal(err)
					}
					if diff := cmp.Diff(original, roundTrip); diff != "" {
						t.Errorf("JSON round-trip diff (-want +got):\n%s", diff)
					}
				})
			}
			for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
				t.Run(fmt.Sprint(status), func(t *testing.T) {
					t.Parallel()
					server, client, teardown := newMockServerAndClient(t)
					t.Cleanup(teardown)
					server.HandleFunc(route.path, func(w http.ResponseWriter, r *http.Request) {
						w.WriteHeader(status)
						_, _ = fmt.Fprint(w, `{"message":"access denied"}`)
					})
					got, resp, err := route.get(client)
					var apiError *ErrorResponse
					if !errors.As(err, &apiError) || apiError.Message != "access denied" {
						t.Fatalf("error = %v, want API access denied error", err)
					}
					if resp == nil || resp.StatusCode != status {
						t.Fatalf("response = %#v, want status %d", resp, status)
					}
					if diff := cmp.Diff(JobConcurrency{}, got); diff != "" {
						t.Errorf("error result diff (-want +got):\n%s", diff)
					}
				})
			}
		})
	}
}
