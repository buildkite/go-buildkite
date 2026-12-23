package buildkite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ReleasesService manages Resources, observations, statuses, label definitions,
// dashboards, and the deployable catalog. Deployables are distinct from job artifacts.
type ReleasesService struct {
	client *Client
}

// ReleaseResourceCreate registers a Resource. Its Deployable cannot change afterwards.
type ReleaseResourceCreate struct {
	Name       string               `json:"name"`
	Deployable ReleaseDeployableRef `json:"deployable"`
	Labels     map[string]string    `json:"labels,omitempty"`
}

type ReleaseResourceUpdate struct {
	Name Optional[string] `json:"name,omitzero"`
	// Labels replaces the entire map. Some(map[string]string{}) clears it;
	// an unset value leaves labels unchanged.
	Labels Optional[map[string]string] `json:"labels,omitzero"`
}

type ReleaseDeployableUpdate struct {
	Name string `json:"name"`
}

// ReleaseDeployableType decides how a deployable's versions are identified.
// It is set when the deployable is created and cannot change.
type ReleaseDeployableType string

const (
	// ReleaseDeployableTypeGeneric versions are identified by a publisher-supplied
	// Identifier. Use it for anything without its own type, such as Helm charts or frontend bundles.
	ReleaseDeployableTypeGeneric ReleaseDeployableType = "generic"
	// ReleaseDeployableTypeOCIImage versions are identified by the image's Digest.
	ReleaseDeployableTypeOCIImage ReleaseDeployableType = "oci_image"
)

type ReleaseDeployableCreate struct {
	Name string                `json:"name"`
	Type ReleaseDeployableType `json:"type"`
}

// ReleaseVersionPublish must name its deployable's Type. A generic version needs an
// Identifier and an OCI image version needs a Digest; each is unique within the deployable.
type ReleaseVersionPublish struct {
	Type ReleaseDeployableType `json:"type"`
	// Identifier names a generic version. Derive it from the content, such as a hash
	// of its files, so the same content always gets the same identifier.
	Identifier string `json:"identifier,omitempty"`
	// Digest names an OCI image version: the sha256 or sha512 digest of its image index or manifest.
	Digest string `json:"digest,omitempty"`
	// Tag is a case-sensitive label, sent as supplied. It does not
	// uniquely identify a publication or verify the deployable's contents.
	Tag string `json:"tag"`
	// An unset SourceBuild uses the agent OIDC token's build, if any.
	// Null[ReleaseReference]() explicitly records no source build.
	SourceBuild Optional[ReleaseReference] `json:"source_build,omitzero"`
	// SourceJob is the job that published, which must be in SourceBuild. It is recorded
	// on the publication and not returned. When SourceJob and SourceBuild are both unset,
	// the agent OIDC token's job is used, if any. Setting only SourceBuild records no job.
	SourceJob    Optional[ReleaseReference] `json:"source_job,omitzero"`
	SourceURL    Optional[string]           `json:"source_url,omitzero"`
	PullRequests []ReleasePullRequest       `json:"pull_requests,omitempty"`
}

type ReleaseVersionYank struct {
	Reason string `json:"reason,omitempty"`
}

// ReleaseResourceVersionObserved is the only Resource observation type.
const ReleaseResourceVersionObserved = "ResourceVersionObserved"

// ReleaseResourceObservationCreate reports a fact, not desired state: the Resource
// runs the Deployable Version VersionID, which must be published first. Set exactly
// one of Resource (a name) or ResourceID. EventID must be a caller-supplied UUIDv7,
// reused with the same payload if the outcome is unknown.
type ReleaseResourceObservationCreate struct {
	EventID    string     `json:"event_id"`
	Type       string     `json:"type"`
	Resource   string     `json:"resource,omitempty"`
	ResourceID string     `json:"resource_id,omitempty"`
	VersionID  string     `json:"version_id"`
	OccurredAt *Timestamp `json:"occurred_at,omitempty"`
}

