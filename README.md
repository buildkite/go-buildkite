# buildkite-go [![Go Reference](https://pkg.go.dev/badge/github.com/buildkite/go-buildkite.svg)](https://pkg.go.dev/github.com/buildkite/go-buildkite/v5) [![Build status](https://badge.buildkite.com/b16a0d730b8732a1cfba06068f8450aa7cc4b2cf40eb6e6717.svg?branch=master)](https://buildkite.com/buildkite/go-buildkite)

A [Go](http://golang.org) library and client for the [Buildkite API](https://buildkite.com/docs/api). This project draws a lot of its structure and testing methods from [go-github](https://github.com/google/go-github).

# Usage

To get the package, execute:

```
go get github.com/buildkite/go-buildkite/v5
```

Simple shortened example for listing all pipelines:

```go
import (
    "github.com/buildkite/go-buildkite/v5"
    "github.com/alecthomas/kingpin/v2"
)

var (
    apiToken = kingpin.Flag("token", "API token").Required().String()
    org = kingpin.Flag("org", "Organization slug").Required().String()
)

client, err := buildkite.NewOpts(buildkite.WithTokenAuth(*apiToken))

if err != nil {
	log.Fatalf("client config failed: %s", err)
}

pipelines, _, err := client.Pipelines.List(*org, nil)
```

## Test Engine workflows

Use `client.TestWorkflows` to list and inspect workflows within a suite.
Suite paths accept a slug or UUID. Requests require `read_suites`.

Response types include monitor conditions, filters, alarm/recovery action
configuration, identity, and links. Pointer fields distinguish absent fields
from zero thresholds or null labels. Webhook endpoints retain the API's redaction.
Unknown response types remain readable, and unknown response fields are ignored.

```go
workflow, _, err := client.TestWorkflows.Get(ctx, org, suite, workflowID)
```

See the [workflow example](test_workflows_example_test.go) for listing
and inspection. Unavailable or unauthorized requests return errors rather than
an empty workflow list. Workflow writes and event history are not included.

## Test Scheduler pools

Use `client.TestPools.List`, `Get`, and `GetMetrics` for read-only scheduler
inspection. Test Scheduler is pre-GA and requires API enablement and
`read_test_pool`, with access to the build and suite. These reads do not require
`read_suites`; separate build/pipeline discovery calls need their own scopes.

```go
page, _, err := client.TestPools.List(ctx, org, &buildkite.TestPoolsListOptions{
    PipelineID: pipelineUUID,
    BuildID:    buildUUID,
})
pool, _, err := client.TestPools.Get(ctx, org, poolUUID, buildUUID)
metrics, _, err := client.TestPools.GetMetrics(ctx, org, poolUUID, buildUUID)
```

Listing returns one page with opaque cursor links. Use `page.Links.Next.ToOptions()`
or `page.Links.Previous.ToOptions()` to retain filters for another request; check
that the link is nonempty first. No pages are fetched automatically.
Metrics are replica-backed snapshots at `ObservedAt`: neither `Drained` nor zero
active leases alone proves completion or success. API errors remain errors; a
404 does not distinguish missing, inaccessible, expired, or gated resources.

## Migrating to v5 update payloads

Version 5 changes update request structs so PATCH requests can distinguish
"leave this field unchanged" from "send this field with an empty value".

Update fields that can be cleared now use `buildkite.Optional[T]`. The zero
value omits the field. Wrap values with `buildkite.Some(...)` when the field
should be sent, including empty strings, empty maps, empty slices, `0`, or
`false`.

Use initialized empty slices and maps when the API expects `[]` or `{}`. Nil
slices and maps wrapped with `buildkite.Some(...)` are encoded as `null`.

```go
_, _, err := client.Pipelines.Update(ctx, org, pipelineSlug, buildkite.UpdatePipeline{
    Description:              buildkite.Some(""),
    Tags:                     buildkite.Some([]string{}),
    SkipQueuedBranchBuilds:   buildkite.Some(false),
})
```

```go
_, _, err := client.PipelineSchedules.Update(ctx, org, pipelineSlug, scheduleID, buildkite.UpdatePipelineSchedule{
    Env:     buildkite.Some(map[string]string{}),
    Enabled: buildkite.Some(false),
})
```

Leaving an `Optional[T]` unset omits that field from the PATCH body:

```go
_, _, err := client.Clusters.Update(ctx, org, clusterID, buildkite.ClusterUpdate{
    Name: buildkite.Some("macOS builders"),
    // Description is unchanged.
})
```

Use `buildkite.Null[T]()` to send explicit JSON `null` for a nullable field.
For example, `BranchConfiguration: buildkite.Null[string]()` clears the stored
pipeline branch filter. `buildkite.Some("")` still sends an empty string, not null.
Only use `Null` where the API accepts null.

Some create/update request types were split so create calls keep plain required
values while update calls use presence-aware fields:

- `ClusterTokenCreateUpdate` is now `ClusterTokenCreate` and `ClusterTokenUpdate`.
- `PipelineTemplateCreateUpdate` is now `PipelineTemplateCreate` and `PipelineTemplateUpdate`.
- `CreateTeam` is still used for team creation; `UpdateTeam` is now used for team updates.
- `TestSuitesService.Update` now takes `TestSuiteUpdate`.

## Cluster token permissions and queues

`ClusterTokenCreate` and `ClusterTokenUpdate` accept `Permissions`,
`AllowAllQueues`, and `AllowedQueueIDs` as optional fields. Omission uses server
defaults on create (including all queues) and preserves existing values on
update. `Some([]string{})` explicitly grants no actions or clears queue bindings;
use initialized empty slices, not nil slices or `Null`, for these arrays.

```go
token, _, err := client.ClusterTokens.Create(ctx, org, clusterID, buildkite.ClusterTokenCreate{
    Permissions:    buildkite.Some([]string{"run_jobs", "upload_artifacts"}),
    AllowAllQueues: buildkite.Some(false),
    AllowedQueueIDs: buildkite.Some([]string{queueUUID}),
})
```

Queue IDs are REST queue UUIDs, not GraphQL IDs. Creating a restricted token
requires explicit `AllowedQueueIDs`; `Some(false)` with `Some([]string{})` is
valid and permits no queues. All-queues access cannot accompany nonempty queue
IDs. To switch a restricted token to all queues, update with
`AllowAllQueues: Some(true)` and `AllowedQueueIDs: Some([]string{})`.

The server controls feature availability and validates permissions and queue
bindings. Responses omit the new fields when the corresponding features are
disabled. `ClusterToken` retains this distinction: nil permission/queue slices
and a nil `AllowAllQueues` are absent when marshaled, while empty slices and an
explicit false are retained as `[]` and `false`.

## Agent access revocation

Deleting a cluster token or an agent trust policy stops new agents registering
with it, but agents that already registered keep running. `RevokeAgentAccess`
on `client.ClusterTokens` or `client.AgentTrustPolicies` also disconnects those
agents. It deletes the token or policy if needed and returns once the work is
queued. Poll `ClusterTokens.List` with `IncludeRevoked`, or
`AgentTrustPolicies.Get` with `IncludeDeleted`, until
`AgentAccessRevocationCompletedAt` is set.

## Agent trust policies

`client.AgentTrustPolicies` manages the OIDC trust policies that let agents
register in a cluster without a cluster token. `List` uses cursor pagination;
follow `Links.Next.ToOptions()` for the next page.

Set `OIDCSubject` to the exact subject of the token. Use `OIDCClaimConditions`
for additional checks using CEL, such as `claims.repository_owner_id == "123"`.

`AgentTrustPolicyUpdate` only sends the fields you set. `Null[string]()` clears
`AllowedIPAddresses` (any IP) or `OIDCClaimConditions`. Queue IDs sent without
`AllowAllQueues` restrict the policy to those queues, and `AllowAllQueues:
Some(true)` clears the queue bindings. The API rejects `AllowAllQueues:
Some(true)` together with nonempty `AllowedQueueIDs`.

```go
policy, _, err := client.AgentTrustPolicies.Update(ctx, org, clusterID, policyID, buildkite.AgentTrustPolicyUpdate{
    AllowedQueueIDs:    buildkite.Some([]string{queueUUID}),
    AllowedIPAddresses: buildkite.Null[string](),
    Enabled:            buildkite.Some(false),
})
```

## GitHub pipeline settings

Use `GitHubSettingsInput` in `CreatePipeline.ProviderSettings` or
`UpdatePipeline.ProviderSettings` to send only the settings you specify.
Unset fields are omitted, `Some(false)` sends false, and `Null[string]()` clears
`FilterCondition` or `PullRequestBranchFilterConfiguration`.

```go
_, _, err := client.Pipelines.Update(ctx, org, pipelineSlug, buildkite.UpdatePipeline{
    BranchConfiguration:       buildkite.Null[string](),
    SkipQueuedBranchBuilds:    buildkite.Some(false),
    CancelRunningBranchBuilds: buildkite.Some(false),
    ProviderSettings: buildkite.Some[buildkite.ProviderSettings](&buildkite.GitHubSettingsInput{
        GitHubActionsMode:                 buildkite.Some(true),
        GitHubWorkflowAccessTokensEnabled: buildkite.Some(true),
        PublishCommitStatus:              buildkite.Some(false),
        TriggerMode:                      buildkite.Some("none"),
    }),
})
```

Pipeline responses still decode GitHub settings as `*GitHubSettings`. The new
GHAC and baseline boolean fields use pointers so absent fields stay absent and
explicit false values survive JSON readback. Existing fields and legacy
`GitHubSettings` writes keep their previous behavior, including sending every
existing boolean. Use `GitHubSettingsInput` for partial writes instead of
resending response settings. Existing response string fields still decode null
as an empty string; use the request type to choose omission, null, or a string.

On create, an omitted `CreatePipeline.BranchConfiguration` uses the API's null
default. On update, use `Null[string]()` to clear an existing branch filter.

These fields represent configuration, not server feature availability. They do
not create a GitHub Actions pipeline trigger or repository webhook. Follow the
[native GHAC setup](https://buildkite.com/docs/pipelines/migration/run-github-actions-workflows)
for the complete settings and separate trigger request. GitHub Enterprise
Server is not supported by native GHAC setup or workflow access tokens.

## Pipeline template assignment

Set `CreatePipeline.PipelineTemplateUUID` to create a pipeline backed by an
existing template. Leave `Configuration` and `Steps` unset; no placeholder YAML
is required. Without a template, supply YAML configuration or visual steps as
appropriate for the pipeline. The server validates template availability and
configuration requirements.

```go
pipeline, _, err := client.Pipelines.Create(ctx, org, buildkite.CreatePipeline{
    Name:                 "Example",
    Repository:           "https://github.com/example/repo.git",
    ClusterID:            clusterID,
    PipelineTemplateUUID: templateUUID,
})
```

On update, use `PipelineTemplateUUID: buildkite.Some(templateUUID)` to assign a
template, or `PipelineTemplateUUID: buildkite.Null[string]()` to remove the
assignment. Leaving the field unset preserves the existing assignment. If
needed, supply replacement `Configuration` in the same update. Pipeline
responses expose `PipelineTemplateUUID` as `*string`; null or absent values
decode as nil.

## Traditional GitHub webhook processing

Use `client.Pipelines.GetGitHubWebhookProcessing(ctx, org, pipelineSlug)` to
read processing state. `EnableGitHubWebhookProcessing` and
`DisableGitHubWebhookProcessing` enable and disable it. All three return
`(GitHubWebhookProcessing, *Response, error)`. The state includes `URL`,
`Enabled`, nullable `DisabledAt` (`*Timestamp`), and nullable `DisabledBy`
(`*string`, the user's name). Repeated enable or disable requests return the
current state.

These methods use GET, PUT, and DELETE on the pipeline's `github-webhooks`
endpoint, with no request body. They require Full Access to the pipeline and
`read_pipelines` for get or `write_pipelines` for enable/disable. Availability
depends on organization enrollment and a GitHub or GitHub Enterprise provider.
Permission/scope failures and availability/provider 404 responses remain API
errors; the client does not treat them as disabled state.

Disabling processing does not delete repository webhooks or disable dedicated
GitHub Actions pipeline triggers. `AddWebhook` remains the separate POST
`webhook` operation that creates a repository webhook.

See the [examples](https://github.com/buildkite/go-buildkite/tree/master/examples) directory for additional examples.

Note: not all API features are supported by `go-buildkite` just yet. If you need a feature, please make an [issue](https://github.com/buildkite/go-buildkite/issues) or submit a pull request.

## Job concurrency context

Use `client.Jobs.GetJobConcurrencyByOrg(ctx, org, jobID)` or
`client.Jobs.GetJobConcurrency(ctx, org, pipeline, buildNumber, jobID)` to read
`JobConcurrency`. Both require `read_builds` and a server with the job concurrency
endpoint available.

The response preserves nullable group, target limit, cluster ID, and state
timestamp fields. `JobsAhead` preserves the server's items, order, scope, and
notice. For a limited target, the server reads a bounded set of jobs ahead, then
leaves out jobs the caller's token cannot access. It returns the rest without
reading further to replace omitted jobs. The existing UI also reads a bounded
set and returns the list only if the viewer can access every selected job;
otherwise it returns 204 with no list.

Each `JobsAhead.Items` entry includes that job's own `ConcurrencyLimit`,
`ConcurrencyMethod` (`ordered` or `eager`), and `Priority.Number`, including zero.
The limit can be nil; the method is nil when historical step data is absent.
These are per-job settings, not a group-wide limit or scheduler-effective priority.

`JobsAhead.Scope` is
`subset_of_active_jobs_ahead_within_callers_scope_and_internal_limit`.
`JobsAhead.Notice` preserves the server's warning:

> Submission order is not execution order. This is not a complete list of jobs holding up this job because of concurrency limits; an empty list does not establish that there are no blockers.

This is not pagination, a full group, causal blockers, or future execution order.
Other target states retain their configuration but return empty items. An empty
list does not establish that there are no blockers. Copied from the job UI, only
the first returned item may have `CurrentStateSince`; even that timestamp may be
nil. General job REST endpoints already existed; this adds typed access to the
new concurrency-context REST endpoint.

# Releasing

Merging a reviewed release PR into `main` authorizes publication. There is no manual tagging or release unblock step.

1. Generate release notes with [ghch](https://github.com/Songmu/ghch): `ghch --format=markdown --next-version=v<next-version-number>`.
2. Add the new stable `v5.x.y` section at the top of `CHANGELOG.md` and review its contents. Do not edit `version.go`; it reads the version from Go module build info.
3. Open a PR to `main` titled `release: v5.x.y` with the `release` label. Buildkite validates the title, label, version order, and changelog notes. If you edit the title or labels after CI starts, rerun the Buildkite build.
4. Merge the PR with a merge commit or squash merge. Do not use a multi-commit rebase merge, because publication checks the PR merge commit.
5. After merge, the `go-buildkite-release` pipeline verifies the merge-time PR title and `release` label, runs lint and tests, creates the `v5.x.y` tag, and publishes the new `CHANGELOG.md` section as the GitHub Release notes. Post-merge title or label edits do not change authorization.

If publication fails, retry the `Publish release` job in the same Buildkite build. Retries resume if the tag already points to that commit, skip already-published releases, and never move an existing tag.

## Buildkite release setup

The dedicated `go-buildkite-release` pipeline loads `.buildkite/pipeline.release.yml` and runs only on `main` push webhooks. Keep the publishing token off the cluster that runs PR builds.

Before enabling the `main` push trigger on `go-buildkite-release`:

1. Merge `.buildkite/pipeline.release.yml` and require approval after the last push on `main`.
2. Create the `GO_BUILDKITE_RELEASE_TOKEN` secret in the release pipeline's cluster. Use a GitHub token scoped to `buildkite/go-buildkite` with Contents write access.
3. Restrict `GO_BUILDKITE_RELEASE_TOKEN` with an agent access policy that allows only `main` webhook builds of `go-buildkite-release`:

```yaml
- pipeline_id: "<go-buildkite-release pipeline ID>"
  build_branch: "main"
  build_source: "webhook"
```

The release step uses read-only `MISE_GITHUB_TOKEN` (with pull request read access) to inspect PR metadata and event history. It requests `GO_BUILDKITE_RELEASE_TOKEN` only after authorization, changelog validation, lint, tests, and tag checks pass.

# License

This library is distributed under the BSD-style license found in the LICENSE file.
