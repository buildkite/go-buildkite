package buildkite

import (
	"context"
	"fmt"
	"net/url"
)

// OrganizationsService handles communication with the organization related
// methods of the buildkite API.
//
// buildkite API docs: https://buildkite.com/docs/api/organizations
type OrganizationsService struct {
	client *Client
}

// Organization represents a buildkite organization.
type Organization struct {
	ID           string     `json:"id,omitempty"`
	GraphQLID    string     `json:"graphql_id,omitempty"`
	URL          string     `json:"url,omitempty"`
	WebURL       string     `json:"web_url,omitempty"`
	Name         string     `json:"name,omitempty"`
	Slug         string     `json:"slug,omitempty"`
	Repository   string     `json:"repository,omitempty"`
	PipelinesURL string     `json:"pipelines_url,omitempty"`
	EmojisURL    string     `json:"emojis_url,omitempty"`
	AgentsURL    string     `json:"agents_url,omitempty"`
	CreatedAt    *Timestamp `json:"created_at,omitempty"`
}

// OrganizationListOptions specifies the optional parameters to the
// OrganizationsService.List method.
type OrganizationListOptions struct{ ListOptions }

// List the organizations for the current user.
//
// buildkite API docs: https://buildkite.com/docs/api/organizations#list-organizations
func (os *OrganizationsService) List(ctx context.Context, opt *OrganizationListOptions) ([]Organization, *Response, error) {
	u := "v2/organizations"
	u, err := addOptions(u, opt)
	if err != nil {
		return nil, nil, err
	}

	req, err := os.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return nil, nil, err
	}

	var orgs []Organization
	resp, err := os.client.Do(req, &orgs)
	if err != nil {
		return nil, resp, err
	}

	return orgs, resp, err
}

// Get fetches an organization
//
// buildkite API docs: https://buildkite.com/docs/api/organizations#get-an-organization
func (os *OrganizationsService) Get(ctx context.Context, slug string) (Organization, *Response, error) {
	u := fmt.Sprintf("v2/organizations/%s", slug)
	req, err := os.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return Organization{}, nil, err
	}

	var organization Organization
	resp, err := os.client.Do(req, &organization)
	if err != nil {
		return Organization{}, resp, err
	}

	return organization, resp, err
}

// HostedAgentLimits reports effective policy limits, not live usage or remaining
// capacity. When Status is "not_applicable", only ObservedAt is also populated.
type HostedAgentLimits struct {
	Status                string                            `json:"status"`
	ObservedAt            *Timestamp                        `json:"observed_at"`
	Source                string                            `json:"source,omitempty"`
	Limits                *HostedAgentLimitValues           `json:"limits,omitempty"`
	UnsetLimits           []string                          `json:"unset_limits,omitzero"`
	PlatformLimits        map[string]HostedAgentLimitValues `json:"platform_limits,omitempty"`
	AllowedInstanceShapes []string                          `json:"allowed_instance_shapes,omitzero"`
	DailyUsage            *HostedAgentDailyUsageLinks       `json:"daily_usage,omitempty"`
}

// HostedAgentLimitValues applies to an organization or one of its platforms.
// A nil value means the limit is unknown or unset. Zero is an explicit limit.
type HostedAgentLimitValues struct {
	Concurrency *int `json:"concurrency"`
	VCPUs       *int `json:"vcpus"`
	MemoryGB    *int `json:"memory_gb"`
	VCPUMinutes *int `json:"vcpu_minutes"`
}

// HostedAgentDailyUsageLinks points to historical usage for hosted agents.
type HostedAgentDailyUsageLinks struct {
	HostedJobs             string `json:"hosted_jobs"`
	HostedConcurrentAgents string `json:"hosted_concurrent_agents"`
}

// GetHostedAgentLimits fetches an organization's hosted agent limits and allowed
// instance shapes. The token requires the read_usages scope.
func (os *OrganizationsService) GetHostedAgentLimits(ctx context.Context, slug string) (HostedAgentLimits, *Response, error) {
	u := fmt.Sprintf("v2/organizations/%s/hosted-agent-limits", url.PathEscape(slug))
	req, err := os.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return HostedAgentLimits{}, nil, err
	}

	var limits HostedAgentLimits
	resp, err := os.client.Do(req, &limits)
	if err != nil {
		return HostedAgentLimits{}, resp, err
	}
	return limits, resp, nil
}
