package buildkite

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// AgentTrustPoliciesService handles communication with the agent trust policy
// methods of the Buildkite API. Agent trust policies let agents register in a
// cluster with an OIDC token from an external issuer instead of a cluster
// token. Every method requires the manage_cluster permission on the cluster.
type AgentTrustPoliciesService struct {
	client *Client
}

// AgentTrustPolicy represents an agent trust policy in a cluster.
type AgentTrustPolicy struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name,omitempty"`
	URL        string `json:"url,omitempty"`
	WebURL     string `json:"web_url,omitempty"`
	ClusterURL string `json:"cluster_url,omitempty"`
	// OIDCAudience is the audience agents must request in their OIDC token. The
	// server derives it from the policy, so it can't be set.
	OIDCAudience        string         `json:"oidc_audience,omitempty"`
	OIDCIssuer          string         `json:"oidc_issuer,omitempty"`
	OIDCSubject         string         `json:"oidc_subject,omitempty"`
	OIDCClaims          map[string]any `json:"oidc_claims,omitempty"`
	OIDCClaimConditions *string        `json:"oidc_claim_conditions,omitempty"`
	Permissions         []string       `json:"permissions,omitempty"`
	// AllowedIPAddresses is a space-separated list of CIDR ranges. Nil means
	// agents can register from any IP address.
	AllowedIPAddresses *string                     `json:"allowed_ip_addresses,omitempty"`
	AllowAllQueues     bool                        `json:"allow_all_queues"`
	AllowedQueueIDs    []string                    `json:"allowed_queue_ids,omitempty"`
	Enabled            bool                        `json:"enabled"`
	SigningKeys        AgentTrustPolicySigningKeys `json:"signing_keys"`
	LastUsedAt         *Timestamp                  `json:"last_used_at,omitempty"`
	CreatedAt          *Timestamp                  `json:"created_at,omitempty"`
	UpdatedAt          *Timestamp                  `json:"updated_at,omitempty"`
	// DeletedAt is set on deleted policies, which the API only returns when
	// IncludeDeleted is set.
	DeletedAt                        *Timestamp `json:"deleted_at,omitempty"`
	AgentAccessRevokedAt             *Timestamp `json:"agent_access_revoked_at,omitempty"`
	AgentAccessRevocationCompletedAt *Timestamp `json:"agent_access_revocation_completed_at,omitempty"`
}

// AgentTrustPolicySigningKeys reports whether Buildkite holds usable signing
// keys from the policy's OIDC issuer. When Usable is false, new agents can't
// register with the policy, and LastError says why the last fetch failed.
type AgentTrustPolicySigningKeys struct {
	Usable    bool       `json:"usable"`
	FetchedAt *Timestamp `json:"fetched_at,omitempty"`
	ExpiresAt *Timestamp `json:"expires_at,omitempty"`
	LastError *string    `json:"last_error,omitempty"`
}

// AgentTrustPolicyCreate represents the request body for creating an agent
// trust policy. Omitted fields take the server defaults: no claims or claim
// conditions, no permissions, any IP address, all queues, and enabled.
// Creating fetches the issuer's signing keys and fails with a 422 if it can't.
type AgentTrustPolicyCreate struct {
	Name        string `json:"name"`
	OIDCIssuer  string `json:"oidc_issuer"`
	OIDCSubject string `json:"oidc_subject"`
	// OIDCClaims are exact claim values the token must carry.
	OIDCClaims Optional[map[string]any] `json:"oidc_claims,omitzero"`
	// OIDCClaimConditions is an expression the token's claims must satisfy.
	OIDCClaimConditions Optional[string] `json:"oidc_claim_conditions,omitzero"`
	// Permissions lists agent actions. Nil slices encode as null, not [].
	Permissions Optional[[]string] `json:"permissions,omitzero"`
	// AllowedIPAddresses is a space-separated list of CIDR ranges.
	AllowedIPAddresses Optional[string] `json:"allowed_ip_addresses,omitzero"`
	// AllowAllQueues defaults to true, or to false when AllowedQueueIDs is a
	// nonempty list. If false, AllowedQueueIDs is required. A nonempty
	// AllowedQueueIDs can't be combined with AllowAllQueues set to true.
	AllowAllQueues Optional[bool] `json:"allow_all_queues,omitzero"`
	// AllowedQueueIDs contains queue UUIDs in the policy's cluster.
	AllowedQueueIDs Optional[[]string] `json:"allowed_queue_ids,omitzero"`
	Enabled         Optional[bool]     `json:"enabled,omitzero"`
}

