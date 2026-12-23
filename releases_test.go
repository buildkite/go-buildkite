package buildkite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

const releaseTestID = "019a1dd8-a49b-70c5-99b8-b8f9f0ed6824"
const releaseTestTag = " 2026.11-RC1/候補 "

// Fixtures follow the API contract, including required nulls and omitted fields.
const releaseResourceJSON = `{"id":"resource-id","graphql_id":"opaque-resource","name":"checkout-blue","deployable":{"id":"deployable-id","graphql_id":"opaque-deployable","name":"service"},"labels":{"region":"au","empty":"","space":" "},"url":"https://api.example/resource","id_url":"https://api.example/resource-id","created_at":"2026-09-20T01:02:03Z","archived_at":"2026-09-21T01:02:03Z"}`
const releaseTestDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
const releaseDeployableJSON = `{"id":"deployable-id","graphql_id":"opaque-deployable","name":"service","type":"oci_image","url":"https://api.example/deployable","id_url":"https://api.example/deployable-id","created_at":"2026-09-20T01:02:03Z","archived_at":null}`
const releaseVersionJSON = `{"id":"version-id","graphql_id":"opaque-version","type":"oci_image","digest":"` + releaseTestDigest + `","tag":"` + releaseTestTag + `","source_url":null,"source_build":null,"pull_requests":[{"url":"https://github.com/acme/api/pull/12","provider":"github","repository_url":"https://github.com/acme/api","id":"12"},{"url":"https://example.com/pr/2"}],"created_by":null,"url":"https://api.example/version","id_url":"https://api.example/version-id","created_at":"2026-09-20T01:02:03Z","yanked":false,"yanked_at":null,"yank_reason":null}`
const releaseStatusJSON = `{"resource":"checkout-blue","resource_id":"resource-id","active_version_id":"version-id","first_seen_at":"2026-09-20T01:02:03Z","last_seen_at":"2026-09-21T01:02:03Z","sequence":9007199254740993}`
const releaseObservationJSON = `{"id":"observation-id","graphql_id":"opaque-observation","resource":"checkout-blue","resource_id":"resource-id","sequence":9007199254740993,"event_id":"` + releaseTestID + `","type":"ResourceVersionObserved","version_id":"version-id","occurred_at":"2026-09-20T01:02:03Z","recorded_at":"2026-09-20T01:03:04Z"}`

func releaseTestPage(item string) string {
	return `{"items":[` + item + `],"links":{"self":"https://api.example/self","first":"https://api.example/first","prev":"https://api.example/prev","next":"https://api.example/next?after=opaque%2Bcursor"}}`
}

var (
	releaseCreatedAt        = NewTimestamp(time.Date(2026, 9, 20, 1, 2, 3, 0, time.UTC))
	releaseLaterAt          = NewTimestamp(time.Date(2026, 9, 21, 1, 2, 3, 0, time.UTC))
	releaseRecordedAt       = NewTimestamp(time.Date(2026, 9, 20, 1, 3, 4, 0, time.UTC))
	releaseTag              = releaseTestTag
	releaseDigest           = releaseTestDigest
	releaseVersionID        = "version-id"
	releaseSequence   int64 = 9007199254740993
	releaseResource         = ReleaseResource{
		ID: "resource-id", GraphQLID: "opaque-resource", Name: "checkout-blue",
		Deployable: ReleaseDeployableSummary{ID: "deployable-id", GraphQLID: "opaque-deployable", Name: "service"},
		Labels:     map[string]string{"region": "au", "empty": "", "space": " "},
		URL:        "https://api.example/resource", IDURL: "https://api.example/resource-id",
		CreatedAt: releaseCreatedAt, ArchivedAt: releaseLaterAt,
	}
	releaseDeployable = ReleaseDeployable{
		ID: "deployable-id", GraphQLID: "opaque-deployable", Name: "service", Type: ReleaseDeployableTypeOCIImage,
		URL: "https://api.example/deployable", IDURL: "https://api.example/deployable-id", CreatedAt: releaseCreatedAt,
	}
	releaseVersion = ReleaseDeployableVersion{
		ID: "version-id", GraphQLID: "opaque-version", Type: ReleaseDeployableTypeOCIImage, Digest: &releaseDigest, Tag: &releaseTag,
		PullRequests: []ReleasePullRequest{
			{URL: "https://github.com/acme/api/pull/12", Provider: "github", RepositoryURL: "https://github.com/acme/api", ID: "12"},
			{URL: "https://example.com/pr/2"},
		},
		URL: "https://api.example/version", IDURL: "https://api.example/version-id", CreatedAt: releaseCreatedAt,
	}
	releaseStatus = ReleaseResourceStatus{
		Resource: "checkout-blue", ResourceID: "resource-id", ActiveVersionID: &releaseVersionID,
		FirstSeenAt: releaseCreatedAt, LastSeenAt: releaseLaterAt, Sequence: &releaseSequence,
	}
	releaseObservation = ReleaseResourceObservation{
		ID: "observation-id", GraphQLID: "opaque-observation", Resource: "checkout-blue", ResourceID: "resource-id",
		Sequence: 9007199254740993, EventID: releaseTestID, Type: ReleaseResourceVersionObserved, VersionID: "version-id",
		OccurredAt: releaseCreatedAt, RecordedAt: releaseRecordedAt,
	}
	releaseLinks = ReleasePageLinks{
		Self: "https://api.example/self", First: "https://api.example/first",
		Previous: "https://api.example/prev", Next: "https://api.example/next?after=opaque%2Bcursor",
	}
)

