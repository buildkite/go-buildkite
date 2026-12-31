## [v5.44.0](https://github.com/buildkite/go-buildkite/compare/v5.43.0...v5.44.0) (2026-12-31)

An escaped slash (`%2F`) in a request path now stays escaped. Previously the client decoded it into a path separator, so an escaped identifier could reach a different endpoint. Callers that pass `%2F` to `NewRequest` and rely on it becoming `/` need updates.

`Jobs.UnblockJob` now sends field values only in the request body. Previously it also included them in the URL query. `TeamSuites.Create` now posts to the documented `/suites` endpoint instead of `/suite`.

`ValidatePayload` now returns an error for a malformed `X-Buildkite-Signature` header that previously caused a panic.

`TestRun` now includes `ExecutionsCount` and `ExecutionsCountByResult`. As a result, `TestRun` is no longer comparable. Code that compares it with `==` or uses it as a map key no longer compiles.

The Releases API interfaces are in preview. This release adds methods to manage label definitions and dashboards, and filters for listing resources, deployables and dashboards.

- Add execution counts to Test Engine runs [#481](https://github.com/buildkite/go-buildkite/pull/481) ([catkins](https://github.com/catkins))
- Return an error instead of panicking on malformed webhook signatures [#423](https://github.com/buildkite/go-buildkite/pull/423) ([RaphaelFakhri](https://github.com/RaphaelFakhri))
- Keep escaped slashes in request paths [#487](https://github.com/buildkite/go-buildkite/pull/487) ([mcncl](https://github.com/mcncl))
- Fix the path used to add a suite to a team [#486](https://github.com/buildkite/go-buildkite/pull/486) ([mcncl](https://github.com/mcncl))
- Send unblock fields only in the request body [#485](https://github.com/buildkite/go-buildkite/pull/485) ([mcncl](https://github.com/mcncl))
- Manage Releases labels and dashboards and filter lists before pagination [#483](https://github.com/buildkite/go-buildkite/pull/483) ([js-murph](https://github.com/js-murph))

## [v5.43.0](https://github.com/buildkite/go-buildkite/compare/v5.42.0...v5.43.0) (2026-12-21)

- Remove OIDCClaims from preview agent trust policies (currently in private preview) [#472](https://github.com/buildkite/go-buildkite/pull/472) ([moskyb](https://github.com/moskyb))

## [v5.42.0](https://github.com/buildkite/go-buildkite/compare/v5.41.0...v5.42.0) (2026-12-17)

`JobDiagnostics.ErrorItems()` decodes the error reports and log excerpt returned by `include=errors`. Callers can still access the raw JSON through `Errors.Items`.

- Add typed access to Job Diagnostics error reports and log excerpts [#478](https://github.com/buildkite/go-buildkite/pull/478) ([zero51](https://github.com/zero51))

## [v5.41.0](https://github.com/buildkite/go-buildkite/compare/v5.40.0...v5.41.0) (2026-12-17)

The Releases API interfaces are in preview. This release gives Releases deployables and their versions a type. `CreateDeployable` now requires `Type`, either `ReleaseDeployableTypeGeneric` or `ReleaseDeployableTypeOCIImage`, which cannot change later. `PublishVersion` now requires the deployable's `Type`, plus `Identifier` for `generic` or `Digest` for `oci_image`. Existing `ReleaseDeployableCreate{Name: ...}` and `ReleaseVersionPublish{Tag: ...}` literals still compile but leave these required fields empty. Callers that use the preview API need updates.

Publishing the same `Identifier` or `Digest` with the same `Tag` now returns the existing Version instead of creating another. Publishing it with a different `Tag` fails with a 409.

- Type Releases deployables and their versions [#473](https://github.com/buildkite/go-buildkite/pull/473) ([JakeGinnivan](https://github.com/JakeGinnivan))

## [v5.40.0](https://github.com/buildkite/go-buildkite/compare/v5.39.0...v5.40.0) (2026-12-16)

`ClusterQueueInsights.Resource.Key` lets you identify the queue without a separate API request. If the API omits the queue key, the field is an empty string.

- Expose the queue key in Queue Insights responses [#474](https://github.com/buildkite/go-buildkite/pull/474) ([zero51](https://github.com/zero51))

## [v5.39.0](https://github.com/buildkite/go-buildkite/compare/v5.38.0...v5.39.0) (2026-12-14)

This release adds support for managing Agent Trust Policies (currently in private preview) via the REST API. Trust policies allow your agents to register using OIDC tokens, rather than needing access to a long-lived cluster tokens.

It also adds the ability to revoke a cluster token and disconnect agents registered with it using `ClusterTokensService.RevokeAgentAccess`. Disconnection happens in the background; poll `ClusterTokens.List` with `IncludeRevoked` until `AgentAccessRevocationCompletedAt` is set.

- Add agent trust policies and agent access revocation [#470](https://github.com/buildkite/go-buildkite/pull/470) ([moskyb](https://github.com/moskyb))
- Preserve instance shape plan availability in job diagnostics [#466](https://github.com/buildkite/go-buildkite/pull/466) ([halogenandtoast](https://github.com/halogenandtoast))

## [v5.38.0](https://github.com/buildkite/go-buildkite/compare/v5.37.0...v5.38.0) (2026-12-09)

The Releases API interfaces are in preview. This release replaces Releases Targets, Components and Component Instances with Resources, at `/releases/resources` and `/releases/observations`. Every Target, Component, Component Instance and per-Target observation type and method is removed, including `ReleasesComponentInstanceListOptions`, `ReleasesObservationListOptions` and `ReleaseCatalogResolution`. Use `ReleaseResource*` with `ListResources`, `GetResource`, `CreateResource`, `UpdateResource`, `ArchiveResource`, `UnarchiveResource`, `GetResourceStatus`, `ListResourceObservations` and `AppendResourceObservations`. `ReleaseTargetLabelFilters` is now `ReleaseLabelFilters`. A version observation names a Deployable Version by `VersionID` instead of a tag, and there is no list of statuses: read each Resource's status with `GetResourceStatus`. Callers that use the preview API need updates.

- Replace Releases Targets, Components and Instances with Resources [#464](https://github.com/buildkite/go-buildkite/pull/464) ([hartror](https://github.com/hartror))

## [v5.37.0](https://github.com/buildkite/go-buildkite/compare/v5.36.0...v5.37.0) (2026-12-07)

The Releases API interfaces are in preview. This release renames Releases artifacts to deployables: the `ReleaseArtifact*` types are now `ReleaseDeployable*`, the artifact methods are now `ListDeployables`, `GetDeployable`, `CreateDeployable`, `UpdateDeployable`, `ArchiveDeployable` and `UnarchiveDeployable`, and `ReleaseComponent` and `ReleaseComponentCreate` use a `Deployable` field. Callers that use the preview API need updates.

`ClusterToken`, `ClusterTokenCreate` and `ClusterTokenUpdate` are no longer comparable. Code that compares them with `==` or uses them as map keys no longer compiles.

- Rename Releases artifacts to deployables [#461](https://github.com/buildkite/go-buildkite/pull/461) ([js-murph](https://github.com/js-murph))
- Support cluster token permissions and queue bindings [#421](https://github.com/buildkite/go-buildkite/pull/421) ([swebb](https://github.com/swebb))
- Retry using the rate limit that rejected the request [#459](https://github.com/buildkite/go-buildkite/pull/459) ([nethsix](https://github.com/nethsix))
- Preserve merge queue and cancellation fields on builds [#460](https://github.com/buildkite/go-buildkite/pull/460) ([nethsix](https://github.com/nethsix))
- Support Queue Insights wait statistics and publication alignment [#457](https://github.com/buildkite/go-buildkite/pull/457) ([zero51](https://github.com/zero51))

## [v5.36.0](https://github.com/buildkite/go-buildkite/compare/v5.35.0...v5.36.0) (2026-11-26)

`GetJobLog` holds the whole log in memory. For large job logs, use `DownloadJobLog` or `DownloadJobLogByOrg`. They stream the log as plain text to an `io.Writer`.

The Releases API interfaces are in preview. This release replaces the Releases `Digest` fields with `Tag` fields. Callers that use the preview API may need updates.

- Add DownloadJobLog and DownloadJobLogByOrg to stream job logs as plain text [#454](https://github.com/buildkite/go-buildkite/pull/454) ([JuanitoFatas](https://github.com/JuanitoFatas))
- Use artifact tags in the Releases SDK [#453](https://github.com/buildkite/go-buildkite/pull/453) ([js-murph](https://github.com/js-murph))
- Update buildkite plugin junit-annotate to v3 [#439](https://github.com/buildkite/go-buildkite/pull/439) ([renovate[bot]](https://github.com/apps/renovate))
- Update buildkite plugin mise to v1.1.6 [#418](https://github.com/buildkite/go-buildkite/pull/418) ([renovate[bot]](https://github.com/apps/renovate))
- Update buildkite plugin artifacts to v1.11.0 [#390](https://github.com/buildkite/go-buildkite/pull/390) ([renovate[bot]](https://github.com/apps/renovate))
- Update golang Docker tag to v1.27 [#369](https://github.com/buildkite/go-buildkite/pull/369) ([renovate[bot]](https://github.com/apps/renovate))
- Update dependency go to v1.27.4 [#367](https://github.com/buildkite/go-buildkite/pull/367) ([renovate[bot]](https://github.com/apps/renovate))
- Update dependency lefthook to v2.2.2 [#370](https://github.com/buildkite/go-buildkite/pull/370) ([renovate[bot]](https://github.com/apps/renovate))
- Update dependency golangci-lint to v2.15.0 [#368](https://github.com/buildkite/go-buildkite/pull/368) ([renovate[bot]](https://github.com/apps/renovate))

## [v5.35.0](https://github.com/buildkite/go-buildkite/compare/v5.34.1...v5.35.0) (2026-11-23)

- Support Packages registry visibility updates [#451](https://github.com/buildkite/go-buildkite/pull/451) ([sj26](https://github.com/sj26))

## [v5.34.1](https://github.com/buildkite/go-buildkite/compare/v5.34.0...v5.34.1) (2026-11-23)

- Preserve queue cluster references in job diagnostics [#449](https://github.com/buildkite/go-buildkite/pull/449) ([zero51](https://github.com/zero51))

## [v5.34.0](https://github.com/buildkite/go-buildkite/compare/v5.33.0...v5.34.0) (2026-11-23)

The Go client now preserves job diagnostics findings when requested with `include=guidance`. It also preserves the API note that configured retry policy does not determine current retry eligibility.

- Preserve job diagnostics guidance and retry notes [#447](https://github.com/buildkite/go-buildkite/pull/447) ([zero51](https://github.com/zero51))

## [v5.33.0](https://github.com/buildkite/go-buildkite/compare/v5.32.0...v5.33.0) (2026-11-23)

API request log exports are in private preview and must be enabled for the organization. Requests need an organization administrator's token with the `read_api_request_logs` scope.

- Add API request log exports support [#445](https://github.com/buildkite/go-buildkite/pull/445) ([mcncl](https://github.com/mcncl))

## [v5.32.0](https://github.com/buildkite/go-buildkite/compare/v5.31.0...v5.32.0) (2026-11-22)

Test Scheduler is pre-GA and requires API enablement and `read_test_pool`, with access to the build and suite.

- Add read-only Test Scheduler pool support [#434](https://github.com/buildkite/go-buildkite/pull/434) ([KatieWright26](https://github.com/KatieWright26))
- Add job diagnostics API support [#443](https://github.com/buildkite/go-buildkite/pull/443) ([zero51](https://github.com/zero51))

## [v5.31.0](https://github.com/buildkite/go-buildkite/compare/v5.30.0...v5.31.0) (2026-11-19)

The Releases API interfaces are in preview, not generally available, and require the server-side feature flag. This release changes existing Releases types and methods; callers using the preview API may need updates.

- Add data coverage fields and clarify unavailable wait-time samples [#440](https://github.com/buildkite/go-buildkite/pull/440) ([zero51](https://github.com/zero51))
- Allow Releases registration updates by name [#438](https://github.com/buildkite/go-buildkite/pull/438) ([js-murph](https://github.com/js-murph))
- Support renaming Releases registrations by ID [#437](https://github.com/buildkite/go-buildkite/pull/437) ([js-murph](https://github.com/js-murph))
- Add Queue Insights support for current counts, recent metrics and optional historical comparisons [#436](https://github.com/buildkite/go-buildkite/pull/436) ([zero51](https://github.com/zero51))
- Clarify Releases selector tests [#435](https://github.com/buildkite/go-buildkite/pull/435) ([js-murph](https://github.com/js-murph))
- Align Releases SDK tests with repository conventions [#433](https://github.com/buildkite/go-buildkite/pull/433) ([js-murph](https://github.com/js-murph))
- Align Releases with Components, Instances and digests [#432](https://github.com/buildkite/go-buildkite/pull/432) ([js-murph](https://github.com/js-murph))

## [v5.30.0](https://github.com/buildkite/go-buildkite/compare/v5.29.0...v5.30.0) (2026-11-13)

- Add trigger failure reasons to jobs [#430](https://github.com/buildkite/go-buildkite/pull/430) ([mcncl](https://github.com/mcncl))
- Expose concurrency metadata for predecessor jobs [#429](https://github.com/buildkite/go-buildkite/pull/429) ([nethsix](https://github.com/nethsix))
- Make Releases targets organization-owned [#428](https://github.com/buildkite/go-buildkite/pull/428) ([js-murph](https://github.com/js-murph))
- Support hosted queue creation and recommendations [#424](https://github.com/buildkite/go-buildkite/pull/424) ([sj26](https://github.com/sj26))
- Add Releases API write operations [#426](https://github.com/buildkite/go-buildkite/pull/426) ([js-murph](https://github.com/js-murph))
- Add read-only Releases API support [#425](https://github.com/buildkite/go-buildkite/pull/425) ([js-murph](https://github.com/js-murph))
- Add typed job concurrency context support [#420](https://github.com/buildkite/go-buildkite/pull/420) ([nethsix](https://github.com/nethsix))

## [v5.29.0](https://github.com/buildkite/go-buildkite/compare/v5.28.0...v5.29.0) (2026-10-29)

- PB-3605: Support raw annotation bodies when listing annotations [#393](https://github.com/buildkite/go-buildkite/pull/393) ([nethsix](https://github.com/nethsix))

## [v5.28.0](https://github.com/buildkite/go-buildkite/compare/v5.27.0...v5.28.0) (2026-10-28)

- Add missing span aggregate operations [#416](https://github.com/buildkite/go-buildkite/pull/416) ([malclocke](https://github.com/malclocke))
- Add test state management settings to test suites [#414](https://github.com/buildkite/go-buildkite/pull/414) ([meghan-kradolfer](https://github.com/meghan-kradolfer))

## [v5.27.0](https://github.com/buildkite/go-buildkite/compare/v5.26.0...v5.27.0) (2026-10-28)

- Add span aggregate endpoints [#413](https://github.com/buildkite/go-buildkite/pull/413) ([malclocke](https://github.com/malclocke))

## [v5.26.0](https://github.com/buildkite/go-buildkite/compare/v5.25.0...v5.26.0) (2026-10-26)

- Add ExpiresAt to ClusterTokenCreate and ClusterToken [#405](https://github.com/buildkite/go-buildkite/pull/405) ([dahtey-bk](https://github.com/dahtey-bk))
- Support pipeline templates and GitHub webhook processing [#410](https://github.com/buildkite/go-buildkite/pull/410) ([mcncl](https://github.com/mcncl))
- Add a changelog for v5.25.0 [#408](https://github.com/buildkite/go-buildkite/pull/408) ([mcncl](https://github.com/mcncl))

## [v5.25.0](https://github.com/buildkite/go-buildkite/compare/v5.24.0...v5.25.0) (2026-10-26)

- Support GitHub Actions pipeline settings safely [#407](https://github.com/buildkite/go-buildkite/pull/407) ([mcncl](https://github.com/mcncl))
- Deprecate the flaky-tests endpoint in favor of test labels [#404](https://github.com/buildkite/go-buildkite/pull/404) ([meghan-kradolfer](https://github.com/meghan-kradolfer))

## [v5.24.0](https://github.com/buildkite/go-buildkite/compare/v5.23.0...v5.24.0) (2026-10-21)

- Add Test Engine workflow list and get support [#402](https://github.com/buildkite/go-buildkite/pull/402) ([meghan-kradolfer](https://github.com/meghan-kradolfer))

## [v5.23.0](https://github.com/buildkite/go-buildkite/compare/v5.22.0...v5.23.0) (2026-10-14)

- Add flakiness scores to TestsService.Get [#397](https://github.com/buildkite/go-buildkite/pull/397) ([JuanitoFatas](https://github.com/JuanitoFatas))
- Add Test.StateChangedAt [#398](https://github.com/buildkite/go-buildkite/pull/398) ([JuanitoFatas](https://github.com/JuanitoFatas))
- Add Test Engine quarantine support [#377](https://github.com/buildkite/go-buildkite/pull/377) ([Megh03](https://github.com/Megh03))

## [v5.22.0](https://github.com/buildkite/go-buildkite/compare/v5.21.0...v5.22.0) (2026-10-12)

- Add JobsService.CancelJob and CancelJobByOrg [#395](https://github.com/buildkite/go-buildkite/pull/395) ([mitchbne](https://github.com/mitchbne))
- Add notification services API support [#394](https://github.com/buildkite/go-buildkite/pull/394) ([wolfeidau](https://github.com/wolfeidau))

## [v5.21.0](https://github.com/buildkite/go-buildkite/compare/v5.20.0...v5.21.0) (2026-09-30)

- Add default cache registry fields to clusters and cache registries [#391](https://github.com/buildkite/go-buildkite/pull/391) ([ss1909](https://github.com/ss1909))

## [v5.20.0](https://github.com/buildkite/go-buildkite/compare/v5.19.0...v5.20.0) (2026-09-29)

- Add repository connections API support [#388](https://github.com/buildkite/go-buildkite/pull/388) ([wolfeidau](https://github.com/wolfeidau))

## [v5.19.0](https://github.com/buildkite/go-buildkite/compare/v5.18.0...v5.19.0) (2026-09-28)

- Add cluster cache registry API support [#386](https://github.com/buildkite/go-buildkite/pull/386) ([buildkate](https://github.com/buildkate))

## [v5.18.0](https://github.com/buildkite/go-buildkite/compare/v5.17.0...v5.18.0) (2026-09-25)

- PB-3329: Add Job.BrokenReason from the REST API broken_reason field [#381](https://github.com/buildkite/go-buildkite/pull/381) ([nethsix](https://github.com/nethsix))

## [v5.17.0](https://github.com/buildkite/go-buildkite/compare/v5.16.0...v5.17.0) (2026-09-25)

- Add trace status to ExecutionTrace [#383](https://github.com/buildkite/go-buildkite/pull/383) ([malclocke](https://github.com/malclocke))
- Add missing Test Engine API response fields (`TestSuite -> ApplicationName,Color,Emoji,OIDCPolicy,APIToken`, `Test -> State`) [#382](https://github.com/buildkite/go-buildkite/pull/382) ([malclocke](https://github.com/malclocke))

## [v5.16.0](https://github.com/buildkite/go-buildkite/compare/v5.15.0...v5.16.0) (2026-09-10)

- Add ExecutionsService.ListSlowestByBuild [#379](https://github.com/buildkite/go-buildkite/pull/379) ([mttns](https://github.com/mttns))
- Add ExecutionsService.GetTrace [#378](https://github.com/buildkite/go-buildkite/pull/378) ([malclocke](https://github.com/malclocke))

## [v5.15.0](https://github.com/buildkite/go-buildkite/compare/v5.14.0...v5.15.0) (2026-08-31)

- Add Teams to CreatePipeline [#374](https://github.com/buildkite/go-buildkite/pull/374) ([JuanitoFatas](https://github.com/JuanitoFatas))
- Add TestSuitesService.ListByPipeline [#375](https://github.com/buildkite/go-buildkite/pull/375) ([malclocke](https://github.com/malclocke))
- Return test metrics from TestsService.Get [#373](https://github.com/buildkite/go-buildkite/pull/373) ([malclocke](https://github.com/malclocke))
- Support min_executions when listing tests [#372](https://github.com/buildkite/go-buildkite/pull/372) ([meghan-kradolfer](https://github.com/meghan-kradolfer))
- Update changelog for v5.14.0 [#365](https://github.com/buildkite/go-buildkite/pull/365) ([nethsix](https://github.com/nethsix))

## [v5.14.0](https://github.com/buildkite/go-buildkite/compare/v5.13.0...v5.14.0) (2026-08-18)

- Update changelog for v5.13.0 [#363](https://github.com/buildkite/go-buildkite/pull/363) ([meghan-kradolfer](https://github.com/meghan-kradolfer))
- Add JobStateCounts to Build [#364](https://github.com/buildkite/go-buildkite/pull/364) ([nethsix](https://github.com/nethsix))

## [v5.13.0](https://github.com/buildkite/go-buildkite/compare/v5.12.0...v5.13.0) (2026-08-18)

- Align build tests client with updated API [#362](https://github.com/buildkite/go-buildkite/pull/362) ([meghan-kradolfer](https://github.com/meghan-kradolfer))
- Update changelog for v5.12.0 [#361](https://github.com/buildkite/go-buildkite/pull/361) ([nethsix](https://github.com/nethsix))

## [v5.12.0](https://github.com/buildkite/go-buildkite/compare/v5.11.0...v5.12.0) (2026-08-17)

- Update dependency go to v1.26.6 [#360](https://github.com/buildkite/go-buildkite/pull/360) ([renovate[bot]](https://github.com/apps/renovate))
- Add StepUploadsService for a build's dynamic pipeline uploads [#359](https://github.com/buildkite/go-buildkite/pull/359) ([nethsix](https://github.com/nethsix))
- docs: update changelog for v5.11.0 [#358](https://github.com/buildkite/go-buildkite/pull/358) ([meghan-kradolfer](https://github.com/meghan-kradolfer))

## [v5.11.0](https://github.com/buildkite/go-buildkite/compare/v5.10.0...v5.11.0) (2026-08-06)

- feat(tests): add List Tests support [#357](https://github.com/buildkite/go-buildkite/pull/357) ([meghan-kradolfer](https://github.com/meghan-kradolfer))

## [v5.10.0](https://github.com/buildkite/go-buildkite/compare/v5.9.0...v5.10.0) (2026-07-31)

- docs: update changelog for v5.9.0 [#354](https://github.com/buildkite/go-buildkite/pull/354) ([wolfeidau](https://github.com/wolfeidau))
- Support optional query strings on List Artifacts By Build/Job [#355](https://github.com/buildkite/go-buildkite/pull/355) ([lizrabuya](https://github.com/lizrabuya))

## [v5.9.0](https://github.com/buildkite/go-buildkite/tree/v5.9.0) (2026-07-24)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v5.8.0...v5.9.0)

### Changed

- feat: add cluster_queue_id filter to AgentListOptions [#353](https://github.com/buildkite/go-buildkite/pull/353) (@wolfeidau)
- chore(deps): update buildkite plugin mise to v1.1.5 [#348](https://github.com/buildkite/go-buildkite/pull/348) (@renovate[bot])

## [v5.8.0](https://github.com/buildkite/go-buildkite/tree/v5.8.0) (2026-07-23)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v5.7.0...v5.8.0)

### Changed

- test: cover job signals in organization build lists [#351](https://github.com/buildkite/go-buildkite/pull/351) (@scadu)
- Match Job.Signal type to that of API [#350](https://github.com/buildkite/go-buildkite/pull/350) (@davidenglishmusic)
- SUP-6263: Add Package Registry Tokens CRUD support [#346](https://github.com/buildkite/go-buildkite/pull/346) (@tomowatt)

## [v5.7.0](https://github.com/buildkite/go-buildkite/tree/v5.7.0) (2026-07-17)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v5.6.0...v5.7.0)

### Changed

- docs: update changelog for v5.6.0 by @wolfeidau in https://github.com/buildkite/go-buildkite/pull/345
- Add job step and group key filters by @mitchbne in https://github.com/buildkite/go-buildkite/pull/347

## [v5.6.0](https://github.com/buildkite/go-buildkite/compare/v5.5.0...v5.6.0) (2026-07-16)

- feat: add job log existence check [#344](https://github.com/buildkite/go-buildkite/pull/344) ([wolfeidau](https://github.com/wolfeidau))

## [v5.5.0](https://github.com/buildkite/go-buildkite/compare/v5.4.0...v5.5.0) (2026-07-16)

- feat(api): annotation scope and omit body [#342](https://github.com/buildkite/go-buildkite/pull/342) ([mcncl](https://github.com/mcncl))
- chore(deps): update dependency go to v1.26.5 [#336](https://github.com/buildkite/go-buildkite/pull/336) ([renovate[bot]](https://github.com/apps/renovate))

## [v5.4.0](https://github.com/buildkite/go-buildkite/compare/v5.3.1...v5.4.0) (2026-07-14)

- Document exclude_jobs support for build lookups [#340](https://github.com/buildkite/go-buildkite/pull/340) ([mitchbne](https://github.com/mitchbne))
- feat: add signal fields to jobs [#339](https://github.com/buildkite/go-buildkite/pull/339) ([wolfeidau](https://github.com/wolfeidau))
- chore: uplift golangci-lint to 2.12.2 and clear findings [#338](https://github.com/buildkite/go-buildkite/pull/338) ([wolfeidau](https://github.com/wolfeidau))
- chore(deps): update dependency lefthook to v2.1.10 [#337](https://github.com/buildkite/go-buildkite/pull/337) ([renovate[bot]](https://github.com/apps/renovate))

## [v5.3.1](https://github.com/buildkite/go-buildkite/compare/v5.3.0...v5.3.1) (2026-07-06)

- feat: add missing documented fields to Agent struct [#335](https://github.com/buildkite/go-buildkite/pull/335) ([wolfeidau](https://github.com/wolfeidau))

## [v5.3.0](https://github.com/buildkite/go-buildkite/compare/v5.2.0...v5.3.0) (2026-06-29)

- feat: add failed executions pagination options [#333](https://github.com/buildkite/go-buildkite/pull/333) ([wolfeidau](https://github.com/wolfeidau))
- feat: improve rate-limit retry handling — retry all HTTP methods on 429 (not just GET), parse `RateLimit-Reset` header as delta-seconds, add `WithRateLimitNotify` callback, add `WithMaxRetries` option, use `github.com/buildkite/roko` for retry loop management [#319](https://github.com/buildkite/go-buildkite/pull/319) ([Megh03](https://github.com/Megh03))
- breaking: the implicit 15-minute wall-clock cap from `cenkalti/backoff` is removed; callers with high `WithMaxRetries` values and no context deadline may block significantly longer than before
- SUP-6270: Move ListEmojis from Client to an EmojisService [#330](https://github.com/buildkite/go-buildkite/pull/330) ([dahtey-bk](https://github.com/dahtey-bk))

## [v5.2.0](https://github.com/buildkite/go-buildkite/compare/v5.1.0...v5.2.0) (2026-06-18)

- Add Jobs API list and get support [#327](https://github.com/buildkite/go-buildkite/pull/327) ([wolfeidau](https://github.com/wolfeidau))
- chore(deps): update dependency lefthook to v2.1.9 [#326](https://github.com/buildkite/go-buildkite/pull/326) ([renovate[bot]](https://github.com/apps/renovate))
- chore(deps): update dependency lefthook to v2.1.9 [#314](https://github.com/buildkite/go-buildkite/pull/314) ([renovate[bot]](https://github.com/apps/renovate))

## [v5.1.0](https://github.com/buildkite/go-buildkite/compare/v5.0.1...v5.1.0) (2026-06-16)

- PB-1933 Add promised exit status fields to Job [#323](https://github.com/buildkite/go-buildkite/pull/323) ([123sarahj123](https://github.com/123sarahj123))
- SUP-6269: Add Copy capability to PackagesService [#321](https://github.com/buildkite/go-buildkite/pull/321) ([dahtey-bk](https://github.com/dahtey-bk))
- chore(deps): update buildkite plugin mise to v1.1.4 [#322](https://github.com/buildkite/go-buildkite/pull/322) ([renovate[bot]](https://github.com/apps/renovate))
- SUP-6268: Add Find test capability to TestsService [#320](https://github.com/buildkite/go-buildkite/pull/320) ([dahtey-bk](https://github.com/dahtey-bk))
- chore(release): update changelog for v5.0.1 [#318](https://github.com/buildkite/go-buildkite/pull/318) ([mcncl](https://github.com/mcncl))

## [v5.0.1](https://github.com/buildkite/go-buildkite/compare/v5.0.0...v5.0.1) (2026-06-10)

- chore: Add the include_paused param to builds list options [#317](https://github.com/buildkite/go-buildkite/pull/317) ([CerealBoy](https://github.com/CerealBoy))
- chore(deps): update buildkite plugin mise to v1.1.3 [#315](https://github.com/buildkite/go-buildkite/pull/315) ([renovate[bot]](https://github.com/apps/renovate))

## [v5.0.0](https://github.com/buildkite/go-buildkite/compare/v4.23.0...v5.0.0) (2026-05-26)

- breaking: move the module path to `github.com/buildkite/go-buildkite/v5`
- breaking: make update request payloads presence-aware with `Optional[T]` and `Some`
- breaking: split shared create/update request types for cluster tokens, pipeline templates, teams, and test suites
- fix: allow update requests to clear fields by sending empty strings, empty maps, empty slices, `0`, or `false`

## [v4.23.0](https://github.com/buildkite/go-buildkite/compare/v4.22.0...v4.23.0) (2026-05-26)

- Fix: expose expires_at on AccessToken (SUP-7112) [#307](https://github.com/buildkite/go-buildkite/pull/307) ([stephanieatte](https://github.com/stephanieatte))
- release: changelog and typo fixes [#305](https://github.com/buildkite/go-buildkite/pull/305) ([mcncl](https://github.com/mcncl))

## [v4.22.0](https://github.com/buildkite/go-buildkite/compare/v4.21.0...v4.22.0) (2026-05-06)

- feat: add support for pipeline schedules [#304](https://github.com/buildkite/go-buildkite/pull/304) ([wolfeidau](https://github.com/wolfeidau))

## [v4.21.0](https://github.com/buildkite/go-buildkite/compare/v4.20.0...v4.21.0) (2026-04-17)

- feat: Add job-level annotations API support [#302](https://github.com/buildkite/go-buildkite/pull/302) ([jeremybumsted](https://github.com/jeremybumsted))
- fix the import path for kingpin/v2 [#301](https://github.com/buildkite/go-buildkite/pull/301) ([mcncl](https://github.com/mcncl))
- Updates the CHANGELOG for v4.20.0 [#300](https://github.com/buildkite/go-buildkite/pull/300) ([mcncl](https://github.com/mcncl))

## [v4.20.0](https://github.com/buildkite/go-buildkite/compare/v4.19.0...v4.20.0) (2026-04-16)

- Add `ClusterMaintainersService` to manage cluster maintainer assignments [#299](https://github.com/buildkite/go-buildkite/pull/299) ([JoeColeman95](https://github.com/JoeColeman95))

## [v4.19.0](https://github.com/buildkite/go-buildkite/compare/v4.18.0...v4.19.0) (2026-04-08)

- Support include=executions for BuildTests.List [#296](https://github.com/buildkite/go-buildkite/pull/296) ([matthewborden](https://github.com/matthewborden))
- Add DeleteJobLog function to jobs service [#294](https://github.com/buildkite/go-buildkite/pull/294) ([mcncl](https://github.com/mcncl))

## [v4.18.0](https://github.com/buildkite/go-buildkite/compare/v4.17.0...v4.18.0) (2026-04-01)

- Test Engine Build Tests API (tests across suites for a build) [#292](https://github.com/buildkite/go-buildkite/pull/292) ([pda](https://github.com/pda))

## [v4.17.0](https://github.com/buildkite/go-buildkite/compare/v4.16.0...v4.17.0)

- Implement a meta service [#286](https://github.com/buildkite/go-buildkite/pull/286) ([mcncl](https://github.com/mcncl))
- Adds a Delete to the annotations service [#288](https://github.com/buildkite/go-buildkite/pull/288) ([mcncl](https://github.com/mcncl))
- Adds a rules service [#287](https://github.com/buildkite/go-buildkite/pull/287) ([mcncl](https://github.com/mcncl))
- Add `Delete` method to ArtifactService [#289](https://github.com/buildkite/go-buildkite/pull/289) ([mcncl](https://github.com/mcncl))
- feat(builds): add JobStates filter to BuildGetOptions [#290](https://github.com/buildkite/go-buildkite/pull/290) ([wolfeidau](https://github.com/wolfeidau))

## [v4.16.0](https://github.com/buildkite/go-buildkite/compare/v4.15.0...v4.16.0) (2026-02-26)

- fix(deps): update module github.com/google/go-cmp to v0.7.0 [#277](https://github.com/buildkite/go-buildkite/pull/277) ([renovate[bot]](https://github.com/apps/renovate))
- fix(deps): update module github.com/google/go-querystring to v1.2.0 [#278](https://github.com/buildkite/go-buildkite/pull/278) ([renovate[bot]](https://github.com/apps/renovate))
- Add functions for listing/getting members [#282](https://github.com/buildkite/go-buildkite/pull/282) ([mcncl](https://github.com/mcncl))

## [v4.15.0](https://github.com/buildkite/go-buildkite/compare/v4.14.1...v4.15.0) (2026-02-24)

- Add CancelDeletedBranchBuilds to GitHubEnterpriseSettings [#283](https://github.com/buildkite/go-buildkite/pull/283) ([bearcage-dayjob](https://github.com/bearcage-dayjob))
- chore(deps): update buildkite plugin junit-annotate to v2 [#280](https://github.com/buildkite/go-buildkite/pull/280) ([renovate[bot]](https://github.com/apps/renovate))
- chore(deps): update golang docker tag to v1.26 [#276](https://github.com/buildkite/go-buildkite/pull/276) ([renovate[bot]](https://github.com/apps/renovate))
- chore(deps): update buildkite plugin junit-annotate to v1.9.0 [#275](https://github.com/buildkite/go-buildkite/pull/275) ([renovate[bot]](https://github.com/apps/renovate))
- chore(deps): update buildkite plugin artifacts to v1.9.4 [#272](https://github.com/buildkite/go-buildkite/pull/272) ([renovate[bot]](https://github.com/apps/renovate))
- chore(deps): update buildkite plugin docker to v5.13.0 [#273](https://github.com/buildkite/go-buildkite/pull/273) ([renovate[bot]](https://github.com/apps/renovate))
- chore: Configure Renovate [#271](https://github.com/buildkite/go-buildkite/pull/271) ([renovate[bot]](https://github.com/apps/renovate))
- Changelog for v4.14.1 [#270](https://github.com/buildkite/go-buildkite/pull/270) ([mcncl](https://github.com/mcncl))

## [v4.14.1](https://github.com/buildkite/go-buildkite/compare/v4.14.0...v4.14.1) (2026-02-09)

- Fix the structs in a cluster secret [#269](https://github.com/buildkite/go-buildkite/pull/269) ([mcncl](https://github.com/mcncl))

## [v4.14](https://github.com/buildkite/go-buildkite/compare/v4.13.1...v4.14) (2026-02-04)

- Support job reprioritization [#266](https://github.com/buildkite/go-buildkite/pull/266) ([mcncl](https://github.com/mcncl))
- Support cluster secrets [#267](https://github.com/buildkite/go-buildkite/pull/268) ([mcncl](https://github.com/mcncl))

## [v4.13.1](https://github.com/buildkite/go-buildkite/compare/v4.13.0...v4.13.1) (2025-12-19)

- Add build id to test runs [#264](https://github.com/buildkite/go-buildkite/pull/264) ([niceking](https://github.com/niceking))

## [v4.13.0](https://github.com/buildkite/go-buildkite/compare/v4.12.0...v4.13.0) (2025-12-18)

- bm/artifact get [#262](https://github.com/buildkite/go-buildkite/pull/262) ([mcncl](https://github.com/mcncl))

## [v4.12.0](https://github.com/buildkite/go-buildkite/compare/v4.11.0...v4.12.0) (2025-12-15)

- feat: command timeouts on pipeline create/update [#260](https://github.com/buildkite/go-buildkite/pull/260) ([mcncl](https://github.com/mcncl))
- feat: add rate_limit endpoint support [#259](https://github.com/buildkite/go-buildkite/pull/259) ([mcncl](https://github.com/mcncl))
- Cancel, Get, Rebuild build requires build number, not ID [#258](https://github.com/buildkite/go-buildkite/pull/258) ([DrJosh9000](https://github.com/DrJosh9000))
- Update examples for creating pipelines via API with the required ClusterID [#257](https://github.com/buildkite/go-buildkite/pull/257) ([lizrabuya](https://github.com/lizrabuya))

## [v4.11.0](https://github.com/buildkite/go-buildkite/compare/v4.10.0...v4.11.0) (2025-11-14)

- Add retry_agent_affinity option to create and update cluster queues [#255](https://github.com/buildkite/go-buildkite/pull/255) ([moskyb](https://github.com/moskyb))
- Update changelog for v4.10.0 [#254](https://github.com/buildkite/go-buildkite/pull/254) ([JoeColeman95](https://github.com/JoeColeman95))

## [v4.10.0](https://github.com/buildkite/go-buildkite/compare/v4.9.1...v4.10.0) (2025-11-11)

- Add paused state fields to Agent struct [#253](https://github.com/buildkite/go-buildkite/pull/253) ([JoeColeman95](https://github.com/JoeColeman95))

## [v4.9.1](https://github.com/buildkite/go-buildkite/compare/v4.9.0...v4.9.1) (2025-10-20)

- fix: update cluster maintainers to match REST api for create and list [#251](https://github.com/buildkite/go-buildkite/pull/251) ([wolfeidau](https://github.com/wolfeidau))

## [v4.9.0](https://github.com/buildkite/go-buildkite/compare/v4.8.0...v4.9.0) (2025-10-14)

- Fix URL resolution to preserve base URL path prefixes [#250](https://github.com/buildkite/go-buildkite/pull/250) ([bearcage-dayjob](https://github.com/bearcage-dayjob))

## [v4.8.0](https://github.com/buildkite/go-buildkite/compare/v4.7.1...v4.8.0) (2025-09-22)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v4.7.1...v4.8.0)

- feat: unmarshall step data when present in api responses [#245](https://github.com/buildkite/go-buildkite/pull/245) ([mtibben](https://github.com/mtibben))

## [v4.7.1](https://github.com/buildkite/go-buildkite/compare/v4.7.0...v4.7.1) (2025-09-19)

- Setting min go version to 1.23 with toolchain version to 1.24 [#244](https://github.com/buildkite/go-buildkite/pull/244) ([PriyaSudip](https://github.com/PriyaSudip))

## [v4.7.0](https://github.com/buildkite/go-buildkite/compare/v4.6.0...v4.7.0) (2025-08-27)

- chore: code formatting via gofumpt [#242](https://github.com/buildkite/go-buildkite/pull/242) ([mcncl](https://github.com/mcncl))
- Add agent pause and resume functionality [#243](https://github.com/buildkite/go-buildkite/pull/243) ([JoeColeman95](https://github.com/JoeColeman95))

## [v4.6.0](https://github.com/buildkite/go-buildkite/compare/v4.5.1...v4.6.0) (2025-08-22)

- Support Cluster maintainers on create [#240](https://github.com/buildkite/go-buildkite/pull/240) ([mcncl](https://github.com/mcncl))
- support X-Buildkite-Token in headers [#239](https://github.com/buildkite/go-buildkite/pull/239) ([mcncl](https://github.com/mcncl))

## [v4.5.1](https://github.com/buildkite/go-buildkite/tree/v4.5.1) (2025-07-24)

- feat: we are adding filters to the list pipelines REST call [#237](https://github.com/buildkite/go-buildkite/pull/237) (@wolfeidau)

## [v4.5.0](https://github.com/buildkite/go-buildkite/compare/v4.4.0...v4.5.0) (2025-07-22)

- Update access-tokens response type with new data [#235](https://github.com/buildkite/go-buildkite/pull/235) ([moskyb](https://github.com/moskyb))

## [v4.4.0](https://github.com/buildkite/go-buildkite/compare/v4.3.0...v4.4.0) (2025-06-05)

- Fix tests being backwards [#233](https://github.com/buildkite/go-buildkite/pull/233) ([blaknite](https://github.com/blaknite))
- feat: add run result to test runs [#228](https://github.com/buildkite/go-buildkite/pull/228) ([mcncl](https://github.com/mcncl))
- Allow fetching optional failure_expanded from failed_executions API [#232](https://github.com/buildkite/go-buildkite/pull/232) ([blaknite](https://github.com/blaknite))
- Account for fetching test engine data with an optional param [#231](https://github.com/buildkite/go-buildkite/pull/231) ([blaknite](https://github.com/blaknite))
- Add support for test engine run ids [#229](https://github.com/buildkite/go-buildkite/pull/229) ([blaknite](https://github.com/blaknite))
- Add support for getting failed executions [#230](https://github.com/buildkite/go-buildkite/pull/230) ([blaknite](https://github.com/blaknite))

## [v4.3.0](https://github.com/buildkite/go-buildkite/compare/v4.2.0...v4.3.0) (2025-06-04)

- Add support for excluding jobs and pipeline data from build list and get operations [#225](https://github.com/buildkite/go-buildkite/pull/225) ([blaknite](https://github.com/blaknite))

## [v4.2.0](https://github.com/buildkite/go-buildkite/compare/v4.1.1...v4.2.0) (2025-06-03)

- Export ClientOpt type for programmatic option composition [#217](https://github.com/buildkite/go-buildkite/pull/217) ([prateek](https://github.com/prateek))
- chore(release): CHANGELOG entries for new version [#220](https://github.com/buildkite/go-buildkite/pull/220) ([mcncl](https://github.com/mcncl))

## [v4.1.1](https://github.com/buildkite/go-buildkite/compare/v4.1.0...v4.1.1) (2025-05-21)

- Fix for build author either being a string or a structure [#218](https://github.com/buildkite/go-buildkite/pull/218) ([wolfeidau](https://github.com/wolfeidau))
- List registry packages + delete packages [#216](https://github.com/buildkite/go-buildkite/pull/216) ([moskyb](https://github.com/moskyb))
- Add OIDC policy scopes [#214](https://github.com/buildkite/go-buildkite/pull/214) ([moskyb](https://github.com/moskyb))
- Upgrade Go to 1.24 [#215](https://github.com/buildkite/go-buildkite/pull/215) ([moskyb](https://github.com/moskyb))
- fix: fixes gitlab enterprise which appears in webhooks [#213](https://github.com/buildkite/go-buildkite/pull/213) ([mtibben](https://github.com/mtibben))
- Update golang.org/x/net [#210](https://github.com/buildkite/go-buildkite/pull/210) ([yob](https://github.com/yob))
- Don't use omitempty for bool fields [#209](https://github.com/buildkite/go-buildkite/pull/209) ([moskyb](https://github.com/moskyb))

## [v4.1.0](https://github.com/buildkite/go-buildkite/compare/v4.0.1...v4.1.0) (2024-11-06)

- Support Team Suites and Team Pipelines API [#205](https://github.com/buildkite/go-buildkite/pull/205) ([lizrabuya](https://github.com/lizrabuya))
- Expand the Teams service to support additional endpoints [#204](https://github.com/buildkite/go-buildkite/pull/204) ([mstifflin](https://github.com/mstifflin))

## [v4.0.0](https://github.com/buildkite/go-buildkite/tree/v4.0.0) (2024-10-21)

Our first major release in a little while! This release is mostly a cleanup release, which **does not contain any major feature releases**.

### Notable Breaking Changes

#### Import Path

The module import path has changed from `github.com/buildkite/go-buildkite/v3/buildkite` to `github.com/buildkite/go-buildkite/v4`. Note that the version number has changed, and that the `buildkite` package is now at the root of the module.

#### Contexts

All methods that interact with Buildkite API now require a context parameter. This is to allow for better control over timeouts and cancellations. For example, to spend a maximum of five seconds trying to get a list of builds for a pipeline, you could run:

```go
ctx, _ := context.WithTimeout(context.Background(), 5*time.Second)
builds, _, err := client.Builds.ListByPipeline(ctx, "my-org", "my-pipeline", nil)
```

#### Removal of pointers

Previously, this library had a lot of pointers in its method signatures and struct values. Where practical, we've removed these pointers to make the API clearer and more idiomatic. This means that you'll need to update your code to pass values directly instead of pointers. For example, previously you might have done:

```go
pipeline := buildkite.Pipeline{
  Name: buildkite.String("My Pipeline"),
}
_, _, err := client.Pipelines.Create(ctx, "my-org", &pipeline)
```

Now, you should do:

```go
pipeline := buildkite.Pipeline{
  Name: "My Pipeline",
}
_, _, err := client.Pipelines.Create(ctx, "my-org", pipeline)
```

Along with this change, we've removed the `buildkite.String`, `buildkite.Bool`, and `buildkite.Int` helper functions. You should now pass values directly to the struct fields.

One notable difference in API after this change is that many (but not all!) `Update` methods for various API resources previously unmarshalled their response into a parameter that was passed into them. This is no longer the case, and the response is now returned directly from the method. For example, previously you might have done:

```go
updatePipeline := buildkite.UpdatePipeline{
  Name: buildkite.String("My Pipeline"),
}

_, err := client.Pipelines.Update("my-org", "my-pipeline", &updatePipeline)
// Result of update is unmarshalled into updatePipeline, with surprising results in some cases
```

now, you should do:

```go
updatePipeline := buildkite.UpdatePipeline{
  Name: "My Pipeline",
}
updated, _, err := client.Pipelines.Update(ctx, "my-org", "my-pipeline", updatePipeline)
// updated is the result of the update
// updatePipeline is unchanged
```

#### New Client Creation

We've changed the `buildkite.NewClient` method so that it includes functional args. Previously, you would have done something like this to create a client:

```go
config, err := buildkite.NewTokenConfig(apiToken, debug)
if err != nil {
  return fmt.Errorf("client config failed: %w", err)
}

client := buildkite.NewClient(config.Client())
```

Config creation has been moved inside the `NewClient` method and its functional arguments, so the new equivalent is:

```go
client, err := buildkite.NewClient(
  buildkite.WithTokenAuth(apitoken),
  buildkite.WithHTTPDebug(debug),
)
```

For a full list of functional arguments to `NewClient`, see the [godoc](https://pkg.go.dev/github.com/buildkite/go-buildkite/v4@v4.0.0).

The `NewOpts` method, which was introduced in v3.12.0, remains in place as an alias for `NewClient`.

#### Removal of YAML Bindings

We've removed the YAML bindings for exported data types. This means that marshalling the data types to and from YAML will no longer work. Code like the following will no longer work, and will produce undefined behaviour:

```go
pipeline := buildkite.Pipeline{
  Name: "My Pipeline",
  Repository: "https://github.com/buildkite/go-buildkite",
}

yamlBytes, err := yaml.Marshal(pipeline)
```

These YAML bindings weren't used within the library itself, and so aren't necessary for the operation of this library. If you were marshalling this library's data types to YAML, you should be able to use the `encoding/json` package instead, as all JSON is a subset of YAML.

### Other Changes

#### Changed

- Create packages using presigned uploads, rather than transiting them through the buildkite backend [#194](https://github.com/buildkite/go-buildkite/pull/194) [#195](https://github.com/buildkite/go-buildkite/pull/195) (@moskyb)

#### Internal

- Use golang-ci lint in CI [#199](https://github.com/buildkite/go-buildkite/pull/199) (@moskyb)
- Update README with NewOpts client/kingpin example [#192](https://github.com/buildkite/go-buildkite/pull/192) (@james2791)
- Update tests to use cmp.Diff instead of reflect.DeepEqual [#198](https://github.com/buildkite/go-buildkite/pull/198) (@moskyb)

## [v3.13.0](https://github.com/buildkite/go-buildkite/compare/v3.12.0...v3.13.0) (2024-08-27)

- Add `Name` field to `buildkite.Package` struct [#190](https://github.com/buildkite/go-buildkite/pull/190) ([moskyb](ttps://github.com/moskyb))

## [v3.12.0](https://github.com/buildkite/go-buildkite/compare/v3.11.0...v3.12.0) (2024-08-19)

- Deprecate [`buildkite.NewClient`](https://pkg.go.dev/github.com/buildkite/go-buildkite/v3@v3.11.0/buildkite#NewClient) and its associated authenticating roundtrippers, and replace them with a new function `buildkite.NewOpts` [#185](https://github.com/buildkite/go-buildkite/pull/185) ([moskyb](https://github.com/moskyb))
- Add bindings for Buildkite Packages APIs [#187](https://github.com/buildkite/go-buildkite/pull/186) ([moskyb](https://github.com/moskyb))

## [v3.11.0](https://github.com/buildkite/go-buildkite/compare/v3.10.0...v3.11.0) (2024-02-08)

- Expose retry_source and retry_type on jobs [#171](https://github.com/buildkite/go-buildkite/pull/171) ([drcapulet](https://github.com/drcapulet))
- Expose additional webhook fields on builds and jobs [#173](https://github.com/buildkite/go-buildkite/pull/173) ([mstifflin](https://github.com/mstifflin))
- SUP-1697 Add username to Author struct [#174](https://github.com/buildkite/go-buildkite/pull/174) ([lizrabuya](https://github.com/lizrabuya))
- SUP-1681: Webhook event type definition for struct literal creation [#175](https://github.com/buildkite/go-buildkite/pull/175) ([james2791](https://github.com/james2791))
- Adding job priority as part of job struct [#176](https://github.com/buildkite/go-buildkite/pull/176) ([pankti11](https://github.com/pankti11))

## [v3.10.0](https://github.com/buildkite/go-buildkite/compare/v3.9.0...v3.10.0) (2023-11-15)

- cluster_tokens: expose token string [#168](https://github.com/buildkite/go-buildkite/pull/168) ([gmichelo](https://github.com/gmichelo))

## [v3.9.0](https://github.com/buildkite/go-buildkite/compare/v3.8.0...v3.9.0) (2023-11-14)

- SUP-1448: Pipeline Templates integration [#165](https://github.com/buildkite/go-buildkite/pull/165) ([james2791](https://github.com/james2791))

## [v3.8.0](https://github.com/buildkite/go-buildkite/compare/v3.7.0...v3.8.0) (2023-11-02)

- SUP-1537: Annotations create endpoint interaction [#163](https://github.com/buildkite/go-buildkite/pull/163) ([james2791](https://github.com/james2791))

## [v3.7.0](https://github.com/buildkite/go-buildkite/compare/v3.6.0...v3.7.0) (2023-10-31)

- Add support for `user_id` query string parameter when loading teams [#159](https://github.com/buildkite/go-buildkite/pull/159) ([mwgamble](https://github.com/mwgamble))
- jobs: add cluster_id and cluster_queue_id to job [#160](https://github.com/buildkite/go-buildkite/pull/160) ([gmichelo](https://github.com/gmichelo))

## [v3.6.0](https://github.com/buildkite/go-buildkite/compare/v3.5.0...v3.6.0) (2023-09-18)

- SUP-1353: Clusters integration [#154](https://github.com/buildkite/go-buildkite/pull/154) ([james2791](https://github.com/james2791))
- SUP-1354: Cluster Queues integration [#156](https://github.com/buildkite/go-buildkite/pull/156) ([james2791](https://github.com/james2791))
- SUP-1355: Cluster Tokens integration [#157](https://github.com/buildkite/go-buildkite/pull/157) ([james2791](https://github.com/james2791))
- Stricter type for build meta_data [#155](https://github.com/buildkite/go-buildkite/pull/155) ([erichiggins0](https://github.com/erichiggins0))

## [v3.5.0](https://github.com/buildkite/go-buildkite/compare/v3.4.0...v3.5.0) (2023-09-01)

- Addition of issue/new feature/release templates, Codeowners [#148](https://github.com/buildkite/go-buildkite/pull/148) ([james2791](https://github.com/james2791))
- Add tag fields to pipeline object [#147](https://github.com/buildkite/go-buildkite/pull/147) ([DeanBruntThirdfort](https://github.com/DeanBruntThirdfort))
- SUP-1053: Ability to set `trigger_mode` for Pipelines with GitHub Enterprise ProviderSettings [#149](https://github.com/buildkite/go-buildkite/pull/149) ([james2791](https://github.com/james2791))
- SUP-1410: Addition of unblocked_at to Jobs struct [#152](https://github.com/buildkite/go-buildkite/pull/152) ([james2791](https://github.com/james2791))

## [v3.4.0](https://github.com/buildkite/go-buildkite/compare/v3.3.1...v3.4.0) (2023-08-10)

- Support build.failing events [#141](https://github.com/buildkite/go-buildkite/pull/141) ([mcncl](https://github.com/mcncl))
- SUP-1314: Test Analytics Integration [#142](https://github.com/buildkite/go-buildkite/pull/142) ([james2791](https://github.com/james2791))
- SUP-1321: Pipeline updates utilising dedicated PipelineUpdate struct [#145](https://github.com/buildkite/go-buildkite/pull/145) ([james2791](https://github.com/james2791))

### Notice

As part of this release, the properties that can be set when updating a pipeline using the [PipelinesService](https://github.com/buildkite/go-buildkite/blob/main/buildkite/pipelines.go) have changed to reflect the permitted request body properties in the pipeline update [REST API endpoint](https://buildkite.com/docs/apis/rest-api/pipelines#update-a-pipeline).

## [v3.3.1](https://github.com/buildkite/go-buildkite/compare/v3.3.0...v3.3.1) (2023-06-08)

- Resolved issue on 500 error when request body is null [#137](https://github.com/buildkite/go-buildkite/pull/137) ([lizrabuya](ttps://github.com/lizrabuya))
- Bump to v3.3.1 [#138](https://github.com/buildkite/go-buildkite/pull/138) ([lizrabuya](ttps://github.com/lizrabuya))

## [v3.3.0](https://github.com/buildkite/go-buildkite/compare/v3.2.1...v3.3.0) (2023-06-08)

- update teams docs [#102](https://github.com/buildkite/go-buildkite/pull/102) ([sfunkhouser](https://github.com/sfunkhouser))
- Add clean_checkout to CreateBuild struct [#95](https://github.com/buildkite/go-buildkite/pull/95) ([justingallardo-okta](https://github.com/justingallardo-okta))
- Support filtering list builds call by multiple branches [#96](https://github.com/buildkite/go-buildkite/pull/96) ([gsavit](https://github.com/gsavit))
- Improve README grammar [#110](https://github.com/buildkite/go-buildkite/pull/110) ([mdb](https://github.com/mdb))
- Upgrade to latest go (merge to main) [#125](https://github.com/buildkite/go-buildkite/pull/125) ([lizrabuya](https://github.com/lizrabuya))
- Bump golang.org/x/net from 0.0.0-20190404232315-eb5bcb51f2a3 to 0.7.0 [#124](https://github.com/buildkite/go-buildkite/pull/124) ([dependabot](https://github.com/dependabot))
- Add `rebuilt_from` field to Build struct [#129](https://github.com/buildkite/go-buildkite/pull/129) ([matthiasr](https://github.com/matthiasr))
- add group_key to job struct if available [#132](https://github.com/buildkite/go-buildkite/pull/132) ([alexnguyennn](ttps://github.com/alexnguyennn))
- add visibility field to pipeline create [#133](https://github.com/buildkite/go-buildkite/pull/133) ([sfunkhouser](https://github.com/sfunkhouser))
- Allow filtering builds by meta_data [#127](https://github.com/buildkite/go-buildkite/pull/127) ([andrewhamon](https://github.com/andrewhamon))
- Bump to 3.3.0 (release) [#134](https://github.com/buildkite/go-buildkite/pull/134) ([james2791](https://github.com/james2791))

## [v3.2.1](https://github.com/buildkite/go-buildkite/compare/v3.2.0...v3.2.1) (2023-03-16)

- Change parallel indices type in job struct to int (bug fix) [#121](https://github.com/buildkite/go-buildkite/pull/121) ([yqiu24](https://github.com/yqiu24))

## [v3.2.0](https://github.com/buildkite/go-buildkite/compare/v3.1.0...v3.2.0) (2023-03-14)

- Add GraphQLID to more api objects [#116](https://github.com/buildkite/go-buildkite/pull/116) ([benmoss](https://github.com/benmoss))
- fix "more than one error-wrapping directive %w" [#112](https://github.com/buildkite/go-buildkite/pull/112) ([mdb](https://github.com/mdb))
- Add Label to steps [#117](https://github.com/buildkite/go-buildkite/pull/117) ([benmoss](https://github.com/benmoss))
- Add missing parallel job fields to struct [#119](https://github.com/buildkite/go-buildkite/pull/119) ([yqiu24](https://github.com/yqiu24))
- Update docs to reference pkg.go.dev [#92](https://github.com/buildkite/go-buildkite/pull/92) ([y-yagi](https://github.com/y-yagi))

## [v3.1.0](https://github.com/buildkite/go-buildkite/compare/v3.0.1...v3.1.0) (2023-01-11)

- Add support for plugins as an array [#106](https://github.com/buildkite/go-buildkite/pull/106) ([benmoss](https://github.com/benmoss))
- Add job get environment variables api [#107](https://github.com/buildkite/go-buildkite/pull/107) ([gu-kevin](https://github.com/gu-kevin))

## [v3.0.1](https://github.com/buildkite/go-buildkite/compare/v3.0.0...v3.0.1) (2021-10-26)

- add build_branches param to all provider settings properties [#94](https://github.com/buildkite/go-buildkite/pull/94) ([carol-he](https://github.com/carol-he))

## [v3.0.0](https://github.com/buildkite/go-buildkite/compare/v2.9.0...v3.0.0) (2021-08-20)

- Add block-job label [#90](https://github.com/buildkite/go-buildkite/pull/90) ([BEvgeniyS](https://github.com/BEvgeniyS))
- Fix pagination for teams [#89](https://github.com/buildkite/go-buildkite/pull/89) ([atishpatel](https://github.com/atishpatel))
- Add support for plugins to Pipeline steps [#82](https://github.com/buildkite/go-buildkite/pull/82) ([luma](https://github.com/luma))

## [v2.9.0](https://github.com/buildkite/go-buildkite/compare/v2.8.1...v2.9.0) (2021-08-03)

- Implement Access Tokens API [#87](https://github.com/buildkite/go-buildkite/pull/87) ([alam0rt](https://github.com/alam0rt))
- implement visibility pipeline field [#88](https://github.com/buildkite/go-buildkite/pull/88) ([alam0rt](https://github.com/alam0rt))

## [v2.8.1](https://github.com/buildkite/go-buildkite/compare/v2.8.0...v2.8.1) (2021-07-14)

- add missing organization fields as per api docs [#86](https://github.com/buildkite/go-buildkite/pull/86) ([alam0rt](https://github.com/alam0rt))

## [v2.8.0](https://github.com/buildkite/go-buildkite/compare/v2.7.1...v2.8.0) (2021-06-16)

- Support for Arching/Unarchiving pipelines [#85](https://github.com/buildkite/go-buildkite/pull/85) ([ksepehr](https://github.com/ksepehr))

## [v2.7.1](https://github.com/buildkite/go-buildkite/compare/v2.7.0...v2.7.1) (2021-06-09)

- Adding cluster_id fields to Pipeline and CreatePipeline structs [#84](https://github.com/buildkite/go-buildkite/pull/84) ([ksepehr](https://github.com/ksepehr))

## [v2.7.0](https://github.com/buildkite/go-buildkite/compare/v2.6.0...v2.7.0) (2021-06-08)

- Updated PipelinesService to include AddWebhook [#83](https://github.com/buildkite/go-buildkite/pull/83) ([ksepehr](https://github.com/ksepehr))

## [v2.6.1](https://github.com/buildkite/go-buildkite/compare/v2.6.0...v2.6.1) (2021-03-25)

- Add Author filed to Builds [#80](https://github.com/buildkite/go-buildkite/pull/80) ([dan-embark](https://github.com/dan-embark))

## [v2.6.0](https://github.com/buildkite/go-buildkite/compare/v2.5.1...v2.6.0) (2021-01-05)

- Add soft_failed attribute for job [#77](https://github.com/buildkite/go-buildkite/pull/77) ([qinjin](https://github.com/qinjin))
- add Job unblocker/unblocking fields [#76](https://github.com/buildkite/go-buildkite/pull/76) ([jsleeio](https://github.com/jsleeio))

## [v2.5.1](https://github.com/buildkite/go-buildkite/compare/v2.5.0...v2.5.1) (2020-10-28)

### Changed

- Add missing fields to CreatePipeline, Pipeline, and GitHubSettings structs [#74](https://github.com/buildkite/go-buildkite/pull/74) ([kushmansingh](https://github.com/kushmansingh))

## [v2.5.0](https://github.com/buildkite/go-buildkite/compare/v2.4.0...v2.5.0) (2020-08-20)

### Changed

- Support GitHub Enterprise pipeline settings [#71](https://github.com/buildkite/go-buildkite/pull/71) ([niceking](https://github.com/niceking))
- Bump Go to version 1.15 [#72](https://github.com/buildkite/go-buildkite/pull/72) ([niceking](https://github.com/niceking))

## [v2.4.0](https://github.com/buildkite/go-buildkite/tree/v2.4.0) (2019-02-15)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v2.1.0...v2.4.0)

### Changed

- Added support for rebuilding builds [#27](https://github.com/buildkite/go-buildkite/pull/27) (@kevsmith)
- Add typed provider settings [#23](https://github.com/buildkite/go-buildkite/pull/23) (@haines)
- Add blocked to build struct [#30](https://github.com/buildkite/go-buildkite/pull/30) (@jsm)
- Add JobsService with unblockJob method [#31](https://github.com/buildkite/go-buildkite/pull/31) (@dschofie)
- Support Job.runnable_at [#26](https://github.com/buildkite/go-buildkite/pull/26) (@lox)
- Parse AgentQueryRules and TimeoutInMinutes for Steps [#25](https://github.com/buildkite/go-buildkite/pull/25) (@lox)
- Parse the timestamp format webhooks use [#19](https://github.com/buildkite/go-buildkite/pull/19) (@euank)

## [v2.3.1](https://github.com/buildkite/go-buildkite/tree/v2.3.1) (2020-02-19)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v2.3.0...v2.3.1)

### Changed

- Go Modules: /v2 suffix on module path [#63](https://github.com/buildkite/go-buildkite/pull/63) (@pda)

## [v2.3.0](https://github.com/buildkite/go-buildkite/tree/v2.3.0) (2020-02-18)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v2.2.0...v2.3.0)

### Changed

- Add Annotations API support [#62](https://github.com/buildkite/go-buildkite/pull/62) (@toolmantim)
- Add the `step_key` field to Jobs [#61](https://github.com/buildkite/go-buildkite/pull/61) (@toolmantim)
- Add header times to job log [#59](https://github.com/buildkite/go-buildkite/pull/59) (@kushmansingh)
- run tests on go 1.13 [#58](https://github.com/buildkite/go-buildkite/pull/58) (@yob)
- Fix tests: compile error, segfault. [#57](https://github.com/buildkite/go-buildkite/pull/57) (@pda)
- Go modules; delete vendor/ [#56](https://github.com/buildkite/go-buildkite/pull/56) (@pda)
- License/Copyright tidy [#55](https://github.com/buildkite/go-buildkite/pull/55) (@pda)
- Add functionality for teams endpoint [#54](https://github.com/buildkite/go-buildkite/pull/54) (@pyasi)
- Add client func for the Artifacts ListByJob endpoint [#53](https://github.com/buildkite/go-buildkite/pull/53) (@aashishkapur)
- Add support for the Job ArtifactsURL field [#52](https://github.com/buildkite/go-buildkite/pull/52) (@aashishkapur)
- Added include_retried_jobs for BuildsListOptions [#51](https://github.com/buildkite/go-buildkite/pull/51) (@NorseGaud)
- Add support for getting a job's log output [#48](https://github.com/buildkite/go-buildkite/pull/48) (@y-yagi)
- Fixed spelling errors in comment [#46](https://github.com/buildkite/go-buildkite/pull/46) (@eightseventhreethree)
- Add YAML support to types [#44](https://github.com/buildkite/go-buildkite/pull/44) (@gdhagger)
- Include `source` field for the builds API response [#49](https://github.com/buildkite/go-buildkite/pull/49) (@angulito)
- Add missing AgentListOptions. [#50](https://github.com/buildkite/go-buildkite/pull/50) (@philwo)
- Add filtering option for listing builds by commit [#47](https://github.com/buildkite/go-buildkite/pull/47) (@srmocher)
- Add cancel build function [#45](https://github.com/buildkite/go-buildkite/pull/45) (@dschofie)
- Add pull request build information to CreateBuild [#43](https://github.com/buildkite/go-buildkite/pull/43) (@jradtilbrook)
- Allow updating pipeline provider settings [#41](https://github.com/buildkite/go-buildkite/pull/41) (@gdhagger)
- Explicitly set JSON content-type on API requests [#40](https://github.com/buildkite/go-buildkite/pull/40) (@matthewd)

## [v2.2.0](https://github.com/buildkite/go-buildkite/tree/v2.2.0) (2019-02-20)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v2.1.0...v2.2.0)

### Changed

- Update comments to have func name, run gofmt and golint [#36](https://github.com/buildkite/go-buildkite/pull/36) (@charlottestjohn)
- Added support for rebuilding builds [#27](https://github.com/buildkite/go-buildkite/pull/27) (@kevsmith)
- Add typed provider settings [#23](https://github.com/buildkite/go-buildkite/pull/23) (@haines)
- Add blocked to build struct [#30](https://github.com/buildkite/go-buildkite/pull/30) (@jsm)
- Add JobsService with unblockJob method [#31](https://github.com/buildkite/go-buildkite/pull/31) (@dschofie)
- Support Job.runnable_at [#26](https://github.com/buildkite/go-buildkite/pull/26) (@lox)
- Parse AgentQueryRules and TimeoutInMinutes for Steps [#25](https://github.com/buildkite/go-buildkite/pull/25) (@lox)
- Parse the timestamp format webhooks use [#19](https://github.com/buildkite/go-buildkite/pull/19) (@euank)
- Pipeline CRUD [#22](https://github.com/buildkite/go-buildkite/pull/22) (@mubeta06)
- Actually bump version to 2.1.1 [#17](https://github.com/buildkite/go-buildkite/pull/17) (@lox)

## [v2.1.0](https://github.com/buildkite/go-buildkite/tree/v2.1.0) (2017-11-23)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v2.0.0...v2.1.0)

### Changed

- Add retry with exp backoff for GET/429 responses [#16](https://github.com/buildkite/go-buildkite/pull/16) (@lox)
- Add Create() to BuildsService [#11](https://github.com/buildkite/go-buildkite/pull/11) (@bshi)
- Update README.md [#15](https://github.com/buildkite/go-buildkite/pull/15) (@lox)
- Fix the build and bump to 1.7.3 [#13](https://github.com/buildkite/go-buildkite/pull/13) (@toolmantim)
- Add Artifacts Service [#10](https://github.com/buildkite/go-buildkite/pull/10) (@pquerna)
- Removed the deprecated/dead featured_build pipeline property [#7](https://github.com/buildkite/go-buildkite/pull/7) (@tobyjoe)
- Added BadgeURL property to Pipeline [#6](https://github.com/buildkite/go-buildkite/pull/6) (@tobyjoe)
- Changed the wolfeidau refs to buildkite [#9](https://github.com/buildkite/go-buildkite/pull/9) (@tobyjoe)

## [v2.0.0](https://github.com/buildkite/go-buildkite/tree/v2.0.0) (2016-03-31)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/v1.0.0...v2.0.0)

### Changed

- Changes for v2 [#5](https://github.com/buildkite/go-buildkite/pull/5) (@lox)

## [v1.0.0](https://github.com/buildkite/go-buildkite/tree/v1.0.0) (2016-01-10)

[Full Changelog](https://github.com/buildkite/go-buildkite/compare/44957ec...v1.0.0)

- Initial implementation