// AgentTrustPolicyUpdate represents the request body for updating an agent
// trust policy. Omitted fields are unchanged. Use Null[string]() to clear
// OIDCClaimConditions or AllowedIPAddresses.
type AgentTrustPolicyUpdate struct {
	Name                Optional[string]         `json:"name,omitzero"`
	OIDCIssuer          Optional[string]         `json:"oidc_issuer,omitzero"`
	OIDCSubject         Optional[string]         `json:"oidc_subject,omitzero"`
	OIDCClaims          Optional[map[string]any] `json:"oidc_claims,omitzero"`
	OIDCClaimConditions Optional[string]         `json:"oidc_claim_conditions,omitzero"`
	// Permissions replaces the policy's permissions. Use Some([]string{}) to
	// remove them all; nil slices encode as null, not [].
	Permissions        Optional[[]string] `json:"permissions,omitzero"`
	AllowedIPAddresses Optional[string]   `json:"allowed_ip_addresses,omitzero"`
	// AllowAllQueues set to true clears the policy's queue bindings. It can't
	// be combined with a nonempty AllowedQueueIDs.
	AllowAllQueues Optional[bool] `json:"allow_all_queues,omitzero"`
	// AllowedQueueIDs replaces the policy's queue UUIDs. A nonempty list sent
	// without AllowAllQueues restricts the policy to those queues.
	AllowedQueueIDs Optional[[]string] `json:"allowed_queue_ids,omitzero"`
	// Enabled set to true on a policy without usable signing keys fetches them,
	// and fails with a 422 if it can't.
	Enabled Optional[bool] `json:"enabled,omitzero"`
}

// AgentTrustPolicyAgentAccessRevocation is the API's response to revoking the
// agent access of a trust policy.
type AgentTrustPolicyAgentAccessRevocation struct {
	ID                   string     `json:"id,omitempty"`
	DeletedAt            *Timestamp `json:"deleted_at,omitempty"`
	AgentAccessRevokedAt *Timestamp `json:"agent_access_revoked_at,omitempty"`
	// AgentAccessRevocationCompletedAt is nil until every agent that
	// registered with the policy has been disconnected.
	AgentAccessRevocationCompletedAt *Timestamp `json:"agent_access_revocation_completed_at,omitempty"`
}

// AgentTrustPoliciesListOptions selects one page of agent trust policies,
// newest first. Supply After or Before, never both. PerPage defaults to 30;
// the API accepts 1 to 100.
type AgentTrustPoliciesListOptions struct {
	After   string `url:"after,omitempty"`
	Before  string `url:"before,omitempty"`
	PerPage int    `url:"per_page,omitempty"`
	// IncludeDeleted includes deleted policies.
	IncludeDeleted bool `url:"include_deleted,omitempty"`
}

// AgentTrustPolicyGetOptions specifies the optional parameters to
// AgentTrustPoliciesService.Get.
type AgentTrustPolicyGetOptions struct {
	// IncludeDeleted returns the policy even if it has been deleted. Without
	// it, a deleted policy is a 404.
	IncludeDeleted bool `url:"include_deleted,omitempty"`
}

type AgentTrustPoliciesListLink string

// ToOptions extracts the cursor, page size and include_deleted filter from a
// pagination link.
func (l AgentTrustPoliciesListLink) ToOptions() (*AgentTrustPoliciesListOptions, error) {
	u, err := url.Parse(string(l))
	if err != nil {
		return nil, fmt.Errorf("parsing link: %w", err)
	}

	q := u.Query()
	opt := &AgentTrustPoliciesListOptions{
		After:          q.Get("after"),
		Before:         q.Get("before"),
		IncludeDeleted: q.Get("include_deleted") == "true",
	}

	if perPage := q.Get("per_page"); perPage != "" {
		opt.PerPage, err = strconv.Atoi(perPage)
		if err != nil {
			return nil, fmt.Errorf("parsing per_page: %w", err)
		}
	}

	return opt, nil
}

type AgentTrustPoliciesListLinks struct {
	Self     AgentTrustPoliciesListLink `json:"self,omitempty"`
	First    AgentTrustPoliciesListLink `json:"first,omitempty"`
	Previous AgentTrustPoliciesListLink `json:"prev,omitempty"`
	Next     AgentTrustPoliciesListLink `json:"next,omitempty"`
}