func assertReleaseResponse(t *testing.T, got, want any, fixture string) {
	t.Helper()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("response diff (-want +got):\n%s", diff)
	}
	assertJSONEqual(t, string(must(json.Marshal(got))), fixture)
}

func TestReleasesService_ListResources(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/releases/resources", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		testFormValues(t, r, values{
			"after": "opaque+cursor/=", "per_page": "25", "label[region]": "au +", "label[empty]": "",
			"q": "blue%_+", "archived": "false", "deployable": "service",
		})
		_, _ = fmt.Fprint(w, releaseTestPage(releaseResourceJSON))
	})
	archived := false
	got, _, err := client.Releases.ListResources(context.Background(), "acme", &ReleasesResourceListOptions{
		ReleasesListOptions: ReleasesListOptions{After: "opaque+cursor/=", PerPage: 25},
		Query:               "blue%_+",
		Archived:            &archived,
		Deployable:          "service",
		Label:               ReleaseLabelFilters{"region": "au +", "empty": ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := ReleasesPage[ReleaseResource]{Items: []ReleaseResource{releaseResource}, Links: releaseLinks}
	assertReleaseResponse(t, got, want, releaseTestPage(releaseResourceJSON))
}

func TestReleasesService_ListResourcesByDeployableID(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/releases/resources", func(w http.ResponseWriter, r *http.Request) {
		testFormValues(t, r, values{"deployable_id": releaseTestID})
		_, _ = fmt.Fprint(w, releaseTestPage(""))
	})
	_, _, err := client.Releases.ListResources(context.Background(), "acme", &ReleasesResourceListOptions{DeployableID: releaseTestID})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReleasesService_ListDashboards(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	page := releaseTestPage(`{
		"id":"dashboard-id","name":"East & West",
		"layout":{"rows":[["widget-id"]],"widgets":{"widget-id":{"type":"resources","span":2,"labels":[]}}},
		"filters":[{"key":"region","operator":"is","values":["east","west"]}],
		"url":"https://api.example/dashboard","web_url":"https://example.com/dashboard",
		"created_at":"2026-09-20T01:02:03Z","updated_at":"2026-09-21T01:02:03Z"
	}`)
	server.HandleFunc("/v2/organizations/acme/dashboards", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		testFormValues(t, r, values{"q": "East & West", "before": "prior+cursor", "per_page": "7"})
		_, _ = fmt.Fprint(w, page)
	})
	got, _, err := client.Releases.ListDashboards(context.Background(), "acme", &ReleasesDashboardListOptions{
		ReleasesListOptions: ReleasesListOptions{Before: "prior+cursor", PerPage: 7},
		Query:               "East & West",
	})
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, string(must(json.Marshal(got))), page)
}

func TestReleasesService_DashboardByID(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	const path = "/v2/organizations/acme/dashboards"
	const byID = path + "/by-id/" + releaseTestID
	const dashboard = `{"id":"` + releaseTestID + `","name":"East","layout":{"rows":[],"widgets":{}},"filters":[]}`
	server.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		assertRequestJSON(t, r, `{"name":"East"}`)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, dashboard)
	})
	server.HandleFunc("GET "+byID, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, dashboard)
	})
	server.HandleFunc("PATCH "+byID, func(w http.ResponseWriter, r *http.Request) {
		assertRequestJSON(t, r, `{"layout":{"rows":[],"widgets":{}},"filters":[]}`)
		_, _ = fmt.Fprint(w, dashboard)
	})
	server.HandleFunc("DELETE "+byID, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	ctx := context.Background()
	created, _, err := client.Releases.CreateDashboard(ctx, "acme", ReleaseDashboardCreate{Name: "East"})
	if err != nil || created.ID != releaseTestID {
		t.Fatalf("created=%+v, error=%v", created, err)
	}
	ref := ReleaseDashboardRef{ID: created.ID}
	got, _, err := client.Releases.GetDashboard(ctx, "acme", ref)
	if err != nil || got.Name != "East" {
		t.Fatalf("dashboard=%+v, error=%v", got, err)
	}
	updated, _, err := client.Releases.UpdateDashboard(ctx, "acme", ref, ReleaseDashboardUpdate{
		Layout: &got.Layout, Filters: Some([]ReleaseDashboardLabelCondition{}),
	})
	if err != nil || updated.Filters == nil {
		t.Fatalf("updated=%+v, error=%v", updated, err)
	}
	resp, err := client.Releases.DeleteDashboard(ctx, "acme", ref)
	if err != nil || resp == nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("response=%v, error=%v", resp, err)
	}
}

func TestReleasesService_GetResource(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		ref  ReleaseResourceRef
		path string
	}{
		{name: "UUID-shaped name", ref: ReleaseResourceRef{Name: releaseTestID}, path: "releases/resources/" + releaseTestID},
		{name: "ID", ref: ReleaseResourceRef{ID: releaseTestID}, path: "releases/resources/by-id/" + releaseTestID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/"+tt.path, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodGet)
				_, _ = fmt.Fprint(w, releaseResourceJSON)
			})
			got, _, err := client.Releases.GetResource(context.Background(), "acme", tt.ref)
			if err != nil {
				t.Fatal(err)
			}
			assertReleaseResponse(t, got, releaseResource, releaseResourceJSON)
		})
	}
}

