package buildkite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

type ReleaseLabelValueType string

const (
	ReleaseLabelValueTypeString ReleaseLabelValueType = "string"
	ReleaseLabelValueTypeEnum   ReleaseLabelValueType = "enum"
)

// ReleaseLabel is an organization-wide definition, not a Resource's label value.
type ReleaseLabel struct {
	ID            string                `json:"id"`
	GraphQLID     string                `json:"graphql_id"`
	Key           string                `json:"key"`
	ValueType     ReleaseLabelValueType `json:"value_type"`
	AllowedValues []string              `json:"allowed_values"`
	Description   *string               `json:"description"`
	URL           string                `json:"url"`
	IDURL         string                `json:"id_url"`
	CreatedAt     *Timestamp            `json:"created_at"`
	UpdatedAt     *Timestamp            `json:"updated_at"`
}

// ReleaseLabelCreate requires AllowedValues for enum labels.
type ReleaseLabelCreate struct {
	Key           string                `json:"key"`
	ValueType     ReleaseLabelValueType `json:"value_type"`
	AllowedValues []string              `json:"allowed_values,omitempty"`
	Description   *string               `json:"description,omitempty"`
}

// ReleaseLabelUpdate leaves omitted fields unchanged. Null[string]() clears the description.
type ReleaseLabelUpdate struct {
	ValueType     ReleaseLabelValueType `json:"value_type,omitempty"`
	AllowedValues Optional[[]string]    `json:"allowed_values,omitzero"`
	Description   Optional[string]      `json:"description,omitzero"`
}

// ReleaseLabelRef selects a definition by its immutable key or ID, never both.
type ReleaseLabelRef struct {
	Key string `json:"key,omitempty"`
	ID  string `json:"id,omitempty"`
}

func (r ReleaseLabelRef) path() (string, error) {
	if (r.ID == "") == (r.Key == "") {
		return "", fmt.Errorf("label requires exactly one of key or ID")
	}
	if r.ID != "" {
		return "labels/by-id/" + releaseSegment(r.ID), nil
	}
	return "labels/" + releaseSegment(r.Key), nil
}

// ReleaseLabelConflictError lists up to 50 active resources blocking a change.
// TotalCount includes conflicts beyond that limit.
type ReleaseLabelConflictError struct {
	*ErrorResponse `json:"-"`
	TotalCount     int                    `json:"total_count"`
	Conflicts      []ReleaseLabelConflict `json:"conflicts"`
}

type ReleaseLabelConflict struct {
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	ResourceName string `json:"resource_name"`
	Value        string `json:"value"`
}

func (e *ReleaseLabelConflictError) Unwrap() error { return e.ErrorResponse }

func releaseLabelError(err error) error {
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Response.StatusCode != http.StatusConflict {
		return err
	}
	// Duplicate keys also return 409, without resource conflicts.
	conflict := &ReleaseLabelConflictError{ErrorResponse: apiErr}
	if json.Unmarshal(apiErr.RawBody, conflict) != nil || conflict.Conflicts == nil {
		return err
	}
	return conflict
}

func (s *ReleasesService) ListLabels(ctx context.Context, org string, opt *ReleasesListOptions) (ReleasesPage[ReleaseLabel], *Response, error) {
	return releasesRead[ReleasesPage[ReleaseLabel]](ctx, s, org, "labels", nil, opt)
}

func (s *ReleasesService) CreateLabel(ctx context.Context, org string, input ReleaseLabelCreate) (ReleaseLabel, *Response, error) {
	label, resp, err := releasesRequest[ReleaseLabel](ctx, s, http.MethodPost, org, "labels", nil, input)
	return label, resp, releaseLabelError(err)
}

func (s *ReleasesService) GetLabel(ctx context.Context, org string, ref ReleaseLabelRef) (ReleaseLabel, *Response, error) {
	path, err := ref.path()
	return releasesRead[ReleaseLabel](ctx, s, org, path, err, nil)
}

func (s *ReleasesService) UpdateLabel(ctx context.Context, org string, ref ReleaseLabelRef, input ReleaseLabelUpdate) (ReleaseLabel, *Response, error) {
	path, err := ref.path()
	label, resp, err := releasesRequest[ReleaseLabel](ctx, s, http.MethodPatch, org, path, err, input)
	return label, resp, releaseLabelError(err)
}

// DeleteLabel removes a definition only when no active resources use the key.
func (s *ReleasesService) DeleteLabel(ctx context.Context, org string, ref ReleaseLabelRef) (*Response, error) {
	path, err := ref.path()
	_, resp, err := releasesRequest[struct{}](ctx, s, http.MethodDelete, org, path, err, nil)
	return resp, releaseLabelError(err)
}
