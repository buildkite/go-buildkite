package buildkite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

const releaseLabelJSON = `{"id":"label-id","graphql_id":"opaque-label","key":"env.region","value_type":"enum","allowed_values":["east","west"],"description":null,"url":"https://api.example/label","id_url":"https://api.example/label-id","created_at":"2026-09-20T01:02:03Z","updated_at":"2026-09-21T01:02:03Z"}`

func TestReleasesService_ListLabels(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("GET /v2/organizations/acme/labels", func(w http.ResponseWriter, r *http.Request) {
		testFormValues(t, r, values{"after": "cursor+", "per_page": "7"})
		_, _ = fmt.Fprint(w, releaseTestPage(releaseLabelJSON))
	})
	page, _, err := client.Releases.ListLabels(context.Background(), "acme", &ReleasesListOptions{After: "cursor+", PerPage: 7})
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, string(must(json.Marshal(page))), releaseTestPage(releaseLabelJSON))
}

func TestReleasesService_CreateLabel(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("POST /v2/organizations/acme/labels", func(w http.ResponseWriter, r *http.Request) {
		assertRequestJSON(t, r, `{"key":"env.region","value_type":"enum","allowed_values":["east","west"]}`)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, releaseLabelJSON)
	})
	got, _, err := client.Releases.CreateLabel(context.Background(), "acme", ReleaseLabelCreate{
		Key: "env.region", ValueType: ReleaseLabelValueTypeEnum, AllowedValues: []string{"east", "west"},
	})
	if err != nil || got.Key != "env.region" {
		t.Fatalf("label=%+v, error=%v", got, err)
	}
}

func TestReleasesService_LabelByKeyOrID(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		path string
		ref  ReleaseLabelRef
	}{
		{"env.region", ReleaseLabelRef{Key: "env.region"}},
		{"by-id/label-id", ReleaseLabelRef{ID: "label-id"}},
	} {
		t.Run(tt.path, func(t *testing.T) {
			server, client, teardown := newMockServerAndClient(t)
			t.Cleanup(teardown)
			path := "/v2/organizations/acme/labels/" + tt.path
			server.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprint(w, releaseLabelJSON)
			})
			server.HandleFunc("PATCH "+path, func(w http.ResponseWriter, r *http.Request) {
				assertRequestJSON(t, r, `{"value_type":"string","allowed_values":[],"description":null}`)
				_, _ = fmt.Fprint(w, `{"value_type":"string","allowed_values":[],"description":null}`)
			})
			server.HandleFunc("DELETE "+path, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			ctx := context.Background()
			label, _, err := client.Releases.GetLabel(ctx, "acme", tt.ref)
			if err != nil || label.ValueType != ReleaseLabelValueTypeEnum {
				t.Fatalf("label=%+v, error=%v", label, err)
			}
			updated, _, err := client.Releases.UpdateLabel(ctx, "acme", tt.ref, ReleaseLabelUpdate{
				ValueType: ReleaseLabelValueTypeString, AllowedValues: Some([]string{}), Description: Null[string](),
			})
			if err != nil || updated.ValueType != ReleaseLabelValueTypeString {
				t.Fatalf("updated=%+v, error=%v", updated, err)
			}
			resp, err := client.Releases.DeleteLabel(ctx, "acme", tt.ref)
			if err != nil || resp == nil || resp.StatusCode != http.StatusNoContent {
				t.Fatalf("response=%v, error=%v", resp, err)
			}
		})
	}
}

func TestReleasesService_LabelConflicts(t *testing.T) {
	t.Parallel()
	server, client, teardown := newMockServerAndClient(t)
	t.Cleanup(teardown)
	server.HandleFunc("PATCH /v2/organizations/acme/labels/region", func(w http.ResponseWriter, r *http.Request) {
		assertRequestJSON(t, r, `{"allowed_values":["east"]}`)
		w.WriteHeader(http.StatusConflict)
		_, _ = fmt.Fprint(w, `{"message":"in use","total_count":51,"conflicts":[{"resource_type":"resource","resource_id":"id","resource_name":"api","value":"west"}]}`)
	})
	server.HandleFunc("POST /v2/organizations/acme/labels", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = fmt.Fprint(w, `{"message":"duplicate key"}`)
	})
	ctx := context.Background()
	_, _, err := client.Releases.UpdateLabel(ctx, "acme", ReleaseLabelRef{Key: "region"}, ReleaseLabelUpdate{AllowedValues: Some([]string{"east"})})
	var conflict *ReleaseLabelConflictError
	var apiErr *ErrorResponse
	if !errors.As(err, &conflict) || !errors.As(err, &apiErr) || conflict.TotalCount != 51 || len(conflict.Conflicts) != 1 || conflict.Conflicts[0].Value != "west" {
		t.Fatalf("unexpected conflict: %#v", err)
	}
	_, _, err = client.Releases.CreateLabel(ctx, "acme", ReleaseLabelCreate{Key: "region", ValueType: ReleaseLabelValueTypeString})
	if errors.As(err, &conflict) || !errors.As(err, &apiErr) || apiErr.Message != "duplicate key" {
		t.Fatalf("expected ordinary API error: %#v", err)
	}
}
