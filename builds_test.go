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

func TestBuildsService_Cancel(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds/1/cancel", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "PUT")
		_, _ = fmt.Fprint(w, `{
  "id": "1",
  "state": "cancelled"
}`)
	})

	build, err := client.Builds.Cancel(context.Background(), "my-great-org", "sup-keith", "1")
	if err != nil {
		t.Errorf("Cancel returned error: %v", err)
	}

	want := Build{ID: "1", State: "cancelled"}
	if diff := cmp.Diff(build, want); diff != "" {
		t.Errorf("Cancel diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_List(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	builds, _, err := client.Builds.List(context.Background(), nil)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_Get(t *testing.T) {
	t.Parallel()

	buildNumber := "123"
	orgName := "my-great-org"
	pipelineName := "sup-keith"
	requestSlug := fmt.Sprintf("/v2/organizations/%s/pipelines/%s/builds/%s",
		orgName, pipelineName, buildNumber)
	t.Run("returns a build struct with expected id", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				_, _ = fmt.Fprintf(w, `{"id":"%s"}`, buildNumber)
			})

		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, nil)
		if err != nil {
			t.Errorf("Builds.Get (expected id) returned error: %v", err)
		}

		want := Build{ID: buildNumber}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (expected id) diff: (-got +want)\n%s", diff)
		}
	})

	t.Run("excludes jobs when option is set", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		server.HandleFunc(requestSlug, func(w http.ResponseWriter, r *http.Request) {
			testMethod(t, r, "GET")
			if got, want := r.URL.RawQuery, "exclude_jobs=true"; got != want {
				t.Errorf("query = %q, want %q", got, want)
			}
			_, _ = fmt.Fprintf(w, `{"id":"%s"}`, buildNumber)
		})

		opt := &BuildGetOptions{
			BuildsListOptions: BuildsListOptions{
				ExcludeJobs: true,
			},
		}
		_, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, opt)
		if err != nil {
			t.Errorf("Builds.Get (exclude jobs) returned error: %v", err)
		}
	})

	t.Run("returns a build struct with expected job containing a group key", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		expectedGroup := "job_group"
		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				_, _ = fmt.Fprintf(w, `{"id":"%s", "jobs": [ {"group_key": "%s" }]}`,
					buildNumber,
					expectedGroup,
				)
			})

		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, nil)
		if err != nil {
			t.Errorf("Builds.Get (group key) returned error: %v", err)
		}

		want := Build{ID: buildNumber, Jobs: []Job{{GroupKey: expectedGroup}}}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (group key) diff: (-got +want)\n%s", diff)
		}
	})

	t.Run("returns a build struct with expected manual job values", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		jobType := "manual"
		unblockedAt := "2023-01-01T15:00:00.00Z"
		parsedTime := must(time.Parse(BuildKiteDateFormat, unblockedAt))

		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				_, _ = fmt.Fprintf(w, `{"id":"%s", "jobs": [ {"type": "%s", "unblocked_at": "%s" }]}`,
					buildNumber,
					jobType,
					unblockedAt,
				)
			})

		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, nil)
		if err != nil {
			t.Errorf("Builds.Get (manual job) returned error: %v", err)
		}

		want := Build{ID: buildNumber, Jobs: []Job{{Type: jobType, UnblockedAt: NewTimestamp(parsedTime)}}}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (manual job) diff: (-got +want)\n%s", diff)
		}
	})

	t.Run("returns job state counts", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				_, _ = fmt.Fprintf(w, `{"id":"%s", "job_state_counts": {"total": 4, "states": {"passed": 2, "failed": 1, "running": 1}}}`, buildNumber)
			})

		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, nil)
		if err != nil {
			t.Errorf("Builds.Get (job state counts) returned error: %v", err)
		}

		want := Build{
			ID: buildNumber,
			JobStateCounts: &JobStateCounts{
				Total:  4,
				States: map[string]int{"passed": 2, "failed": 1, "running": 1},
			},
		}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (job state counts) diff: (-got +want)\n%s", diff)
		}
	})

	t.Run("includes test engine data when option is set", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				testFormValues(t, r, values{
					"include_test_engine": "true",
				})
				_, _ = fmt.Fprintf(w, `{"id":"%s"}`, buildNumber)
			})

		opt := &BuildGetOptions{
			IncludeTestEngine: true,
		}
		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, opt)
		if err != nil {
			t.Errorf("Builds.Get (include test engine) returned error: %v", err)
		}

		want := Build{ID: buildNumber}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (include test engine) diff: (-got +want)\n%s", diff)
		}
	})

	t.Run("does not include test engine parameter when option is false", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				// Verify that include_test_engine is not in the query parameters
				if r.URL.Query().Get("include_test_engine") != "" {
					t.Errorf("Expected include_test_engine to not be present when false, but got: %s", r.URL.Query().Get("include_test_engine"))
				}
				_, _ = fmt.Fprintf(w, `{"id":"%s"}`, buildNumber)
			})

		opt := &BuildGetOptions{
			IncludeTestEngine: false,
		}
		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, opt)
		if err != nil {
			t.Errorf("Builds.Get (exclude test engine) returned error: %v", err)
		}

		want := Build{ID: buildNumber}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (exclude test engine) diff: (-got +want)\n%s", diff)
		}
	})

	t.Run("filters jobs by single state", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				testFormValues(t, r, values{
					"job_states[]": "failed",
				})
				_, _ = fmt.Fprintf(w, `{"id":"%s", "jobs": [{"id": "job-1", "state": "failed"}]}`, buildNumber)
			})

		opt := &BuildGetOptions{
			JobStates: []string{"failed"},
		}
		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, opt)
		if err != nil {
			t.Errorf("Builds.Get (job_states single) returned error: %v", err)
		}

		want := Build{ID: buildNumber, Jobs: []Job{{ID: "job-1", State: "failed"}}}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (job_states single) diff: (-got +want)\n%s", diff)
		}
	})

	t.Run("filters jobs by multiple states", func(t *testing.T) {
		t.Parallel()

		server, client, teardown := newMockServerAndClient(t)
		t.Cleanup(teardown)

		server.HandleFunc(requestSlug,
			func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				testFormValuesList(t, r, valuesList{
					{"job_states[]", "failed"},
					{"job_states[]", "broken"},
				})
				_, _ = fmt.Fprintf(w, `{"id":"%s", "jobs": [{"id": "job-1", "state": "failed"}, {"id": "job-2", "state": "broken"}]}`, buildNumber)
			})

		opt := &BuildGetOptions{
			JobStates: []string{"failed", "broken"},
		}
		build, _, err := client.Builds.Get(context.Background(), orgName, pipelineName, buildNumber, opt)
		if err != nil {
			t.Errorf("Builds.Get (job_states multiple) returned error: %v", err)
		}

		want := Build{ID: buildNumber, Jobs: []Job{{ID: "job-1", State: "failed"}, {ID: "job-2", State: "broken"}}}
		if diff := cmp.Diff(build, want); diff != "" {
			t.Errorf("Builds.Get (job_states multiple) diff: (-got +want)\n%s", diff)
		}
	})
}