func TestReleasesService_GetResourceStatus(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		ref  ReleaseResourceRef
		path string
		body string
		want ReleaseResourceStatus
	}{
		{name: "observed", ref: ReleaseResourceRef{Name: "checkout-blue"}, path: "releases/resources/checkout-blue/status", body: releaseStatusJSON, want: releaseStatus},
		{
			name: "never observed", ref: ReleaseResourceRef{ID: releaseTestID}, path: "releases/resources/by-id/" + releaseTestID + "/status",
			body: `{"resource":"checkout-blue","resource_id":"resource-id","active_version_id":null,"first_seen_at":null,"last_seen_at":null,"sequence":null}`,
			want: ReleaseResourceStatus{Resource: "checkout-blue", ResourceID: "resource-id"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/"+tt.path, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodGet)
				_, _ = fmt.Fprint(w, tt.body)
			})
			got, _, err := client.Releases.GetResourceStatus(context.Background(), "acme", tt.ref)
			if err != nil {
				t.Fatal(err)
			}
			assertReleaseResponse(t, got, tt.want, tt.body)
		})
	}
}

func TestReleasesService_ListResourceObservations(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		opt   *ReleasesResourceObservationListOptions
		query values
	}{
		{
			name:  "one Resource",
			opt:   &ReleasesResourceObservationListOptions{ReleasesListOptions: ReleasesListOptions{Before: "prior"}, Resource: "checkout-blue", Type: ReleaseResourceVersionObserved},
			query: values{"before": "prior", "resource": "checkout-blue", "type": "ResourceVersionObserved"},
		},
		{name: "Resource ID", opt: &ReleasesResourceObservationListOptions{ResourceID: releaseTestID}, query: values{"resource_id": releaseTestID}},
		{name: "every Resource", query: values{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/releases/observations", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodGet)
				testFormValues(t, r, tt.query)
				_, _ = fmt.Fprint(w, releaseTestPage(releaseObservationJSON))
			})
			got, _, err := client.Releases.ListResourceObservations(context.Background(), "acme", tt.opt)
			if err != nil {
				t.Fatal(err)
			}
			want := ReleasesPage[ReleaseResourceObservation]{Items: []ReleaseResourceObservation{releaseObservation}, Links: releaseLinks}
			assertReleaseResponse(t, got, want, releaseTestPage(releaseObservationJSON))
		})
	}
}

func TestReleasesService_CreateResource(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/releases/resources", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		assertRequestJSON(t, r, `{"name":"checkout-blue","deployable":{"id":"deployable-id"},"labels":{"region":"au"}}`)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, releaseResourceJSON)
	})
	got, resp, err := client.Releases.CreateResource(context.Background(), "acme", ReleaseResourceCreate{
		Name: "checkout-blue", Deployable: ReleaseDeployableRef{ID: "deployable-id"}, Labels: map[string]string{"region": "au"},
	})
	if err != nil || resp == nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("response=%#v, error=%v", resp, err)
	}
	assertReleaseResponse(t, got, releaseResource, releaseResourceJSON)
}

func TestReleasesService_UpdateResource(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/releases/resources/by-id/"+releaseTestID, func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPatch)
		assertRequestJSON(t, r, `{"labels":{}}`)
		_, _ = fmt.Fprint(w, releaseResourceJSON)
	})
	got, _, err := client.Releases.UpdateResource(context.Background(), "acme", ReleaseResourceRef{ID: releaseTestID}, ReleaseResourceUpdate{Labels: Some(map[string]string{})})
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseResponse(t, got, releaseResource, releaseResourceJSON)
}

func TestReleasesService_RenameRegistrations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, tt := range []struct {
		name, path, body, response string
		want                       any
		call                       func(*ReleasesService, bool) (any, *Response, error)
	}{
		{
			name: "resource", path: "releases/resources", body: `{"name":"east"}`, response: releaseResourceJSON, want: releaseResource,
			call: func(s *ReleasesService, byID bool) (any, *Response, error) {
				ref := ReleaseResourceRef{Name: "old"}
				if byID {
					ref = ReleaseResourceRef{ID: releaseTestID}
				}
				return s.UpdateResource(ctx, "acme", ref, ReleaseResourceUpdate{Name: Some("east")})
			},
		},
		{
			name: "resource with labels", path: "releases/resources", body: `{"name":"east","labels":{}}`, response: releaseResourceJSON, want: releaseResource,
			call: func(s *ReleasesService, byID bool) (any, *Response, error) {
				ref := ReleaseResourceRef{Name: "old"}
				if byID {
					ref = ReleaseResourceRef{ID: releaseTestID}
				}
				return s.UpdateResource(ctx, "acme", ref, ReleaseResourceUpdate{Name: Some("east"), Labels: Some(map[string]string{})})
			},
		},
		{
			name: "deployable", path: "deployables", body: `{"name":"service"}`, response: releaseDeployableJSON, want: releaseDeployable,
			call: func(s *ReleasesService, byID bool) (any, *Response, error) {
				ref := ReleaseDeployableRef{Name: "old"}
				if byID {
					ref = ReleaseDeployableRef{ID: releaseTestID}
				}
				return s.UpdateDeployable(ctx, "acme", ref, ReleaseDeployableUpdate{Name: "service"})
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			for _, path := range []string{tt.path + "/old", tt.path + "/by-id/" + releaseTestID} {
				server.HandleFunc("/v2/organizations/acme/"+path, func(w http.ResponseWriter, r *http.Request) {
					testMethod(t, r, http.MethodPatch)
					assertRequestJSON(t, r, tt.body)
					_, _ = fmt.Fprint(w, tt.response)
				})
			}
			for _, byID := range []bool{false, true} {
				got, resp, err := tt.call(client.Releases, byID)
				if err != nil || resp == nil || resp.StatusCode != http.StatusOK {
					t.Fatalf("byID=%t response=%v error=%v", byID, resp, err)
				}
				assertReleaseResponse(t, got, tt.want, tt.response)
			}
		})
	}
}