type AgentTrustPoliciesList struct {
	Items []AgentTrustPolicy          `json:"items"`
	Links AgentTrustPoliciesListLinks `json:"links"`
}

// List returns one page of a cluster's agent trust policies.
func (s *AgentTrustPoliciesService) List(ctx context.Context, org, clusterID string, opt *AgentTrustPoliciesListOptions) (AgentTrustPoliciesList, *Response, error) {
	u := fmt.Sprintf("v2/organizations/%s/clusters/%s/agent-trust-policies", org, clusterID)
	u, err := addOptions(u, opt)
	if err != nil {
		return AgentTrustPoliciesList{}, nil, err
	}

	req, err := s.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return AgentTrustPoliciesList{}, nil, err
	}

	var policies AgentTrustPoliciesList
	resp, err := s.client.Do(req, &policies)
	if err != nil {
		return AgentTrustPoliciesList{}, resp, err
	}

	return policies, resp, nil
}

// Get returns an agent trust policy by UUID.
func (s *AgentTrustPoliciesService) Get(ctx context.Context, org, clusterID, policyID string, opt *AgentTrustPolicyGetOptions) (AgentTrustPolicy, *Response, error) {
	u := fmt.Sprintf("v2/organizations/%s/clusters/%s/agent-trust-policies/%s", org, clusterID, policyID)
	u, err := addOptions(u, opt)
	if err != nil {
		return AgentTrustPolicy{}, nil, err
	}

	return s.do(ctx, "GET", u, nil)
}

// Create creates an agent trust policy in a cluster.
func (s *AgentTrustPoliciesService) Create(ctx context.Context, org, clusterID string, atpc AgentTrustPolicyCreate) (AgentTrustPolicy, *Response, error) {
	u := fmt.Sprintf("v2/organizations/%s/clusters/%s/agent-trust-policies", org, clusterID)
	return s.do(ctx, "POST", u, atpc)
}

// Update changes the fields set in atpu. Deleted policies can't be updated.
func (s *AgentTrustPoliciesService) Update(ctx context.Context, org, clusterID, policyID string, atpu AgentTrustPolicyUpdate) (AgentTrustPolicy, *Response, error) {
	u := fmt.Sprintf("v2/organizations/%s/clusters/%s/agent-trust-policies/%s", org, clusterID, policyID)
	return s.do(ctx, "PATCH", u, atpu)
}

// Delete soft-deletes an agent trust policy. New agents can't register with
// it, but agents that already registered keep running. Use RevokeAgentAccess
// to disconnect them too.
func (s *AgentTrustPoliciesService) Delete(ctx context.Context, org, clusterID, policyID string) (*Response, error) {
	u := fmt.Sprintf("v2/organizations/%s/clusters/%s/agent-trust-policies/%s", org, clusterID, policyID)
	req, err := s.client.NewRequest(ctx, "DELETE", u, nil)
	if err != nil {
		return nil, err
	}

	return s.client.Do(req, nil)
}

// RevokeAgentAccess deletes the policy if it isn't deleted already, and
// disconnects every agent that registered with it. Disconnection happens in
// the background; poll Get with IncludeDeleted until
// AgentAccessRevocationCompletedAt is set. It's safe to retry, including after
// a 503 when the server couldn't queue the work.
func (s *AgentTrustPoliciesService) RevokeAgentAccess(ctx context.Context, org, clusterID, policyID string) (AgentTrustPolicyAgentAccessRevocation, *Response, error) {
	u := fmt.Sprintf("v2/organizations/%s/clusters/%s/agent-trust-policies/%s/agent-access-revocation", org, clusterID, policyID)
	req, err := s.client.NewRequest(ctx, "PUT", u, nil)
	if err != nil {
		return AgentTrustPolicyAgentAccessRevocation{}, nil, err
	}

	var revocation AgentTrustPolicyAgentAccessRevocation
	resp, err := s.client.Do(req, &revocation)
	if err != nil {
		return AgentTrustPolicyAgentAccessRevocation{}, resp, err
	}

	return revocation, resp, nil
}

func (s *AgentTrustPoliciesService) do(ctx context.Context, method, u string, body any) (AgentTrustPolicy, *Response, error) {
	req, err := s.client.NewRequest(ctx, method, u, body)
	if err != nil {
		return AgentTrustPolicy{}, nil, err
	}

	var policy AgentTrustPolicy
	resp, err := s.client.Do(req, &policy)
	if err != nil {
		return AgentTrustPolicy{}, resp, err
	}

	return policy, resp, nil
}