func TestBuildsService_List_by_status(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{
			"state[]": "running",
			"page":    "2",
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	opt := &BuildsListOptions{
		State:       []string{"running"},
		ListOptions: ListOptions{Page: 2},
	}
	builds, _, err := client.Builds.List(context.Background(), opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_List_by_multiple_status(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValuesList(t, r, valuesList{
			{"state[]", "running"},
			{"state[]", "scheduled"},
			{"page", "2"},
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	opt := &BuildsListOptions{
		State:       []string{"running", "scheduled"},
		ListOptions: ListOptions{Page: 2},
	}
	builds, _, err := client.Builds.List(context.Background(), opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_List_by_created_date(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	ts, err := time.Parse(BuildKiteDateFormat, "2016-03-24T01:00:00Z")
	if err != nil {
		t.Fatal(err)
	}

	server.HandleFunc("/v2/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{
			"created_from": "2016-03-24T01:00:00Z",
			"created_to":   "2016-03-24T02:00:00Z",
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"}]`)
	})

	opt := &BuildsListOptions{
		CreatedFrom: ts,
		CreatedTo:   ts.Add(time.Hour),
	}
	builds, _, err := client.Builds.List(context.Background(), opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_ListByOrg(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `[{"id":"123","jobs":[{"id":"job-1","signal":"SIGTERM"},{"id":"job-2","signal":null}]},{"id":"1234"}]`)
	})

	builds, _, err := client.Builds.ListByOrg(context.Background(), "my-great-org", nil)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{
		{
			ID: "123",
			Jobs: []Job{
				{ID: "job-1", Signal: "SIGTERM"},
				{ID: "job-2"},
			},
		},
		{ID: "1234"},
	}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_ListByOrg_branch_commit(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{
			"branch[]": "my-great-branch",
			"commit":   "my-commit-sha1",
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	opt := &BuildsListOptions{
		Branch: []string{"my-great-branch"},
		Commit: "my-commit-sha1",
	}

	builds, _, err := client.Builds.ListByOrg(context.Background(), "my-great-org", opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_ListByOrg_include_paused(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{
			"include_paused": "false",
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	includePaused := false
	opt := &BuildsListOptions{
		IncludePaused: &includePaused,
	}

	builds, _, err := client.Builds.ListByOrg(context.Background(), "my-great-org", opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_ListByOrg_include_paused_unset(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		if _, ok := r.URL.Query()["include_paused"]; ok {
			t.Errorf("expected include_paused to be omitted when unset, got %q", r.URL.RawQuery)
		}
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	builds, _, err := client.Builds.ListByOrg(context.Background(), "my-great-org", &BuildsListOptions{})
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_List_by_multiple_branches(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValuesList(t, r, valuesList{
			{"branch[]", "my-great-branch"},
			{"branch[]", "my-other-great-branch"},
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	opt := &BuildsListOptions{
		Branch: []string{"my-great-branch", "my-other-great-branch"},
	}
	builds, _, err := client.Builds.List(context.Background(), opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_List_with_exclude_jobs(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{
			"exclude_jobs": "true",
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	opt := &BuildsListOptions{
		ExcludeJobs: true,
	}
	builds, _, err := client.Builds.List(context.Background(), opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_List_with_exclude_pipeline(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		testFormValues(t, r, values{
			"exclude_pipeline": "true",
		})
		_, _ = fmt.Fprint(w, `[{"id":"123"},{"id":"1234"}]`)
	})

	opt := &BuildsListOptions{
		ExcludePipeline: true,
	}
	builds, _, err := client.Builds.List(context.Background(), opt)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	want := []Build{{ID: "123"}, {ID: "1234"}}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsService_ListByPipeline(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		_, _ = fmt.Fprint(w, `[
			{"id":"123","branch":"gh-readonly-queue/main/pr-42-abcdef","merge_queue":{"base_branch":"main"},"cancel_reason":"merge_group_destroyed"},
			{"id":"1234","branch":"gh-readonly-queue/main/pr-43-fedcba","merge_queue":null,"cancel_reason":null},
			{"id":"12345","cancel_reason":"user_canceled_via_api"},
			{"id":"123456"}
		]`)
	})

	builds, _, err := client.Builds.ListByPipeline(context.Background(), "my-great-org", "sup-keith", nil)
	if err != nil {
		t.Errorf("Builds.List returned error: %v", err)
	}

	mergeGroupDestroyed := "merge_group_destroyed"
	userCanceledViaAPI := "user_canceled_via_api"
	want := []Build{
		{ID: "123", Branch: "gh-readonly-queue/main/pr-42-abcdef", MergeQueue: &MergeQueue{BaseBranch: "main"}, CancelReason: &mergeGroupDestroyed},
		{ID: "1234", Branch: "gh-readonly-queue/main/pr-43-fedcba"},
		{ID: "12345", CancelReason: &userCanceledViaAPI},
		{ID: "123456"},
	}
	if diff := cmp.Diff(builds, want); diff != "" {
		t.Errorf("Builds.List diff: (-got +want)\n%s", diff)
	}
}

func TestBuildsUnmarshalWebhook(t *testing.T) {
	// payload taken from buildkite services console
	sampleData := `{
  "event": "build.scheduled",
  "build": {
    "id": "foo",
    "url": "https://api.buildkite.com/v2/organizations/org/pipelines/greenpipe/builds/1",
    "web_url": "https://buildkite.com/org/greenpipe/builds/1",
    "number": 1,
    "state": "scheduled",
    "blocked": false,
    "message": "doot",
    "commit": "HEAD",
    "branch": "master",
    "tag": null,
    "source": "ui",
    "author": {
		"username": "foojim",
		"name": "Uhh, Jim",
		"email": "slam@space.jam"
	  },
    "creator": {
      "id": "foo",
      "name": "Uhh, Jim",
      "email": "slam@space.jam",
      "created_at": "2018-03-22 23:13:16 UTC"
    },
    "created_at": "2018-03-25 03:58:14 UTC",
    "scheduled_at": "2018-03-25 03:58:14 UTC"
  }
}`

	type webhookPayload struct {
		Event string
		Build Build
	}

	var payload webhookPayload

	if err := json.Unmarshal([]byte(sampleData), &payload); err != nil {
		t.Fatalf("could not unmarshal: %v", err)
	}
}

func TestBuildService_Create(t *testing.T) {
	t.Parallel()

	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)

	server.HandleFunc("/v2/organizations/my-great-org/pipelines/sup-keith/builds", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "POST")
		_, _ = fmt.Fprint(w, `{"id":"123"}`)
	})

	cb := CreateBuild{
		Commit:  "HEAD",
		Branch:  "main",
		Message: "Hello, world!",
	}
	build, _, err := client.Builds.Create(context.Background(), "my-great-org", "sup-keith", cb)
	if err != nil {
		t.Fatalf("Builds.Create returned error: %v", err)
	}

	want := Build{ID: "123"}
	if diff := cmp.Diff(build, want); diff != "" {
		t.Fatalf("Builds.Create diff: (-got +want)\n%s", diff)
	}
}

func TestJSONUnMarshallBuild(t *testing.T) {
	t.Parallel()

	// a test table of build JSON strings and their expected build struct
	tests := []struct {
		name   string
		json   string
		expect Build
	}{
		{
			name: "basic build with author info",
			json: `{
				"id": "123",
				"state": "running",
				"blocked": false,
				"message": "Hello, world!",
				"commit": "HEAD",
				"branch": "main",
				"source": "ui",
				"author": {
					"username": "foojim",
					"name": "Uhh, Jim",
					"email": "foojim@example.com"
				}
		}`,
			expect: Build{
				ID:      "123",
				State:   "running",
				Blocked: false,
				Message: "Hello, world!",
				Commit:  "HEAD",
				Branch:  "main",
				Source:  "ui",
				Author: Author{
					Email:    "foojim@example.com",
					Name:     "Uhh, Jim",
					Username: "foojim",
				},
			},
		},
		{
			name: "basic build with author email string",
			json: `{
				"id": "123",
				"state": "running",
				"blocked": false,
				"message": "Hello, world!",
				"commit": "HEAD",
				"branch": "main",
				"source": "ui",
				"author": "foojim@example.com"
		}`,
			expect: Build{
				ID:      "123",
				State:   "running",
				Blocked: false,
				Message: "Hello, world!",
				Commit:  "HEAD",
				Branch:  "main",
				Source:  "ui",
				Author: Author{
					Email: "foojim@example.com",
				},
			},
		},
		{
			name: "build with test engine run ids",
			json: `{
				"id": "456",
				"state": "passed",
				"blocked": false,
				"message": "Test run",
				"commit": "abc123",
				"branch": "main",
				"source": "api",
				"test_engine": {
					"runs": [
						{
							"id": "2fd5c15a-a3a6-45ab-b1b2-6ea59616c1cf",
							"suite": {
								"id": "b1c349b6-c7d6-4633-8941-7e615459c03d",
								"slug": "banana"
							}
						}
					]
				}
		}`,
			expect: Build{
				ID:      "456",
				State:   "passed",
				Blocked: false,
				Message: "Test run",
				Commit:  "abc123",
				Branch:  "main",
				Source:  "api",
				TestEngine: &TestEngineProperty{
					Runs: []TestEngineRun{
						{
							ID: "2fd5c15a-a3a6-45ab-b1b2-6ea59616c1cf",
							Suite: TestEngineSuite{
								ID:   "b1c349b6-c7d6-4633-8941-7e615459c03d",
								Slug: "banana",
							},
						},
					},
				},
			},
		},
		{
			name: "build with jobs containing step data",
			json: `{
				"id": "789",
				"state": "running",
				"blocked": false,
				"message": "Build with step data",
				"commit": "def456",
				"branch": "main",
				"source": "api",
				"jobs": [
					{
						"id": "b63254c0-3271-4a98-8270-7cfbd6c2f14e",
						"name": "📦",
						"step": {
							"id": "018c0f56-c87c-47e9-95ee-aa47397b4496",
							"signature": {
								"value": "eyJhbGciOiJFUzI1NiIsImtpZCI6InlvdSBzbHkgZG9nISB5b3UgY2F1Z2h0IG1lIG1vbm9sb2d1aW5nISJ9..m9LBvNgbzmO5JuZ4Bwoheyn7uqLf3TN1EdFwv_l_nMT2qh0_2EVs30SAEc-Ajjkq18MQk3cgU36AodLPl3_hBg",
								"algorithm": "EdDSA",
								"signed_fields": ["command", "env", "matrix", "plugins", "repository_url"]
							}
						}
					}
				]
		}`,
			expect: Build{
				ID:      "789",
				State:   "running",
				Blocked: false,
				Message: "Build with step data",
				Commit:  "def456",
				Branch:  "main",
				Source:  "api",
				Jobs: []Job{
					{
						ID:   "b63254c0-3271-4a98-8270-7cfbd6c2f14e",
						Name: "📦",
						Step: &StepInfo{
							ID: "018c0f56-c87c-47e9-95ee-aa47397b4496",
							Signature: &StepSignature{
								Value:        "eyJhbGciOiJFUzI1NiIsImtpZCI6InlvdSBzbHkgZG9nISB5b3UgY2F1Z2h0IG1lIG1vbm9sb2d1aW5nISJ9..m9LBvNgbzmO5JuZ4Bwoheyn7uqLf3TN1EdFwv_l_nMT2qh0_2EVs30SAEc-Ajjkq18MQk3cgU36AodLPl3_hBg",
								Algorithm:    "EdDSA",
								SignedFields: []string{"command", "env", "matrix", "plugins", "repository_url"},
							},
						},
					},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var b Build
			if err := json.Unmarshal([]byte(test.json), &b); err != nil {
				t.Fatalf("could not unmarshal: %v", err)
			}

			if diff := cmp.Diff(b, test.expect); diff != "" {
				t.Fatalf("Build diff: (-got +want)\n%s", diff)
			}
		})
	}
}