type ReleaseResourceObservationWriteResult struct {
	ReleaseResourceObservation
	Created bool `json:"created"`
}

// ReleaseResourceRef selects a Resource by name or ID, never both. UUID-shaped
// names remain names; IDs must be selected explicitly.
type ReleaseResourceRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// ReleaseDeployableRef selects a deployable by name or ID, never both.
type ReleaseDeployableRef struct {
	Name string `json:"name,omitempty"`
	ID   string `json:"id,omitempty"`
}

// ReleaseVersionRef selects a publication by UUID, not by tag or version label.
type ReleaseVersionRef struct {
	ID string `json:"id"`
}

// ReleasesListOptions specifies cursor pagination, not page-number pagination.
type ReleasesListOptions struct {
	After   string `url:"after,omitempty"`
	Before  string `url:"before,omitempty"`
	PerPage int    `url:"per_page,omitempty"`
}

// ReleasesResourceObservationListOptions filters observation history. Set at
// most one of Resource or ResourceID; without either, history spans all Resources.
type ReleasesResourceObservationListOptions struct {
	ReleasesListOptions
	Resource   string `url:"resource,omitempty"`
	ResourceID string `url:"resource_id,omitempty"`
	Type       string `url:"type,omitempty"`
}

// ReleasesResourceListOptions matches all supplied filters. Set at most one
// of Deployable (exact name) or DeployableID (UUID).
type ReleasesResourceListOptions struct {
	ReleasesListOptions
	Query        string `url:"q,omitempty"`        // Case-insensitive substring of the name.
	Archived     *bool  `url:"archived,omitempty"` // nil includes both active and archived Resources.
	Deployable   string `url:"deployable,omitempty"`
	DeployableID string `url:"deployable_id,omitempty"`
	// Label matches all supplied label pairs on the Resource.
	Label ReleaseLabelFilters `url:"label,omitempty"`
}

type ReleasesDeployableListOptions struct {
	ReleasesListOptions
	Query    string                `url:"q,omitempty"`        // Case-insensitive substring of the name.
	Archived *bool                 `url:"archived,omitempty"` // nil includes both active and archived Deployables.
	Type     ReleaseDeployableType `url:"type,omitempty"`
}

type ReleasesDashboardListOptions struct {
	ReleasesListOptions
	Query string `url:"q,omitempty"` // Case-insensitive substring of the name.
}

type ReleaseLabelFilters map[string]string

func (labels ReleaseLabelFilters) EncodeValues(key string, values *url.Values) error {
	for name, value := range labels {
		values.Set(key+"["+name+"]", value)
	}
	return nil
}

type ReleasesPage[T any] struct {
	Items []T              `json:"items"`
	Links ReleasePageLinks `json:"links"`
}

type ReleasePageLink string

// ToOptions extracts cursor pagination options from a Releases link.
// Replace only the embedded ReleasesListOptions to retain the list filters.
func (l ReleasePageLink) ToOptions() (*ReleasesListOptions, error) {
	u, err := url.Parse(string(l))
	if err != nil {
		return nil, fmt.Errorf("parsing link: %w", err)
	}

	opt := &ReleasesListOptions{
		After:  u.Query().Get("after"),
		Before: u.Query().Get("before"),
	}

	if perPage := u.Query().Get("per_page"); perPage != "" {
		opt.PerPage, err = strconv.Atoi(perPage)
		if err != nil {
			return nil, fmt.Errorf("parsing per_page: %w", err)
		}
	}

	return opt, nil
}

type ReleasePageLinks struct {
	Self     ReleasePageLink `json:"self"`
	First    ReleasePageLink `json:"first,omitempty"`
	Previous ReleasePageLink `json:"prev,omitempty"`
	Next     ReleasePageLink `json:"next,omitempty"`
}