func TestReleasesService_ArchiveResource(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		path string
		call func(*ReleasesService) (ReleaseResource, *Response, error)
	}{
		{name: "archive by ID", path: "releases/resources/by-id/" + releaseTestID + "/archive", call: func(s *ReleasesService) (ReleaseResource, *Response, error) {
			return s.ArchiveResource(context.Background(), "acme", ReleaseResourceRef{ID: releaseTestID})
		}},
		{name: "unarchive by name", path: "releases/resources/checkout-blue/unarchive", call: func(s *ReleasesService) (ReleaseResource, *Response, error) {
			return s.UnarchiveResource(context.Background(), "acme", ReleaseResourceRef{Name: "checkout-blue"})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/"+tt.path, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)
				assertRequestJSON(t, r, `{}`)
				_, _ = fmt.Fprint(w, releaseResourceJSON)
			})
			got, _, err := tt.call(client.Releases)
			if err != nil {
				t.Fatal(err)
			}
			assertReleaseResponse(t, got, releaseResource, releaseResourceJSON)
		})
	}
}

func TestReleasesService_ListDeployables(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployables", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		testFormValues(t, r, values{"after": "opaque+cursor/=", "per_page": "25"})
		_, _ = fmt.Fprint(w, releaseTestPage(releaseDeployableJSON))
	})
	got, _, err := client.Releases.ListDeployables(context.Background(), "acme", &ReleasesListOptions{After: "opaque+cursor/=", PerPage: 25})
	if err != nil {
		t.Fatal(err)
	}
	want := ReleasesPage[ReleaseDeployable]{Items: []ReleaseDeployable{releaseDeployable}, Links: releaseLinks}
	assertReleaseResponse(t, got, want, releaseTestPage(releaseDeployableJSON))
}

func TestReleasesService_ListDeployablesWithOptions(t *testing.T) {
	t.Parallel()
	active, archived := false, true
	for _, tt := range []struct {
		name     string
		archived *bool
		want     string
	}{
		{"both", nil, ""},
		{"active", &active, "false"},
		{"archived", &archived, "true"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/deployables", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodGet)
				want := values{"q": "api+", "type": "oci_image", "after": "next+cursor"}
				if tt.want != "" {
					want["archived"] = tt.want
				}
				testFormValues(t, r, want)
				_, _ = fmt.Fprint(w, releaseTestPage(""))
			})
			_, _, err := client.Releases.ListDeployablesWithOptions(context.Background(), "acme", &ReleasesDeployableListOptions{
				ReleasesListOptions: ReleasesListOptions{After: "next+cursor"},
				Query:               "api+",
				Archived:            tt.archived,
				Type:                ReleaseDeployableTypeOCIImage,
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReleasesService_GetDeployable(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployables/service", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		_, _ = fmt.Fprint(w, releaseDeployableJSON)
	})
	got, _, err := client.Releases.GetDeployable(context.Background(), "acme", ReleaseDeployableRef{Name: "service"})
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseResponse(t, got, releaseDeployable, releaseDeployableJSON)
}

func TestReleasesService_ListVersions(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployables/by-id/"+releaseTestID+"/versions", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodGet)
		testFormValues(t, r, values{"after": "opaque+cursor/=", "per_page": "25"})
		_, _ = fmt.Fprint(w, releaseTestPage(releaseVersionJSON))
	})
	got, _, err := client.Releases.ListVersions(context.Background(), "acme", ReleaseDeployableRef{ID: releaseTestID}, &ReleasesListOptions{After: "opaque+cursor/=", PerPage: 25})
	if err != nil {
		t.Fatal(err)
	}
	want := ReleasesPage[ReleaseDeployableVersion]{Items: []ReleaseDeployableVersion{releaseVersion}, Links: releaseLinks}
	assertReleaseResponse(t, got, want, releaseTestPage(releaseVersionJSON))
}

func TestReleasesService_CreateDeployable(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployables", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		assertRequestJSON(t, r, `{"name":"service","type":"oci_image"}`)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, releaseDeployableJSON)
	})
	got, resp, err := client.Releases.CreateDeployable(context.Background(), "acme", ReleaseDeployableCreate{Name: "service", Type: ReleaseDeployableTypeOCIImage})
	if err != nil || resp == nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("response=%#v, error=%v", resp, err)
	}
	assertReleaseResponse(t, got, releaseDeployable, releaseDeployableJSON)
}

func TestReleasesService_PublishVersion(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		deployable ReleaseDeployableRef
		path       string
		input      ReleaseVersionPublish
		request    string
	}{
		{
			name: "Deployable name", deployable: ReleaseDeployableRef{Name: "service"}, path: "deployables/service/versions",
			input: ReleaseVersionPublish{
				Type: ReleaseDeployableTypeOCIImage, Digest: releaseTestDigest, Tag: releaseTestTag,
				SourceBuild: Some(ReleaseReference{ID: "build-id"}), SourceJob: Some(ReleaseReference{ID: "job-id"}), PullRequests: []ReleasePullRequest{{URL: "https://example.com/pr/2"}},
			},
			request: `{"type":"oci_image","digest":"` + releaseTestDigest + `","tag":"` + releaseTestTag + `","source_build":{"id":"build-id"},"source_job":{"id":"job-id"},"pull_requests":[{"url":"https://example.com/pr/2"}]}`,
		},
		{
			name: "Deployable ID", deployable: ReleaseDeployableRef{ID: releaseTestID}, path: "deployables/by-id/" + releaseTestID + "/versions",
			input:   ReleaseVersionPublish{Type: ReleaseDeployableTypeOCIImage, Digest: releaseTestDigest, Tag: releaseTestTag},
			request: `{"type":"oci_image","digest":"` + releaseTestDigest + `","tag":"` + releaseTestTag + `"}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/"+tt.path, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)
				if r.Header.Get("Content-Type") != "application/json" {
					t.Error("missing JSON content type")
				}
				assertRequestJSON(t, r, tt.request)
				w.WriteHeader(http.StatusCreated)
				_, _ = fmt.Fprint(w, releaseVersionJSON)
			})
			got, resp, err := client.Releases.PublishVersion(context.Background(), "acme", tt.deployable, tt.input)
			if err != nil || resp == nil || resp.StatusCode != http.StatusCreated {
				t.Fatalf("response=%#v, error=%v", resp, err)
			}
			assertReleaseResponse(t, got, releaseVersion, releaseVersionJSON)
		})
	}
}

func TestReleasesService_PublishGenericVersion(t *testing.T) {
	t.Parallel()
	const versionJSON = `{"id":"version-id","type":"generic","identifier":"chart-sha256-abc","tag":"1.4.2","source_url":null,"source_build":null,"pull_requests":[],"created_by":null,"url":"https://api.example/version","id_url":"https://api.example/version-id","created_at":"2026-09-20T01:02:03Z","yanked":false,"yanked_at":null,"yank_reason":null}`
	identifier, tag := "chart-sha256-abc", "1.4.2"
	want := ReleaseDeployableVersion{
		ID: "version-id", Type: ReleaseDeployableTypeGeneric, Identifier: &identifier, Tag: &tag, PullRequests: []ReleasePullRequest{},
		URL: "https://api.example/version", IDURL: "https://api.example/version-id", CreatedAt: releaseCreatedAt,
	}

	// A replayed identifier returns the existing Version with 200 instead of 201.
	for _, status := range []int{http.StatusCreated, http.StatusOK} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/deployables/chart/versions", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)
				assertRequestJSON(t, r, `{"type":"generic","identifier":"chart-sha256-abc","tag":"1.4.2"}`)
				w.WriteHeader(status)
				_, _ = fmt.Fprint(w, versionJSON)
			})
			got, resp, err := client.Releases.PublishVersion(context.Background(), "acme", ReleaseDeployableRef{Name: "chart"},
				ReleaseVersionPublish{Type: ReleaseDeployableTypeGeneric, Identifier: identifier, Tag: tag})
			if err != nil || resp == nil || resp.StatusCode != status {
				t.Fatalf("response=%#v, error=%v", resp, err)
			}
			assertReleaseResponse(t, got, want, versionJSON)
		})
	}
}

func TestReleasesService_PublishYankedVersion(t *testing.T) {
	t.Parallel()
	const versionJSON = `{"id":"version-id","type":"generic","identifier":"abc","tag":"1.4.2","source_url":null,"source_build":null,"pull_requests":[],"created_by":null,"url":"https://api.example/version","id_url":"https://api.example/version-id","created_at":"2026-09-20T01:02:03Z","yanked":true,"yanked_at":"2026-09-20T01:02:03Z","yank_reason":null,"warnings":[{"code":"version_yanked","message":"Version is yanked"}]}`
	identifier, tag := "abc", "1.4.2"
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployables/chart/versions", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, versionJSON)
	})
	got, _, err := client.Releases.PublishVersion(context.Background(), "acme", ReleaseDeployableRef{Name: "chart"},
		ReleaseVersionPublish{Type: ReleaseDeployableTypeGeneric, Identifier: identifier, Tag: tag})
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseResponse(t, got, ReleaseDeployableVersion{
		ID: "version-id", Type: ReleaseDeployableTypeGeneric, Identifier: &identifier, Tag: &tag, PullRequests: []ReleasePullRequest{},
		URL: "https://api.example/version", IDURL: "https://api.example/version-id", CreatedAt: releaseCreatedAt,
		Yanked: true, YankedAt: releaseCreatedAt,
		Warnings: []ReleasePublishWarning{{Code: ReleasePublishWarningVersionYanked, Message: "Version is yanked"}},
	}, versionJSON)
}

func TestReleasesService_YankVersion(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployable-versions/by-id/"+releaseTestID+"/yank", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		assertRequestJSON(t, r, `{"reason":"withdrawn"}`)
		_, _ = fmt.Fprint(w, releaseVersionJSON)
	})
	got, _, err := client.Releases.YankVersion(context.Background(), "acme", ReleaseVersionRef{ID: releaseTestID}, ReleaseVersionYank{Reason: "withdrawn"})
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseResponse(t, got, releaseVersion, releaseVersionJSON)
}

func TestReleasesService_ArchiveDeployable(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployables/service/archive", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		assertRequestJSON(t, r, `{}`)
		_, _ = fmt.Fprint(w, releaseDeployableJSON)
	})
	got, _, err := client.Releases.ArchiveDeployable(context.Background(), "acme", ReleaseDeployableRef{Name: "service"})
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseResponse(t, got, releaseDeployable, releaseDeployableJSON)
}

func TestReleasesService_UnarchiveDeployable(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("/v2/organizations/acme/deployables/by-id/"+releaseTestID+"/unarchive", func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, http.MethodPost)
		assertRequestJSON(t, r, `{}`)
		_, _ = fmt.Fprint(w, releaseDeployableJSON)
	})
	got, _, err := client.Releases.UnarchiveDeployable(context.Background(), "acme", ReleaseDeployableRef{ID: releaseTestID})
	if err != nil {
		t.Fatal(err)
	}
	assertReleaseResponse(t, got, releaseDeployable, releaseDeployableJSON)
}

func TestReleasesService_PublicationFailureIsNotRetried(t *testing.T) {
	t.Parallel()
	for _, status := range []int{500, 201} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/deployables/service/versions", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodPost)
				calls++
				w.WriteHeader(status)
				if status == 201 {
					_, _ = fmt.Fprint(w, `{"id":`)
				} else {
					_, _ = fmt.Fprint(w, `{"message":"outcome unknown"}`)
				}
			})
			_, _, err := client.Releases.PublishVersion(context.Background(), "acme", ReleaseDeployableRef{Name: "service"}, ReleaseVersionPublish{Tag: releaseTestTag})
			if err == nil || calls != 1 {
				t.Fatalf("error=%v, requests=%d; an ambiguous publication must not be replayed", err, calls)
			}
		})
	}
}

func TestReleasesService_GetVersion(t *testing.T) {
	t.Parallel()
	source, reason, email := "opaque source", "withdrawn", "person@example.com"
	for _, tt := range []struct {
		name string
		body string
		want ReleaseDeployableVersion
	}{
		{name: "published", body: releaseVersionJSON, want: releaseVersion},
		{
			name: "yanked provenance",
			body: `{"id":"version-id","type":"oci_image","digest":"` + releaseTestDigest + `","tag":"` + releaseTestTag + `","source_url":"opaque source","source_build":{"id":"build-id"},"pull_requests":[],"created_by":{"id":"user-id","graphql_id":"opaque-user","name":null,"email":"person@example.com","avatar_url":null,"created_at":"2026-09-20T01:02:03Z"},"url":"https://api.example/version","id_url":"https://api.example/version-id","created_at":"2026-09-20T01:02:03Z","yanked":true,"yanked_at":"2026-09-21T01:02:03Z","yank_reason":"withdrawn"}`,
			want: ReleaseDeployableVersion{
				ID: "version-id", Type: ReleaseDeployableTypeOCIImage, Digest: &releaseDigest, Tag: &releaseTag, SourceURL: &source, SourceBuild: &ReleaseReference{ID: "build-id"},
				PullRequests: []ReleasePullRequest{},
				CreatedBy:    &ReleaseCreator{ID: "user-id", GraphQLID: "opaque-user", Email: &email, CreatedAt: releaseCreatedAt},
				URL:          "https://api.example/version", IDURL: "https://api.example/version-id", CreatedAt: releaseCreatedAt,
				Yanked: true, YankedAt: releaseLaterAt, YankReason: &reason,
			},
		},
		{
			name: "legacy publication without a tag or identifier",
			body: `{"id":"legacy-id","type":"generic","identifier":null,"tag":null,"source_url":null,"source_build":null,"pull_requests":[],"created_by":null,"url":"https://api.example/legacy","id_url":"https://api.example/legacy","created_at":"2026-09-20T01:02:03Z","yanked":false,"yanked_at":null,"yank_reason":null}`,
			want: ReleaseDeployableVersion{
				ID: "legacy-id", Type: ReleaseDeployableTypeGeneric, PullRequests: []ReleasePullRequest{},
				URL: "https://api.example/legacy", IDURL: "https://api.example/legacy", CreatedAt: releaseCreatedAt,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/deployable-versions/by-id/"+releaseTestID, func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, http.MethodGet)
				_, _ = fmt.Fprint(w, tt.body)
			})
			got, _, err := client.Releases.GetVersion(context.Background(), "acme", ReleaseVersionRef{ID: releaseTestID})
			if err != nil {
				t.Fatal(err)
			}
			assertReleaseResponse(t, got, tt.want, tt.body)
		})
	}
}

func TestReleasesService_OptionalFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tests := []struct {
		name, path, request string
		call                func(*ReleasesService) (any, *Response, error)
	}{
		{
			name: "omitted labels", path: "releases/resources", request: `{"name":"east","deployable":{"name":"service"}}`,
			call: func(s *ReleasesService) (any, *Response, error) {
				return s.CreateResource(ctx, "acme", ReleaseResourceCreate{Name: "east", Deployable: ReleaseDeployableRef{Name: "service"}})
			},
		},
		{
			name: "unchanged labels", path: "releases/resources/east", request: `{}`,
			call: func(s *ReleasesService) (any, *Response, error) {
				return s.UpdateResource(ctx, "acme", ReleaseResourceRef{Name: "east"}, ReleaseResourceUpdate{})
			},
		},
		{
			name: "explicit null provenance", path: "deployables/service/versions", request: `{"type":"generic","identifier":"abc","tag":"` + releaseTestTag + `","source_build":null,"source_job":null,"source_url":null}`,
			call: func(s *ReleasesService) (any, *Response, error) {
				return s.PublishVersion(ctx, "acme", ReleaseDeployableRef{Name: "service"}, ReleaseVersionPublish{Type: ReleaseDeployableTypeGeneric, Identifier: "abc", Tag: releaseTestTag, SourceBuild: Null[ReleaseReference](), SourceJob: Null[ReleaseReference](), SourceURL: Null[string]()})
			},
		},
		{
			name: "empty source", path: "deployables/service/versions", request: `{"type":"generic","identifier":"abc","tag":"` + releaseTestTag + `","source_url":""}`,
			call: func(s *ReleasesService) (any, *Response, error) {
				return s.PublishVersion(ctx, "acme", ReleaseDeployableRef{Name: "service"}, ReleaseVersionPublish{Type: ReleaseDeployableTypeGeneric, Identifier: "abc", Tag: releaseTestTag, SourceURL: Some("")})
			},
		},
		{
			name: "omitted yank reason", path: "deployable-versions/by-id/" + releaseTestID + "/yank", request: `{}`,
			call: func(s *ReleasesService) (any, *Response, error) {
				return s.YankVersion(ctx, "acme", ReleaseVersionRef{ID: releaseTestID}, ReleaseVersionYank{})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/"+tt.path, func(w http.ResponseWriter, r *http.Request) {
				assertRequestJSON(t, r, tt.request)
				_, _ = fmt.Fprint(w, `{}`)
			})
			_, _, err := tt.call(client.Releases)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReleasesService_ResourceObservationBatch(t *testing.T) {
	t.Parallel()
	for _, status := range []int{201, 200, 404, 409, 422, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			response := `[{"created":false,` + releaseObservationJSON[1:] + `,{"id":"second","resource":"checkout-green","resource_id":"` + releaseTestID + `","sequence":1,"event_id":"019a1dd8-a49b-70c5-99b8-b8f9f0ed6825","type":"ResourceVersionObserved","version_id":"version-id","occurred_at":"2026-09-20T01:02:03Z","recorded_at":"2026-09-20T01:03:04Z","created":true}]`
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/releases/observations", func(w http.ResponseWriter, r *http.Request) {
				calls++
				testMethod(t, r, http.MethodPost)
				assertRequestJSON(t, r, `{"events":[{"event_id":"`+releaseTestID+`","type":"ResourceVersionObserved","resource":"checkout-blue","version_id":"version-id","occurred_at":"2026-09-20T01:02:03Z"},{"event_id":"019a1dd8-a49b-70c5-99b8-b8f9f0ed6825","type":"ResourceVersionObserved","resource_id":"`+releaseTestID+`","version_id":"version-id"}]}`)
				w.WriteHeader(status)
				if status < 300 {
					_, _ = fmt.Fprint(w, response)
				} else {
					_, _ = fmt.Fprint(w, `{"message":"observation rejected","errors":[{"field":"/events/0/event_id","code":"conflict"}]}`)
				}
			})
			got, resp, err := client.Releases.AppendResourceObservations(context.Background(), "acme", []ReleaseResourceObservationCreate{
				{EventID: releaseTestID, Type: ReleaseResourceVersionObserved, Resource: "checkout-blue", VersionID: "version-id", OccurredAt: releaseCreatedAt},
				{EventID: "019a1dd8-a49b-70c5-99b8-b8f9f0ed6825", Type: ReleaseResourceVersionObserved, ResourceID: releaseTestID, VersionID: "version-id"},
			})
			if resp == nil || resp.StatusCode != status || calls != 1 {
				t.Fatalf("response=%#v, calls=%d, error=%v", resp, calls, err)
			}
			if status < 300 {
				if err != nil {
					t.Fatal(err)
				}
				want := []ReleaseResourceObservationWriteResult{
					{ReleaseResourceObservation: releaseObservation, Created: false},
					{
						ReleaseResourceObservation: ReleaseResourceObservation{
							ID: "second", Resource: "checkout-green", ResourceID: releaseTestID, Sequence: 1,
							EventID: "019a1dd8-a49b-70c5-99b8-b8f9f0ed6825", Type: ReleaseResourceVersionObserved, VersionID: "version-id",
							OccurredAt: releaseCreatedAt, RecordedAt: releaseRecordedAt,
						},
						Created: true,
					},
				}
				assertReleaseResponse(t, got, want, response)
			} else {
				var apiErr *ErrorResponse
				if !errors.As(err, &apiErr) || apiErr.Message != "observation rejected" || !strings.Contains(string(apiErr.RawBody), "/events/0/event_id") {
					t.Fatalf("structured API error lost: %v", err)
				}
			}
		})
	}
}

func TestReleasesService_InvalidSelectors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, tt := range []struct {
		name string
		call func(*ReleasesService) (any, *Response, error)
	}{
		{name: "label missing selector", call: func(s *ReleasesService) (any, *Response, error) {
			return s.GetLabel(ctx, "acme", ReleaseLabelRef{})
		}},
		{name: "label conflicting selectors", call: func(s *ReleasesService) (any, *Response, error) {
			resp, err := s.DeleteLabel(ctx, "acme", ReleaseLabelRef{Key: "region", ID: releaseTestID})
			return nil, resp, err
		}},
		{name: "dashboard missing ID", call: func(s *ReleasesService) (any, *Response, error) {
			resp, err := s.DeleteDashboard(ctx, "acme", ReleaseDashboardRef{})
			return nil, resp, err
		}},
		{name: "resource missing selector", call: func(s *ReleasesService) (any, *Response, error) {
			return s.GetResource(ctx, "acme", ReleaseResourceRef{})
		}},
		{name: "resource conflicting selectors", call: func(s *ReleasesService) (any, *Response, error) {
			return s.GetResource(ctx, "acme", ReleaseResourceRef{ID: releaseTestID, Name: "east"})
		}},
		{name: "status missing selector", call: func(s *ReleasesService) (any, *Response, error) {
			return s.GetResourceStatus(ctx, "acme", ReleaseResourceRef{})
		}},
		{name: "create resource missing deployable", call: func(s *ReleasesService) (any, *Response, error) {
			return s.CreateResource(ctx, "acme", ReleaseResourceCreate{Name: "east"})
		}},
		{name: "create resource conflicting deployable selectors", call: func(s *ReleasesService) (any, *Response, error) {
			return s.CreateResource(ctx, "acme", ReleaseResourceCreate{Name: "east", Deployable: ReleaseDeployableRef{ID: releaseTestID, Name: "api"}})
		}},
		{name: "observation missing resource", call: func(s *ReleasesService) (any, *Response, error) {
			return s.AppendResourceObservations(ctx, "acme", []ReleaseResourceObservationCreate{{EventID: releaseTestID, Type: ReleaseResourceVersionObserved, VersionID: releaseTestID}})
		}},
		{name: "observation conflicting resource selectors", call: func(s *ReleasesService) (any, *Response, error) {
			return s.AppendResourceObservations(ctx, "acme", []ReleaseResourceObservationCreate{{EventID: releaseTestID, Type: ReleaseResourceVersionObserved, Resource: "east", ResourceID: releaseTestID, VersionID: releaseTestID}})
		}},
		{name: "resource list conflicting deployable filters", call: func(s *ReleasesService) (any, *Response, error) {
			return s.ListResources(ctx, "acme", &ReleasesResourceListOptions{Deployable: "api", DeployableID: releaseTestID})
		}},
		{name: "observation history conflicting resource filters", call: func(s *ReleasesService) (any, *Response, error) {
			return s.ListResourceObservations(ctx, "acme", &ReleasesResourceObservationListOptions{Resource: "east", ResourceID: releaseTestID})
		}},
		{name: "versions conflicting deployable selectors", call: func(s *ReleasesService) (any, *Response, error) {
			return s.ListVersions(ctx, "acme", ReleaseDeployableRef{ID: releaseTestID, Name: "api"}, nil)
		}},
		{name: "version missing ID", call: func(s *ReleasesService) (any, *Response, error) {
			return s.GetVersion(ctx, "acme", ReleaseVersionRef{})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			_, resp, err := tt.call(client.Releases)
			if err == nil || resp != nil || len(server.calls) != 0 {
				t.Fatalf("response=%#v, error=%v, HTTP calls=%v", resp, err, server.calls)
			}
		})
	}
}

func TestReleasesService_APIErrorsAndContext(t *testing.T) {
	t.Parallel()
	for _, status := range []int{401, 403, 404, 422} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			server.HandleFunc("/v2/organizations/acme/releases/resources", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = fmt.Fprint(w, `{"message":"not available"}`)
			})
			_, resp, err := client.Releases.ListResources(context.Background(), "acme", nil)
			var apiErr *ErrorResponse
			if !errors.As(err, &apiErr) || apiErr.Message != "not available" || resp == nil || resp.StatusCode != status {
				t.Fatalf("response=%#v, error=%v", resp, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	_, _, err := client.Releases.ListResources(ctx, "acme", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v, want context.Canceled", err)
	}
}

func TestReleasesService_Escaping(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/prefix/v2/organizations/acme%2Fspace%2Bname/releases/resources/prod%2Fblue%3F%23%25%20%2B" {
			t.Error(r.URL.EscapedPath())
		}
		if r.Header.Get("Authorization") != "Bearer release-test-token" {
			t.Error("missing authentication")
		}
		_, _ = fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(server.Close)
	_, _, err := must(NewClient(WithBaseURL(server.URL+"/prefix/"), WithTokenAuth("release-test-token"))).Releases.GetResource(context.Background(), "acme/space+name", ReleaseResourceRef{Name: "prod/blue?#% +"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReleasePageLink_ToOptions(t *testing.T) {
	got, err := ReleasePageLink("https://api.example/releases/resources?before=prior%2Bcursor&per_page=7&label[region]=au").ToOptions()
	if err != nil || *got != (ReleasesListOptions{Before: "prior+cursor", PerPage: 7}) {
		t.Fatalf("options=%#v, error=%v", got, err)
	}
	for _, link := range []ReleasePageLink{"https://api.example/%zz", "https://api.example/releases/resources?per_page=many"} {
		if _, err := link.ToOptions(); err == nil {
			t.Fatalf("expected error for %q", link)
		}
	}
}