type ReleaseResource struct {
	ID         string                   `json:"id"`
	GraphQLID  string                   `json:"graphql_id,omitempty"`
	Name       string                   `json:"name"`
	Deployable ReleaseDeployableSummary `json:"deployable"`
	Labels     map[string]string        `json:"labels"`
	URL        string                   `json:"url"`
	IDURL      string                   `json:"id_url"`
	CreatedAt  *Timestamp               `json:"created_at"`
	ArchivedAt *Timestamp               `json:"archived_at"`
}

// ReleaseDashboardRef selects a dashboard by ID. Names are not path selectors.
type ReleaseDashboardRef struct {
	ID string `json:"id"`
}

type ReleaseDashboardCreate struct {
	Name    string                           `json:"name"`
	Layout  *ReleaseDashboardLayout          `json:"layout,omitempty"`
	Filters []ReleaseDashboardLabelCondition `json:"filters,omitempty"`
}

// ReleaseDashboardUpdate replaces the entire layout or filter list when supplied.
// Use Some([]ReleaseDashboardLabelCondition{}) to clear the saved filters.
type ReleaseDashboardUpdate struct {
	Name    Optional[string]                           `json:"name,omitzero"`
	Layout  *ReleaseDashboardLayout                    `json:"layout,omitempty"`
	Filters Optional[[]ReleaseDashboardLabelCondition] `json:"filters,omitzero"`
}

type ReleaseDashboard struct {
	ID        string                           `json:"id"`
	Name      string                           `json:"name"`
	Layout    ReleaseDashboardLayout           `json:"layout"`
	Filters   []ReleaseDashboardLabelCondition `json:"filters"`
	URL       string                           `json:"url"`
	WebURL    string                           `json:"web_url"`
	CreatedAt *Timestamp                       `json:"created_at"`
	UpdatedAt *Timestamp                       `json:"updated_at"`
}

type ReleaseDashboardLayout struct {
	Rows    [][]string                        `json:"rows"`
	Widgets map[string]ReleaseDashboardWidget `json:"widgets"`
}

type ReleaseDashboardWidget struct {
	Type         string                           `json:"type"`
	Span         int                              `json:"span"`
	Title        string                           `json:"title,omitempty"`
	Labels       []ReleaseDashboardLabelCondition `json:"labels"`
	DeployableID string                           `json:"deployable_id,omitempty"`
	Window       string                           `json:"window,omitempty"`
	GroupBy      string                           `json:"group_by,omitempty"`
}

type ReleaseDashboardLabelCondition struct {
	Key      string   `json:"key"`
	Operator string   `json:"operator"`
	Values   []string `json:"values,omitempty"`
}

type ReleaseDeployableSummary struct {
	ID        string `json:"id"`
	GraphQLID string `json:"graphql_id,omitempty"`
	Name      string `json:"name"`
}

type ReleaseDeployable struct {
	ID         string                `json:"id"`
	GraphQLID  string                `json:"graphql_id,omitempty"`
	Name       string                `json:"name"`
	Type       ReleaseDeployableType `json:"type"`
	URL        string                `json:"url"`
	IDURL      string                `json:"id_url"`
	CreatedAt  *Timestamp            `json:"created_at"`
	ArchivedAt *Timestamp            `json:"archived_at"`
}

// ReleaseReference is an organization-scoped build reference.
type ReleaseReference struct {
	ID string `json:"id"`
}

// ReleaseDeployableVersion carries Identifier when Type is generic, and Digest when it is oci_image.
type ReleaseDeployableVersion struct {
	ID        string                `json:"id"`
	GraphQLID string                `json:"graphql_id,omitempty"`
	Type      ReleaseDeployableType `json:"type"`
	// Identifier is nil for generic versions published before deployables had types.
	Identifier   *string              `json:"identifier,omitempty"`
	Digest       *string              `json:"digest,omitempty"`
	Tag          *string              `json:"tag"`
	SourceURL    *string              `json:"source_url"`
	SourceBuild  *ReleaseReference    `json:"source_build"`
	PullRequests []ReleasePullRequest `json:"pull_requests"`
	CreatedBy    *ReleaseCreator      `json:"created_by"`
	URL          string               `json:"url"`
	IDURL        string               `json:"id_url"`
	CreatedAt    *Timestamp           `json:"created_at"`
	Yanked       bool                 `json:"yanked"`
	YankedAt     *Timestamp           `json:"yanked_at"`
	YankReason   *string              `json:"yank_reason"`
	// Warnings is only set by PublishVersion, when the publish was recorded despite a problem.
	Warnings []ReleasePublishWarning `json:"warnings,omitempty"`
}

// ReleasePublishWarningVersionYanked means the published Version is yanked.
const ReleasePublishWarningVersionYanked = "version_yanked"

// ReleasePublishWarning is a problem that didn't stop a publish from being recorded.
type ReleasePublishWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// MarshalJSON matches the API: generic versions always include identifier, null
// for legacy versions, and OCI image versions include only digest.
func (v ReleaseDeployableVersion) MarshalJSON() ([]byte, error) {
	type version ReleaseDeployableVersion
	if v.Type == ReleaseDeployableTypeGeneric {
		return json.Marshal(struct {
			version
			Identifier *string `json:"identifier"`
		}{version(v), v.Identifier})
	}
	return json.Marshal(version(v))
}

type ReleaseCreator struct {
	ID        string     `json:"id"`
	GraphQLID string     `json:"graphql_id"`
	Name      *string    `json:"name"`
	Email     *string    `json:"email"`
	AvatarURL *string    `json:"avatar_url"`
	CreatedAt *Timestamp `json:"created_at"`
}

// ReleasePullRequest is publisher-supplied, not a verified change inventory.
type ReleasePullRequest struct {
	URL           string `json:"url"`
	Provider      string `json:"provider,omitempty"`
	RepositoryURL string `json:"repository_url,omitempty"`
	ID            string `json:"id,omitempty"`
}

// ReleaseResourceStatus is computed from the Resource's observations when read.
// Every field but the Resource's identity is null until it is first observed.
type ReleaseResourceStatus struct {
	Resource        string     `json:"resource"`
	ResourceID      string     `json:"resource_id"`
	ActiveVersionID *string    `json:"active_version_id"`
	FirstSeenAt     *Timestamp `json:"first_seen_at"`
	LastSeenAt      *Timestamp `json:"last_seen_at"`
	Sequence        *int64     `json:"sequence"`
}

// ReleaseResourceObservation is a stored observation, without the write-only
// created flag. Resource is the Resource's current name.
type ReleaseResourceObservation struct {
	ID         string     `json:"id"`
	GraphQLID  string     `json:"graphql_id,omitempty"`
	Resource   string     `json:"resource"`
	ResourceID string     `json:"resource_id"`
	Sequence   int64      `json:"sequence"`
	EventID    string     `json:"event_id"`
	Type       string     `json:"type"`
	VersionID  string     `json:"version_id"`
	OccurredAt *Timestamp `json:"occurred_at"`
	RecordedAt *Timestamp `json:"recorded_at"`
}

func releaseSegment(value string) string {
	return strings.ReplaceAll(url.PathEscape(value), "+", "%2B")
}

func (r ReleaseResourceRef) path() (string, error) {
	if (r.ID == "") == (r.Name == "") {
		return "", fmt.Errorf("resource requires exactly one of name or ID")
	}
	if r.ID != "" {
		return "releases/resources/by-id/" + releaseSegment(r.ID), nil
	}
	return "releases/resources/" + releaseSegment(r.Name), nil
}

func (r ReleaseDeployableRef) path() (string, error) {
	if (r.ID == "") == (r.Name == "") {
		return "", fmt.Errorf("deployable requires exactly one of name or ID")
	}
	if r.ID != "" {
		return "deployables/by-id/" + releaseSegment(r.ID), nil
	}
	return "deployables/" + releaseSegment(r.Name), nil
}

func (r ReleaseDashboardRef) path() (string, error) {
	if r.ID == "" {
		return "", fmt.Errorf("dashboard requires an ID")
	}
	return "dashboards/by-id/" + releaseSegment(r.ID), nil
}

func (r ReleaseVersionRef) path() (string, error) {
	if r.ID == "" {
		return "", fmt.Errorf("version requires an ID")
	}
	return "deployable-versions/by-id/" + releaseSegment(r.ID), nil
}

func releasesRead[T any](ctx context.Context, s *ReleasesService, org, path string, pathErr error, opt any) (T, *Response, error) {
	if pathErr == nil && opt != nil {
		path, pathErr = addOptions(path, opt)
	}
	return releasesRequest[T](ctx, s, http.MethodGet, org, path, pathErr, nil)
}

// releasesRequest shares request construction and response/error handling.
// Selector errors are checked before any HTTP request.
func releasesRequest[T any](ctx context.Context, s *ReleasesService, method, org, path string, pathErr error, body any) (T, *Response, error) {
	var zero T
	if pathErr != nil {
		return zero, nil, pathErr
	}
	u := "v2/organizations/" + releaseSegment(org) + "/" + path
	req, err := s.client.NewRequest(ctx, method, u, body)
	if err != nil {
		return zero, nil, err
	}
	// NewRequest's legacy relative URL resolver discards RawPath. Restore
	// escaped segments here without changing other services' URL behavior.
	escapedPath, _, _ := strings.Cut(u, "?")
	req.URL.RawPath = strings.TrimSuffix(s.client.BaseURL.EscapedPath(), "/") + "/" + escapedPath
	if method == http.MethodDelete {
		resp, err := s.client.Do(req, nil)
		return zero, resp, err
	}
	var result T
	resp, err := s.client.Do(req, &result)
	if err != nil {
		return zero, resp, err
	}
	return result, resp, nil
}

// ListResources includes archived Resources by default.
func (s *ReleasesService) ListResources(ctx context.Context, org string, opt *ReleasesResourceListOptions) (ReleasesPage[ReleaseResource], *Response, error) {
	var err error
	if opt != nil && opt.Deployable != "" && opt.DeployableID != "" {
		err = fmt.Errorf("resource list accepts at most one of deployable or deployable ID")
	}
	return releasesRead[ReleasesPage[ReleaseResource]](ctx, s, org, "releases/resources", err, opt)
}

// ListDashboards returns the organization's dashboards, newest first.
func (s *ReleasesService) ListDashboards(ctx context.Context, org string, opt *ReleasesDashboardListOptions) (ReleasesPage[ReleaseDashboard], *Response, error) {
	return releasesRead[ReleasesPage[ReleaseDashboard]](ctx, s, org, "dashboards", nil, opt)
}

func (s *ReleasesService) CreateDashboard(ctx context.Context, org string, input ReleaseDashboardCreate) (ReleaseDashboard, *Response, error) {
	return releasesRequest[ReleaseDashboard](ctx, s, http.MethodPost, org, "dashboards", nil, input)
}

func (s *ReleasesService) GetDashboard(ctx context.Context, org string, ref ReleaseDashboardRef) (ReleaseDashboard, *Response, error) {
	path, err := ref.path()
	return releasesRead[ReleaseDashboard](ctx, s, org, path, err, nil)
}

func (s *ReleasesService) UpdateDashboard(ctx context.Context, org string, ref ReleaseDashboardRef, input ReleaseDashboardUpdate) (ReleaseDashboard, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseDashboard](ctx, s, http.MethodPatch, org, path, err, input)
}

func (s *ReleasesService) DeleteDashboard(ctx context.Context, org string, ref ReleaseDashboardRef) (*Response, error) {
	path, err := ref.path()
	_, resp, err := releasesRequest[struct{}](ctx, s, http.MethodDelete, org, path, err, nil)
	return resp, err
}

func (s *ReleasesService) GetResource(ctx context.Context, org string, ref ReleaseResourceRef) (ReleaseResource, *Response, error) {
	path, err := ref.path()
	return releasesRead[ReleaseResource](ctx, s, org, path, err, nil)
}

// GetResourceStatus reads one Resource's status. There is no list of statuses:
// read one status per Resource.
func (s *ReleasesService) GetResourceStatus(ctx context.Context, org string, ref ReleaseResourceRef) (ReleaseResourceStatus, *Response, error) {
	path, err := ref.path()
	return releasesRead[ReleaseResourceStatus](ctx, s, org, path+"/status", err, nil)
}

// ListResourceObservations lists observations newest first: by the Resource's
// sequence when filtered to one Resource, otherwise by recorded time.
func (s *ReleasesService) ListResourceObservations(ctx context.Context, org string, opt *ReleasesResourceObservationListOptions) (ReleasesPage[ReleaseResourceObservation], *Response, error) {
	var err error
	if opt != nil && opt.Resource != "" && opt.ResourceID != "" {
		err = fmt.Errorf("observation history accepts at most one of resource or resource ID")
	}
	return releasesRead[ReleasesPage[ReleaseResourceObservation]](ctx, s, org, "releases/observations", err, opt)
}

// ListDeployables lists all Deployables. Use ListDeployablesWithOptions to filter them.
func (s *ReleasesService) ListDeployables(ctx context.Context, org string, opt *ReleasesListOptions) (ReleasesPage[ReleaseDeployable], *Response, error) {
	return releasesRead[ReleasesPage[ReleaseDeployable]](ctx, s, org, "deployables", nil, opt)
}

// ListDeployablesWithOptions filters Deployables by name, archive state, and type.
func (s *ReleasesService) ListDeployablesWithOptions(ctx context.Context, org string, opt *ReleasesDeployableListOptions) (ReleasesPage[ReleaseDeployable], *Response, error) {
	return releasesRead[ReleasesPage[ReleaseDeployable]](ctx, s, org, "deployables", nil, opt)
}

func (s *ReleasesService) GetDeployable(ctx context.Context, org string, ref ReleaseDeployableRef) (ReleaseDeployable, *Response, error) {
	path, err := ref.path()
	return releasesRead[ReleaseDeployable](ctx, s, org, path, err, nil)
}

// ListVersions lists publications newest first, including yanked and legacy rows.
func (s *ReleasesService) ListVersions(ctx context.Context, org string, ref ReleaseDeployableRef, opt *ReleasesListOptions) (ReleasesPage[ReleaseDeployableVersion], *Response, error) {
	path, err := ref.path()
	return releasesRead[ReleasesPage[ReleaseDeployableVersion]](ctx, s, org, path+"/versions", err, opt)
}

func (s *ReleasesService) GetVersion(ctx context.Context, org string, ref ReleaseVersionRef) (ReleaseDeployableVersion, *Response, error) {
	path, err := ref.path()
	return releasesRead[ReleaseDeployableVersion](ctx, s, org, path, err, nil)
}

// CreateResource registers a Resource with a fixed Deployable and optional labels.
func (s *ReleasesService) CreateResource(ctx context.Context, org string, input ReleaseResourceCreate) (ReleaseResource, *Response, error) {
	_, err := input.Deployable.path()
	return releasesRequest[ReleaseResource](ctx, s, http.MethodPost, org, "releases/resources", err, input)
}

// UpdateResource renames and/or replaces labels in one request, by name or ID.
// Archived Resources accept only name-only updates.
func (s *ReleasesService) UpdateResource(ctx context.Context, org string, ref ReleaseResourceRef, input ReleaseResourceUpdate) (ReleaseResource, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseResource](ctx, s, http.MethodPatch, org, path, err, input)
}

// UpdateDeployable renames an active or archived deployable by name or ID without changing its publications.
func (s *ReleasesService) UpdateDeployable(ctx context.Context, org string, ref ReleaseDeployableRef, input ReleaseDeployableUpdate) (ReleaseDeployable, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseDeployable](ctx, s, http.MethodPatch, org, path, err, input)
}

func (s *ReleasesService) CreateDeployable(ctx context.Context, org string, input ReleaseDeployableCreate) (ReleaseDeployable, *Response, error) {
	return releasesRequest[ReleaseDeployable](ctx, s, http.MethodPost, org, "deployables", nil, input)
}

// PublishVersion creates a Version (HTTP 201). If the deployable already has a Version
// with the input's Identifier or Digest and Tag, it returns that Version unchanged
// (HTTP 200), so a failed publish can be retried. Each accepted publish records its own
// provenance. The same Identifier or Digest with a different Tag fails (HTTP 409).
// Publishing a yanked Version again succeeds, with a warning in the result's Warnings.
// It does not upload content.
func (s *ReleasesService) PublishVersion(ctx context.Context, org string, deployable ReleaseDeployableRef, input ReleaseVersionPublish) (ReleaseDeployableVersion, *Response, error) {
	path, err := deployable.path()
	return releasesRequest[ReleaseDeployableVersion](ctx, s, http.MethodPost, org, path+"/versions", err, input)
}

// YankVersion marks only this publication. Repeated yanks preserve the original
// time and reason; other Versions with the same tag are unaffected.
func (s *ReleasesService) YankVersion(ctx context.Context, org string, ref ReleaseVersionRef, input ReleaseVersionYank) (ReleaseDeployableVersion, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseDeployableVersion](ctx, s, http.MethodPost, org, path+"/yank", err, input)
}

// AppendResourceObservations reports 1–100 events in input order. Each event
// names its Resource, so one batch can report several. The batch is atomic. The
// API returns 201 when all are new, or 200 when any event is a replay. Callers
// own event IDs and recovery from unknown outcomes; this method does not generate
// IDs or retry transport/server errors. The client's configured rate-limit retries apply.
func (s *ReleasesService) AppendResourceObservations(ctx context.Context, org string, events []ReleaseResourceObservationCreate) ([]ReleaseResourceObservationWriteResult, *Response, error) {
	var err error
	for _, event := range events {
		if (event.Resource == "") == (event.ResourceID == "") {
			err = fmt.Errorf("observation requires exactly one of resource or resource ID")
			break
		}
	}
	input := struct {
		Events []ReleaseResourceObservationCreate `json:"events"`
	}{Events: events}
	return releasesRequest[[]ReleaseResourceObservationWriteResult](ctx, s, http.MethodPost, org, "releases/observations", err, input)
}

// ArchiveResource keeps the Resource's history and name. Archived Resources still accept observations.
func (s *ReleasesService) ArchiveResource(ctx context.Context, org string, ref ReleaseResourceRef) (ReleaseResource, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseResource](ctx, s, http.MethodPost, org, path+"/archive", err, struct{}{})
}

func (s *ReleasesService) UnarchiveResource(ctx context.Context, org string, ref ReleaseResourceRef) (ReleaseResource, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseResource](ctx, s, http.MethodPost, org, path+"/unarchive", err, struct{}{})
}

func (s *ReleasesService) ArchiveDeployable(ctx context.Context, org string, ref ReleaseDeployableRef) (ReleaseDeployable, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseDeployable](ctx, s, http.MethodPost, org, path+"/archive", err, struct{}{})
}

func (s *ReleasesService) UnarchiveDeployable(ctx context.Context, org string, ref ReleaseDeployableRef) (ReleaseDeployable, *Response, error) {
	path, err := ref.path()
	return releasesRequest[ReleaseDeployable](ctx, s, http.MethodPost, org, path+"/unarchive", err, struct{}{})
}
