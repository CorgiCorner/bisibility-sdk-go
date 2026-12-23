# Bisibility Go SDK

> Part of [bisibility](https://github.com/CorgiCorner/bisibility) - open-source SEO platform
> you can self-host and automate. This repository contains the Go SDK for
> the Bisibility REST API.
>
> [Docs](https://bisibility.com/docs) ·
> [API reference](https://bisibility.com/docs/api/overview) ·
> [Roadmap](https://bisibility.com/roadmap)
>
> Current versions are listed in the [module release tags](https://github.com/CorgiCorner/bisibility-sdk-go/tags).

Idiomatic Go client for the Bisibility REST API.

The [canonical SDK behavior contract](https://bisibility.com/docs/sdks/behavior)
defines the shared authentication, timeout, retry, cancellation, error, header,
and cursor semantics implemented by this client.

## Install

```sh
go get bisibility.com/sdk-go
```

## Quickstart

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	bisibility "bisibility.com/sdk-go"
)

func main() {
	ctx := context.Background()

	client, err := bisibility.NewClient(
		bisibility.WithAPIKey(os.Getenv("BISIBILITY_API_KEY")),
	)
	if err != nil {
		log.Fatal(err)
	}

	projects, err := client.ListProjects(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if len(projects.Data) == 0 {
		return
	}

	created, err := client.CreateKeywords(ctx, projects.Data[0].ID, bisibility.CreateKeywordsInput{
		Keywords: []bisibility.CreateKeywordInput{
			{
				Keyword:   "rank tracker api",
				TargetURL: ptr("https://example.com/rank-tracker"),
				Tags:      []string{"api"},
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	if len(created.Results) == 0 {
		return
	}

	check, err := client.RunRankCheckAndWait(ctx, created.Results[0].Keyword.ID, nil, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("position=%v url=%v\n", check.Position, check.RankingURL)
}

func ptr(value string) *string {
	return &value
}
```

## Configuration

```go
client, err := bisibility.NewClient(
	bisibility.WithAPIKey("bsb_key_live_..."),
	bisibility.WithBaseURL("https://bisibility.com/api/v1"),
	bisibility.WithMaxRetries(2),
)
```

`WithBaseURL` should point at the API v1 root. Protected methods send
`Authorization: Bearer <apiKey>`. Write methods accept
`bisibility.WithIdempotencyKey("...")`, which maps to the server
`Idempotency-Key` header.

The client accepts project API keys (`bsb_key_live_...` or `bsb_key_test_...`) and personal access
tokens (`bsb_pat_live_...`). Retired `bsk_` and `bsp_` credentials are rejected locally. For a PAT
with multiple project memberships, pass a project ID
returned by `ListProjects` to `bisibility.WithProjectID(projectID)`. The client
sends it as `X-Bisibility-Project` on project-implicit routes. PAT methods
include `GetMe`, `CreateProject`, token self-management, project API-key minting,
and webhook CRUD.

OAuth clients pass their opaque bearer token with `bisibility.WithAccessToken(token)` instead. The
SDK does not check its format. `WithAPIKey` and `WithAccessToken` cannot be combined.

### Public identifiers

All typed resource IDs accepted by client methods are strict typed public IDs:
`prefix_[a-z][a-z0-9]{23}`. The SDK rejects raw database IDs, legacy IDs, and
mixed-case values before it sends an HTTP request. Use `ValidatePublicID` or
`ValidatePublicIDPrefix` when validating values before calling the client.

The SDK namespaces are `agr`, `al`, `alr`, `audit`, `check`, `cmp`, `conn`, `dwh`, `ferry`,
`dpt`, `imp`, `inv`, `key`, `kw`, `mbr`, `ntf`, `pat`, `prj`, `rcr`, `sid`, `sig`, `svkw`, `tag`, `usr`,
`viw`, and `we`. Provider IDs and `location_key` values are not public resource IDs.
Migration-token secrets are credentials, while `ferry_` identifies the migration-token resource.

The examples below reuse `projectID` and `keywordID` values returned by the API,
as shown in the quickstart, instead of embedding synthetic resource IDs.

### Defaults

- Every request sends `X-Bisibility-Client: bisibility-sdk-go/<version>` and the same value as
  `User-Agent` (`bisibility.Version`). Override the user agent with
  `bisibility.WithDefaultHeader("User-Agent", "...")` or per request with
  `bisibility.WithRequestHeader`.
- Every request also declares its origin with `X-Bisibility-Source: sdk` for usage reporting;
  `WithDefaultHeader("X-Bisibility-Source", "cli")` overrides it.
- The default HTTP client uses a 30 second timeout, and 5 minutes for `FindKeywordWeakSpots`. Supply your own client
  with `bisibility.WithHTTPClient(&http.Client{...})` to change the timeout,
  transport, or proxy behavior.
- Idempotent requests retry network errors and HTTP 429/503 responses twice by default. GET, HEAD,
  PUT, and DELETE are idempotent, as is any request carrying `WithIdempotencyKey`. Backoff starts
  at 500ms and honors `Retry-After` up to 60 seconds. `WithMaxRetries(0)` disables retries, and
  context cancellation interrupts retry sleeps.

### Queued rank checks

How a requested check executes belongs to the deployment, not to the call.
Where a background worker owns execution the API answers `202 Accepted` with
the queued run, and where checks run inline it answers `201 Created` with the
finished check. `RunRankCheck` returns both cases:

```go
started, err := client.RunRankCheck(ctx, keywordID, nil)
if err == nil && started.IsQueued() {
	fmt.Printf("queued as run %s\n", started.Queued.ID)
}
```

Every rank check carries the `RunID` of the run that produced it, which is how
a queued run is followed to its result. `RunRankCheckAndWait` does that polling
and returns the finished check, or a `*bisibility.TimeoutError` at the deadline:

```go
check, err := client.RunRankCheckAndWait(ctx, keywordID, nil, &bisibility.WaitForRankCheckOptions{
	Timeout: 2 * time.Minute,
})
```

`RunRankCheckInput.Async` is retained for compatibility and no longer changes
what the server does.

`RunRankCheckInput.MaxCostCents` sends a ceiling without
a `ProviderID`. `MaxCostCentsOverride` takes an optional `*int`, takes precedence,
and can send an explicit zero ceiling. Existing provider-only requests omit the
ceiling.

### Public cost estimates

`GetProviderRates` and `GetCostEstimate` are public like the discovery
methods and send no `Authorization` header:

```go
rates, err := client.GetProviderRates(ctx)

estimate, err := client.GetCostEstimate(ctx, bisibility.CostEstimateOptions{
	Keywords:  248,
	Frequency: bisibility.EstimateFrequencyDaily,
	Provider:  bisibility.ProviderIDDataForSEO,
	Option:    "standard",
})
fmt.Printf("monthly cost: $%.2f\n", estimate.Data.MonthlyCostUSD)
```

Flat rate cards (`PricingModel` `flat`) carry `Options`; plan rate cards
(`plan`) carry `Plans`.

### Signals

`CreateSignal` ingests deploy, CMS, or API events for the API key's project,
and `ListSignals` pages through them newest first:

```go
signal, err := client.CreateSignal(ctx, bisibility.CreateSignalInput{
	Source:  bisibility.SignalSourceDeploy,
	Type:    "deploy.completed",
	URL:     "https://example.com/releases/42",
	Payload: bisibility.JSONValue{"version": "1.2.3"},
})

signals, err := client.ListSignals(ctx, projectID, &bisibility.ListSignalsOptions{
	Source: bisibility.SignalSourceDeploy,
	From:   time.Now().AddDate(0, 0, -7),
})
```

`CreateSignal` only accepts the `deploy`, `cms`, and `api` sources; the other
`SignalSource` values are emitted by Bisibility and only appear in list
responses and list filters. Payloads must serialize to 8KB or less.

### Keyword research and metrics

`ResearchKeywords` runs one paid, cached DataForSEO Labs lookup for a single seed. Choose a
research mode and a result limit of 100, 300, or 500 before the request. There is no offset
pagination. `IncludeClickstream` requests clickstream-refined metrics and increases provider cost.
`MaxCostCents` is a best-effort request guard. Partial auto-mode responses identify each source as
`ok`, `failed`, or `skipped` with an optional machine-readable reason. This method requires an API
key with write scope.

`KeywordResearchResponse` is a discriminated union: exactly one of `Estimate` and `Result` is set.
`EstimateOnly` returns a free, cache-aware `KeywordResearchEstimate` that carries per-source costs
only - never rows, a fetch time, or source statuses - so an estimate can never be mistaken for an
empty result. Every other request returns a `KeywordResearchResult` with the researched rows.

```go
estimate, err := client.ResearchKeywords(ctx, projectID, bisibility.ResearchKeywordsOptions{
	Seed:         "rank tracker",
	Mode:         bisibility.KeywordResearchModeAuto,
	ResultLimit:  100,
	EstimateOnly: true,
})
if err != nil {
	log.Fatal(err)
}
if estimate.Estimate == nil {
	log.Fatal("expected an estimate")
}
fmt.Printf("estimated %.2f cents across %d sources\n", estimate.Estimate.CostCents, len(estimate.Estimate.Sources))

research, err := client.ResearchKeywords(ctx, projectID, bisibility.ResearchKeywordsOptions{
	Seed:         "rank tracker",
	Mode:         bisibility.KeywordResearchModeAuto,
	ResultLimit:  100,
	MaxCostCents: 5,
})
if err != nil {
	log.Fatal(err)
}
if research.Result != nil {
	fmt.Printf("%d keywords charged %.2f cents\n", research.Result.TotalCount, research.Result.CostCents)
}
```

`GetKeywordMetrics` hydrates nullable volume, CPC, competition, difficulty, intent, and monthly
trend data for up to 700 keywords. The API caches each keyword independently and fetches only cache
misses unless `Fresh` is set. Split larger inputs into requests of at most 700 keywords. Set
`EstimateOnly` to inspect `CachedCount`, `FetchedCountEstimate`, and `EstimatedCostCents` without
spending. `MaxCostCents` rejects a paid lookup whose estimate is too high. This method requires an
API key with write scope.

```go
metrics, err := client.GetKeywordMetrics(ctx, projectID, bisibility.GetKeywordMetricsInput{
	Keywords: []string{"rank tracker", "seo api"},
})
```

### Keyword weak spots

`FindKeywordWeakSpots` reads Google's top 10 for one to 100 keywords and the DataForSEO domain rank
of every site in it. Another site ranked below 100 is weak: a small site already ranks there, so the
keyword is easier to win. It needs an API key with write scope and a DataForSEO connection. Set
`EstimateOnly` for a free estimate. Stored checks are reused for 7 days at no cost, and a
`MaxCostCents` pointer to zero succeeds only when every keyword has a stored check.

```go
spots, err := client.FindKeywordWeakSpots(ctx, projectID, bisibility.FindKeywordWeakSpotsInput{
	Keywords: []string{"rank tracker", "seo api"},
})
```

A nil `WeakSpots` means the keyword was not checked, and a nil `DomainRank` means the rank is
unknown. Neither means that there are no weak spots.

A check of many keywords can take minutes, so the default HTTP client waits up to 5 minutes for this
method. A client set with `WithHTTPClient` keeps its own timeout, so give it enough time. If the
response is lost, repeat the call without `Fresh`: results that were already bought are read from
storage.

### Rank movers and project data

`ListRankMovers` returns the biggest gains and drops over 7, 28 or 90 days from stored checks. A nil
`Change` means that the site entered or left the results.

```go
movers, err := client.ListRankMovers(ctx, projectID, &bisibility.ListRankMoversOptions{PeriodDays: 28})
```

`GetProjectDataSources` reports when each stored source last updated and what blocks it.
`RefreshProjectData` queues an update of the free sources, Search Console and analytics, and never
runs a charged request. `ListProjectSummaries` returns stored metrics, unread alerts and data
freshness of every project. It needs a personal access token or an app access token: a project API
key gets a 404.

### Saved keywords

`CreateSavedKeywords` persists researched keywords on a project so they survive
the research cache. Only `Keyword` is required; the API substitutes the project
default market when `Location` is empty and reports keywords already saved or
tracked as skipped instead of failing the request. Saved keywords carry `svkw_` public
IDs and nullable provider metrics:

```go
saved, err := client.CreateSavedKeywords(ctx, projectID, bisibility.CreateSavedKeywordsInput{
	Keywords: []bisibility.SavedKeywordItem{
		bisibility.SavedKeywordText("rank tracker"),
		bisibility.SavedKeywordInput{Keyword: "seo api", SourceSeed: "rank tracker"},
	},
})
fmt.Printf("saved %d, duplicates %d\n", saved.SavedCount, saved.DuplicateCount)

keywords, err := client.ListSavedKeywords(ctx, projectID, nil)

removed, err := client.DeleteProjectSavedKeyword(ctx, projectID, savedKeywordID)
```

### Domain overview

`AnalyzeDomainOverview` returns either a cache-aware estimate or a report with core metrics plus
ranked-keyword and relevant-page module outcomes. Estimate first, then pass an explicit
`MaxCostCents` pointer before any request that may spend provider budget. A zero cap makes the
operation cache-only. `Fresh` bypasses caches but never removes the explicit cap requirement.

```go
estimateOnly := true
estimate, err := client.AnalyzeDomainOverview(ctx, projectID, bisibility.AnalyzeDomainOverviewOptions{
	Target:       "example.com",
	LocationCode: 2840,
	LanguageCode: "en",
	EstimateOnly: &estimateOnly,
})
if err != nil {
	log.Fatal(err)
}
if estimate.Data.Estimate == nil {
	log.Fatal("expected an estimate")
}

maxCost := 10
report, err := client.AnalyzeDomainOverview(ctx, projectID, bisibility.AnalyzeDomainOverviewOptions{
	Target:       "example.com",
	LocationCode: 2840,
	LanguageCode: "en",
	MaxCostCents: &maxCost,
})
if err != nil {
	log.Fatal(err)
}
if report.Data.Report != nil {
	fmt.Printf("state=%s charged=%.4f cents\n", report.Data.Report.State, report.Data.Report.CostCents)
}
```

`LoadDomainOverviewHistory`, `LoadDomainOverviewKeywords`, and `LoadDomainOverviewPages` load
separately priced modules for an unexpired overview snapshot. Every input includes a required
`MaxCostCents` field, with zero used for cache-only attempts. The API returns failed top-level
operations as RFC problem responses; partial analysis reports keep typed success or failure
outcomes on their nested keyword and page modules. Decode `APIError.Problem.Errors` into
`DomainOverviewProblemErrors` when callers need the failure reason, charged cost, or reset time.

Use `AnalyzeDomainOverview` with `EstimateOnly: true` for the current feature estimate.

### Backlinks

`AnalyzeBacklinks` returns either a free, cache-aware estimate or a paid backlink snapshot.
`BacklinksResponse.Data` is a discriminated union: exactly one of `Estimate` and `Snapshot` is set.
`EstimateOnly` returns a cost-only `BacklinksEstimate` (`Estimate`, `EstimatedCostCents`,
`CostCents`, `Cached`, `CachedUntil`, `Provider`, and the normalized target) that never carries
`Summary`, `History`, `Rows`, or `FetchedAt`, so an estimate can never be mistaken for an empty
backlink profile. `CachedUntil` is nil when no unexpired snapshot exists. `MaxCostCents` is a
best-effort guard applied to the pre-estimate. Both methods require write scope because a cache
miss can spend provider budget.

```go
estimate, err := client.AnalyzeBacklinks(ctx, projectID, bisibility.AnalyzeBacklinksOptions{
	Target:       "example.com",
	TargetScope:  bisibility.BacklinkTargetScopeSite,
	EstimateOnly: true,
})
if err != nil {
	log.Fatal(err)
}
if estimate.Data.Estimate == nil {
	log.Fatal("expected an estimate")
}
fmt.Printf("estimated %.2f cents\n", estimate.Data.Estimate.EstimatedCostCents)

analysis, err := client.AnalyzeBacklinks(ctx, projectID, bisibility.AnalyzeBacklinksOptions{
	Target:       "example.com",
	TargetScope:  bisibility.BacklinkTargetScopeSite,
	ResultLimit:  100,
	MaxCostCents: 10,
})
if err != nil {
	log.Fatal(err)
}
if analysis.Data.Snapshot != nil {
	snapshot := analysis.Data.Snapshot
	fmt.Printf("%d of %d rows charged %.2f cents\n",
		snapshot.FetchedRowCount, snapshot.TotalRowsAvailable, snapshot.CostCents)
}
```

Use `AnalyzeBacklinks` with `EstimateOnly: true` for the current feature estimate.
`LoadMoreBacklinkRows`
appends paid rows to an unexpired snapshot and always returns a `BacklinksSnapshotResponse`,
never an estimate.

```go
more, err := client.LoadMoreBacklinkRows(ctx, projectID, bisibility.LoadMoreBacklinkRowsOptions{
	Target:      "example.com",
	TargetScope: bisibility.BacklinkTargetScopeSite,
	Limit:       100,
})
```

### Providers

`ConnectProvider` stores credentials and places the connection in the project fallback chain.
A new SERP connection starts disabled unless no other SERP connection is enabled, and is
placed after existing SERP connections.
`Priority` is optional and runs from 0 to 1000: `0` promotes the provider and renumbers the chain,
any other value reorders it, and omitting it keeps a reconnected provider's place and appends a new
connection. `Primary` is SDK sugar for `Priority` 0 and wins when both are set. The priority now
travels with the connect request, so a single call both connects and orders the provider.

Credential fields are provider specific. For Plausible, `Credentials.Login` is the site domain
configured in Plausible (its `site_id`, such as `example.com`) and defaults to the project domain
when omitted, and `Credentials.APIKey` is the Stats API token.

```go
priority := 0
connection, err := client.ConnectProvider(ctx, projectID, bisibility.ProviderIDPlausible,
	bisibility.ConnectProviderInput{
		Credentials: &bisibility.ProviderCredentialsInput{APIKey: statsAPIToken, Login: "example.com"},
		Priority:    &priority,
	})
```

`TestProviderConnection` reports a successful probe with `Message` `"Connected."` for SERP
providers and `"Connected · <detail>."` for analytics providers, where the detail names the
verified property or site.

### Project defaults

`UpdateProjectDefaults` replaces the schedule fields (`Frequency`, `CronExpression`,
`JitterMinutes`, `Timezone`) as a whole, so omitted schedule fields fall back to server defaults.
`SerpDepth` and `SerpStopOnMatch` are independent of the schedule: omitting either keeps its
stored value. `SerpDepth` accepts `10`, `20`, `50`, or `100` (see `bisibility.SerpDepths`); any
other value is rejected locally with a `ConfigurationError`.

```go
serpDepth := 50
defaults, err := client.UpdateProjectDefaults(ctx, projectID, bisibility.ProjectDefaultsPatch{
	Frequency:   bisibility.RankCheckFrequencyDaily,
	LocationKey: "US/Texas/Austin",
	SerpDepth:   &serpDepth,
})
```

### Search index

Read sitemaps and inspect 1-10 URLs using the project's existing Search Console
connection. No property override is accepted. Results are Google's indexed state,
not a live test, and may be partial or delayed. All operations are free. Inspection
requires write scope; manual and background calls share a project daily allowance,
not Google's quota. Per-URL errors remain in `Results`; provider rate limits include
`ResetAt` and `Scope` and stop further calls in the batch. Pass an unescaped absolute
HTTP or HTTPS sitemap URL of 1-2048 characters to `GetSearchIndexSitemap`.

```go
inspections, err := client.InspectSearchIndexURLs(ctx, projectID, bisibility.SearchIndexInspectionInput{
	URLs: []string{"https://example.com/pricing"},
}, bisibility.WithIdempotencyKey("inspect-pricing-001"))
```

`WithIdempotencyKey` replays the response without another inspection and enables
automatic retries. Without a key, inspections are not automatically retried.

`GetPageIndexingReport` reads stored completeness, freshness, grouped reasons and
estimated usage. `Complete=false` means the report is not a full-site census.
Each reason's nullable `OldestResultAt` is its oldest stored result timestamp.
`ListPageIndexingURLs` and `IteratePageIndexingURLs` support group, coverage state,
sitemap, source, search, cursor, limit and optional history (up to 100 changes per
URL). The optional `ChangedSince` filter includes URLs with a stored tracked change
at or after that time, before pagination. Manual-only URLs require
`Source: bisibility.PageIndexingSourceManual`.
For missing Google reasons, use `CoverageState: "Unspecified"`; filter
`inspection_failed` and `not_checked` by group alone. These free reads never call
Google and use the same project's existing connection.

`GetPageIndexingSettings` reads the background mode, allowance, supported modes
and estimated usage. `UpdatePageIndexingSettings` requires write scope and at least
one field; omitted fields stay unchanged and neither accepts null. The fixed daily
allowance accepts 0-2000, including explicit zero. Modes are `off`, `fixed` and
`available_quota` (self-host only). Use the response's `NextResetAt` timestamp.

```go
zero := 0
settings, err := client.UpdatePageIndexingSettings(ctx, projectID, bisibility.PageIndexingSettingsPatch{
	InspectionDailyLimit: &zero,
})
```

## Project schedules

The unified API manages rank, AI, Local monitor and data-sync schedules. Pass
`ListSchedulesOptions` to filter by kind or state and reuse the returned
`Meta.NextCursor` to fetch the next page. The default includes active and
paused schedules.

| Go method | Purpose |
| --- | --- |
| `ListSchedules` | List project schedules with cursor pagination. |
| `GetSchedule` | Read a schedule by its `sch_`, `ais_`, `lmn_` or `dsy_` public ID. |
| `PreviewSchedule` | Preview a create, update, keyword assignment or keyword creation draft. |
| `CreateSchedule` | Create a rank or AI schedule. |
| `UpdateSchedule` | Patch a rank or AI schedule, change rank membership, or change lifecycle state. |
| `SetKeywordSchedule` | Assign keywords to a project rank schedule or to Manual. |

When a preview requires review, show its cost and reasons before approval.
After approval, send its `PreviewToken`, `ExpectedRevision` and `WindowStart`
as a `ScheduleReviewSubmission` on the same write. Reads and previews
have no paid execution. Previews omit the idempotency header.

`SetKeywordSchedule` uses the existing keyword bulk endpoint. Select the project
with `WithProjectID` or the `X-Bisibility-Project` request header. Pass a nil
`ScheduleID` for Manual. Keyword create and patch inputs also accept a
`ScheduleID` and review. Find a keyword's membership in
`Keyword.Schedule.ScheduleID` and `Keyword.Schedule.ScheduleState` when present.
Use the unified methods in place of the deprecated keyword cadence inputs,
bulk `set_frequency` and Prompt Tracker schedule methods.

## Model Playground

| Go method | Purpose |
| --- | --- |
| `GetModelPlaygroundCatalog` | Read available model capabilities for a project-owned connection. |
| `EstimateModelPlaygroundRun` | Get a free, advisory estimate. |
| `PreviewModelPlaygroundRun` | Get a binding, expiring quote before paid execution. |
| `CreateModelPlaygroundRun` | Submit an approved quote with explicit consent. |
| `GetModelPlaygroundRun` | Read retained results and evidence by run UUID. |

Estimate and preview accept `ModelPlaygroundPreviewInput` and omit the
idempotency header. To create a run, send the quote ID and
`ModelPlaygroundEstimateConsent` with a caller-chosen `WithIdempotencyKey`.
The SDK sends the paid request once. If the result is uncertain, recover
explicitly with the same body and key. If the server returns
`ModelPlaygroundConfirmationRequired`, confirm with its nonce, content hash
and attempt IDs and use a fresh key for that changed body. Check
`ModelPlaygroundAdmission.Kind` for the admission outcome.

## SEO assistant

Every assistant method needs an app access token with the `api:assistant` scope, set with
`WithAccessToken`. API keys and personal access tokens are refused. A question returns its run at
once, and `StreamAssistantRunEvents` follows the answer:

```go
turn, err := client.CreateAssistantTurn(ctx, projectID, bisibility.CreateAssistantTurnInput{
	RequestID: requestID, // a new UUID for each question
	Text:      bisibility.StringValue("Which keywords dropped this week?"),
})
if err != nil {
	log.Fatal(err)
}

stream := client.StreamAssistantRunEvents(ctx, projectID, turn.Data.Run.ID, 0)
defer stream.Close()
for stream.Next() {
	event := stream.Event()
	switch event.Type {
	case bisibility.AssistantRunEventTextDelta:
		fmt.Print(*event.Delta)
	case bisibility.AssistantRunEventFinished:
		fmt.Println(event.Run.Status)
	}
}
if err := stream.Err(); err != nil {
	log.Fatal(err)
}
```

The stream returns every event once and in order and reconnects by itself. The HTTP client timeout
and `WithMaxRetries` do not apply to it: a connection is replaced after 30 seconds of silence, and
the stream fails after 5 reconnects in a row that receive nothing. Cancel the context or call
`Close` to leave early.

A run that ends with status `awaiting_approval` waits for `DecideAssistantToolCall`. Copy `ArgsHash`
and `MaxCostCents` from the proposed call, then read the same run again after `stream.LastSeq()`.
Questions and decisions are never repeated automatically. After a lost response, repeating the call
with the same `RequestID` is safe and creates no second run or charge.

## Methods

- Discovery: `GetHealth`, `GetLiveness`, `GetReadiness`, `GetOpenAPI`, `GetCapabilities`,
  `GetLLMSText`
- Public cost: `GetProviderRates`, `GetCostEstimate`
- Projects: `ListProjects`, `Projects`, `GetProject`, `UpdateProject`,
  `DeleteProject`, `UpdateProjectDefaults`
- API keys: `ListAPIKeys`, `CreateAPIKey`, `RevokeAPIKey`
- Keywords: `ListKeywords`, `KeywordsList`, `CreateKeywords`, `KeywordsCreate`,
  `AddKeywords`, `GetKeyword`, `UpdateKeyword`, `SetKeywordTargetURL`,
  `DeleteKeyword`, `BulkUpdateKeywords`, `SetKeywordSchedule`, `ResearchKeywords`, `GetKeywordMetrics`,
  `FindKeywordWeakSpots`, `ListRankMovers`
- Project data: `ListProjectSummaries`, `IterateProjectSummaries`, `GetProjectDataSources`,
  `RefreshProjectData`
- Assistant: `GetAssistantConfig`, `SetAssistantFunding`, `ListAssistantConversations`,
  `GetAssistantConversation`, `CreateAssistantTurn`, `StreamAssistantRunEvents`,
  `StopAssistantRun`, `DecideAssistantToolCall`
- AI Search: `GetAISearchPerformance`
- Measurement policy: `GetMeasurementPolicy`, `ConfigureMeasurementPolicy`
- Schedules and Model Playground methods are listed above.
- Rank checks: `ListRankChecks`, `RankHistory`, `ExportRankHistory`,
  `IterateRankHistory`, `RunRankCheck`, `RunRankCheckAndWait`, `RunCheck`,
  `GetRankCheckResult`
- Alert rules: `ListAlertRules`, `CreateAlertRule`, `UpdateAlertRule`,
  `DeleteAlertRule`, `ListTriggeredAlerts`, `MuteTriggeredAlert`,
  `MarkProjectAlertsRead`
- Team: `ListTeamMembers`, `ListTeamInvites`, `CreateTeamInvite`,
  `RevokeTeamInvite`, `RevokeProjectTeamInvite`
- Providers: `ListProviders`, `ConnectProvider`, `TestProviderConnection`,
  `UpdateProviderSettings`, `SetProviderEnabled`, `SetProviderPriority`,
  `SetPrimaryProvider`, `DisconnectProvider`
- Saved keywords: `ListSavedKeywords`, `IterateSavedKeywords`,
  `CreateSavedKeywords`, `DeleteProjectSavedKeyword`
- Domain overview: `AnalyzeDomainOverview`, `LoadDomainOverviewHistory`,
  `LoadDomainOverviewKeywords`, `LoadDomainOverviewPages`
- Backlinks: `AnalyzeBacklinks`, `LoadMoreBacklinkRows`
- Saved views: `ListSavedViews`, `CreateSavedView`, `DeleteSavedView`,
  `DeleteProjectSavedView`
- Competitors: `ListCompetitors`, `AddCompetitor`, `RemoveCompetitor`,
  `RemoveProjectCompetitor`
- Notification preferences: `GetNotificationPreferences`,
  `UpdateNotificationPreferences`
- Migration tokens: `ListMigrationTokens`, `MintMigrationToken`,
  `RevokeMigrationToken`, `RevokeProjectMigrationToken`
- Cloud import: `GetCloudImportCompatibility`, `ImportCloudExport`,
  `CreateCloudImportSession`, `UploadCloudImportChunk`,
  `UploadCloudImportChunkRaw`, `FinalizeCloudImportSession`
- Signals: `CreateSignal`, `ListSignals`
- Search index: `ListSearchIndexSitemaps`, `GetSearchIndexSitemap`, `InspectSearchIndexURLs`
- Page indexing: `GetPageIndexingReport`, `ListPageIndexingURLs`, `IteratePageIndexingURLs`,
  `GetPageIndexingSettings`, `UpdatePageIndexingSettings`
- Sitemap monitors: `ListSitemapMonitors`, `UpdateSitemapMonitor` (a project has one
  sitemap monitor and its monitor ID is the project ID)

List methods return `ListResponse[T]` with `Meta.NextCursor`. Resource methods
return typed resources. Cursor values are opaque: pass v3 API cursors back unchanged.

`ExportRankHistory` returns a cursor-paginated JSON page by default. Set
`Format: bisibility.RankHistoryExportFormatCSV` to receive the complete CSV document in the
response's `CSV` field.

Go 1.22 consumers can traverse every cursor list with the corresponding `Iterate*` method and a
`Pager`. Filters remain unchanged between pages:

```go
pager := client.IterateKeywords(ctx, projectID, &bisibility.ListKeywordsOptions{Tag: "api"})
for pager.Next() {
	keyword := pager.Item()
	fmt.Println(keyword.Text)
}
if err := pager.Err(); err != nil {
	log.Fatal(err)
}
```

Pagers cover project summaries, keywords, rank checks, signals, API keys including project API
keys, webhooks, alert rules, triggered alerts, team members, team invites, providers, saved views,
competitors, and migration tokens.

`ListKeywords` filters include `Intent` and `Topic` (case-insensitive exact
matches, sent as `filter[intent]` and `filter[topic]`). Provider methods
accept the connectable provider ids `dataforseo`, `serpapi`, `gsc`, `ga4`,
`plausible` (`bisibility.ProviderIDPlausible`), and `pagespeed` (`bisibility.ProviderIDPageSpeed`); self-hosted providers
such as Plausible take their instance URL via
`ProviderCredentialsInput.Endpoint`.

Some list endpoints expose typed metadata beyond pagination. `ListCompetitors`
returns `ListCompetitorsResponse` with markets and suggestions, and
`ListMigrationTokens` returns `ListMigrationTokensResponse` with import job
status.

Typed methods cover project context, agent reports, Brand Visibility,
prompt comparison, and site audits. Agent reports use strict `agr_` IDs;
`IterateAgentReports` preserves report-kind filters across v3 cursor pages. AI methods
require `MaxCostCents` and distinguish cost estimates from saved results.

Cloud-import writes authenticate with a migration token minted by
`MintMigrationToken`, passed as the first argument rather than through the
client API key. `GetCloudImportCompatibility` is an unauthenticated preflight.
The client supports package versions 6 and 7; `Version` defaults to 7 when zero.
Version 7 requires `LocationKey` for every package keyword, while version 6 uses
legacy market names without that field. Both versions require history rows to carry
`NormalizationVersion`, `Provider`, `RequestedDepth`, `Position`, `PreviousPosition`,
and `RankingURL` alongside `CheckedAt`. Nullable values remain explicit JSON nulls.
Version 5 is accepted only without ranking history. Sessions require version 6 or 7.
Compatibility discovery returns the integer versions advertised by the server, even
if this SDK cannot send them yet.
`CloudImportPackage` requires `project_id` plus non-nil `keywords`,
`alert_rules`, `competitors`, `notification_preferences`, and `saved_views`
collections. `CreateCloudImportSession` requires a strict `source_project_id`.
Although the route still says `sessions`, the returned ID and every chunk or
finalize path use the strict `imp_` public-ID namespace.

`UploadCloudImportChunk` accepts either `CloudImportKeywordsChunk` or
`CloudImportSectionsChunk`, so the `kind` discriminator is fixed by the Go
type. Alert-rule targets similarly use `CloudImportKeywordAlertTarget` or
`CloudImportTagAlertTarget`. The SDK rejects v4 payloads, raw IDs, camel-case
aliases for snake-case fields, and incomplete required shapes before sending a
request.
`UploadCloudImportChunkRaw` streams a pre-serialized JSON body from an
`io.Reader` and can set `Content-Encoding: gzip` for a compressed chunk.

```go
session, err := client.CreateCloudImportSession(ctx, migrationToken, bisibility.CloudImportSessionCreate{
	ChunkCount:      1,
	SourceProjectID: projectID,
})
if err != nil {
	log.Fatal(err)
}
_, err = client.UploadCloudImportChunk(ctx, migrationToken, session.SessionID, 0, bisibility.CloudImportKeywordsChunk{
	Checksum: "sha256:0000000000000000000000000000000000000000000000000000000000000000",
	Keywords: []bisibility.CloudImportKeyword{{
		ID:       keywordID,
		Keyword:  "rank tracker",
		Device:   bisibility.DeviceDesktop,
		Location: "United States",
        LocationKey: "US",
	}},
})
if err != nil {
	log.Fatal(err)
}
```

Check-summary preferences use `CheckNotificationSettingInputAll`,
`CheckNotificationSettingInputImportant`, or `CheckNotificationSettingInputNone` on
`UpdateNotificationPreferencesInput.CheckNotificationSetting`. Optional
`CheckNotificationTopN` and `CheckNotificationPositionMove` pointers accept 1 through 100;
the server defaults are 10 and 5. `ProviderIncidentInApp` is an independent boolean pointer.
`CheckInApp` remains readable for compatibility; writes are ignored by the server and
reported in `UpdatedNotificationPreferences.Warnings`. Cloud imports preserve the legacy
value for portability; legacy rows import as Important regardless of that value.

Rank checks expose optional `ComparisonAllowed`, `ResultCompleteness`, `ReturnedDepth`,
and `EvidenceProjection`. Run reads include `EvidenceProjections` linked by `CheckID`.
Legacy history rows and version 2 observations and attempts include the same nullable
provider evidence and recovery details. A nil depth is unknown; partial or unresolved
evidence does not establish full-depth absence. Response enum values remain open to
future server additions.

## Account analytics consent

Account analytics permission is separate from browser replay. A null decision timestamp
means pending. These authenticated account operations require a personal token; the server
also enforces supported first-party authorization. An update sends only the explicit
analytics boolean and preserves a refusal (`false`) in the request.

```go
consent, err := client.GetAnalyticsConsent(ctx)
consent, err = client.UpdateAnalyticsConsent(ctx, bisibility.UpdateAnalyticsConsentInput{
    Analytics: false,
})
```

## Errors

`APIError.Code()` returns the server's problem code. Use `errors.As` for
`*ScheduleReviewRequiredError` (HTTP 428, `schedule_review_required`) or
`*ScheduleConflictError` (HTTP 409, `schedule_review_stale`,
`data_sync_connection_required` or `schedule_local_conflict`). Both wrap
`*APIError` and retain its problem details. A 503 with
`details.retryable: false` returns immediately.

All SDK-defined errors implement `bisibility.BisibilityError`. Non-2xx API responses return
`*bisibility.APIError`; the original RFC problem details body is available on `err.Problem`.
`IsRateLimit`, `IsNotFound`, and `RetryAfter` provide common status helpers. Sensitive response
headers are removed before an API error is exposed.

```go
keyword, err := client.GetKeyword(ctx, "kw_z9y8x7w6v5u4t3s2r1q0p9n8")
if err != nil {
	var apiErr *bisibility.APIError
	if errors.As(err, &apiErr) {
		log.Printf("status=%d detail=%s", apiErr.StatusCode, apiErr.Problem.Detail)
	}
	log.Fatal(err)
}
_ = keyword
```

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

## Saved reports and provider budgets

Saved report reads never invoke a provider. Use `fresh_until` to determine freshness;
`state` is `fresh` or `stale`, while a domain report keeps its data outcome in `data_state`.
Own-key and credit budgets are independent. Omit a field to keep it and explicitly clear
a surface to remove its budget. Credit budgets always use cents.

```go
saved, err := client.ListStoredResearchReports(ctx, projectID)
report, err := client.GetStoredResearchReport(ctx, projectID, bisibility.StoredReportKeywordResearch, bisibility.StoredResearchReportOptions{Seed: "example", ResultLimit: 100})
budgets, err := client.ListProviderBudgets(ctx, projectID)
updated, err := client.UpdateProviderBudgets(ctx, projectID, bisibility.ProviderIDDataForSEO, bisibility.ProviderBudgetsUpdate{
    Own: &bisibility.ProviderBudgetPatch{App: bisibility.ClearProviderBudget()},
    Credits: &bisibility.ProviderBudgetPatch{Programmatic: bisibility.ProviderBudgetValue(bisibility.ProviderMonthlyBudget{AmountPerMonth: 500, Unit: "cents"})},
})
```

`report.Data` populates exactly one of `Backlinks`, `DomainOverview`, or `KeywordResearch`.

## Prompt Tracker

Prompt Tracker methods manage project topics, immutable prompt revisions, disabled-by-default
schedules, runs, samples, history, comparable trends, and evidence exports. Resource IDs use
`ait_`, `aip_`, `apr_`, `ais_`, `air_`, and `asm_`. Preview before launching paid work, pass the
preview credential/budget/consent revisions, and provide explicit consent plus an
`Idempotency-Key` for launch or retry. Preview never submits a provider task. Preserve the
returned decimal USD strings, null amounts, unknown measurement states, original observation
times, and cited sources. Model API tests and consumer observations remain distinct evidence
sources.

The free AI research catalog supplies current model and locale choices. Prompt comparison
supports hard caps and explicitly consented provider actual-cost mode. Actual-cost mode requires
`non_guaranteed_estimate_v1` acknowledgement and an advisory estimate limit; execution also
requires the estimate credential reference and a stable UUID. An advisory limit is not a
guaranteed maximum charge.

## Prompt Research

`SuggestPromptResearchPrompts` and `AcceptPromptResearchSuggestions` use
`/projects/{project_id}/prompt-research/suggestions`. Model prompt generation uses
`PromptResearchSuggestionsPreview` followed by `PromptResearchSuggestionsGenerate`. Review all
five context fields, selected competitors, model and market. The complete snapshot must fit
within 5000 serialized Unicode characters. Generation requires the unexpired frozen preview,
explicit paid consent and `WithIdempotencyKey` with a stable UUID. Forecasts are not guaranteed
maximum costs. Accepted edits retain `GenerationReference`; provider dataset prompts require a
verified `ProviderDatasetReference`. Generated popularity and unknown USD costs remain null.

## Response evidence compatibility

Rank checks expose optional `observation_completeness`, and keywords expose optional
`latest_check` and `latest_successful_check`. Older responses can omit these fields.
Only complete coverage supports absence within the requested depth; a positive position
remains valid with unknown or truncated coverage. A newer failure retains the prior success.

Site backlinks normally have 12 history months. A successful partial snapshot has
`history: []` and `history_unavailable: true`; preserve its summary, rows and confirmed cost.
Page scope does not request history. Missing availability metadata uses the legacy default.
A failed summary remains an HTTP error with current-response evidence in problem `details`:
`cost_cents: null` is an unknown total, while `known_summary_cost_cents` is confirmed.

## Versioned retained history export

Opt in with version 2 to retain report quality, metric versions, frozen selection
and signed continuation cursors. Keep stream, basis, from/to and keyword selection
unchanged on every page. The default remains legacy v1 rows. Observations include
bounded normalized items; opaque CID strings retain all original digits. The
recorded-at attempts stream also contains actual run/item variants without checks,
including cancelled, deferred and blocked outcomes. Full-project exports retain
explicit project-only runs; selected exports report unresolved membership exclusions.
CSV contains a complete bounded report manifest and accepts no cursor. Oversized
sources fail with 413, and changed signed snapshots fail with 409.

See the [rank-history contract](https://bisibility.com/docs/api/rank-history).

### Retained Local monitor reads

`ListLocalMonitorRuns`, `GetLocalMonitorRunResult`, `ListLocalMonitorPointListings`,
`ListLocalMonitorPointHistory` and `ExportLocalMonitorRun` use GET only.
They never start paid measurements, schedules or rematching.
Pass the project's `prj_…`, monitor `lmn_…`, run `lmr_…` and target `lmt_…` IDs.
`LocalMonitorReadOptions.AsOf` and history `From`/`To` require exact UTC
millisecond instants. `LocalMonitorHistoryOptions.Cursor` is a pointer so absent
and invalid empty cursors remain distinct; opaque cursors contain 1–8000 characters.

```go
result, err := client.GetLocalMonitorRunResult(ctx, projectID, monitorID, runID,
    &bisibility.LocalMonitorReadOptions{AsOf: "2026-10-12T12:00:00.000Z"})
export, err := client.ExportLocalMonitorRun(ctx, projectID, monitorID, runID,
    &bisibility.LocalMonitorExportOptions{Version: "1", Format: "csv"})
```

History uses `occurrence_created_at`. Nullable ranks, timestamps, axes and
`policy_epoch` preserve unknown evidence. CID is an opaque string, never a number.
Required response shapes, ID namespaces and report/version discriminants are
validated; future metadata enum values remain readable. JSON export is in
`LocalMonitorExportResponse.Report`; CSV is exact server text in `.CSV`.
Existing authentication, context cancellation, timeout, retry and error behavior
remains shared with the other SDK methods.

### Retained rank-check run reads

`ListRankCheckRuns` and `GetRankCheckRun` read the public execution state without
launching a measurement or requiring a completed check. Use project `prj_` and
run `rcr_` IDs. List filters support `Segment` (`history` or `planned`),
comma-separated `Status`, opaque `Cursor` and `Limit` (1-200).
`RankCheckRunRead` preserves nullable timestamps, cost, usage and provider estimates;
future execution and polling states remain readable strings.

Project defaults previews require `reviewed_project_defaults: v1`. Call `PreviewProjectDefaults` with a draft, present its signed preview and impact, then explicitly submit the same draft with `ProjectDefaultsReview` through `UpdateProjectDefaults`. Keep the revision as a string and reuse one command key for retries. Preview never changes project settings.

### Saved-view definitions and API additions

`SavedView.Definition` retains keyword and competitor definitions for versions 1 and 2.
Keyword definitions expose `Filters.AIOverviewShown`, including explicit `false`, and
version 2 exposes `ReportScope.View` with `SavedViewReportAIOverviews`. Older responses
may omit the definition or the filter; an absent filter decodes as false. Set the
optional `SavedViewConfig.Filters.AIOverviewShown` pointer to send explicit false on
`CreateSavedView`. The server returns the normalized definition on create and list.

`GetDomainVerification`, `IssueDomainVerification`, and `CheckDomainVerification`
manage project-domain proofs. A missing proof is `DomainVerificationResponse.Data == nil`.
`GetSiteAuditRun`, `CancelSiteAuditRun`, `ResumeSiteAuditRun`, and `ListSiteAuditPages`
use project and `agr_` report IDs. Page reads support offset 0-100000 and limit 1-100;
a nil `NextOffset` ends pagination. These reads do not launch a crawl.

`GetSearchPerformanceTotals` returns all-query totals, freshness, and an optional
previous period for inclusive Pacific dates. `DeleteMe` requires the account email
and server-enforced deletion authorization. `ListDevicePushTokens`,
`RegisterDevicePushToken`, and `DeleteDevicePushToken` manage `dpt_` device registrations;
responses contain only a token suffix. All operations retain shared request options.

`GetAISearchPerformance` returns finalized AI Search clicks and impressions grouped by date, page,
country or device. They are already part of the totals for the same search type.
`GetMeasurementPolicy` and `ConfigureMeasurementPolicy` read and save how long stored measurements
stay fresh. Send back the `PolicyEpoch` you read; a newer stored policy is not overwritten.

`CreateAgentReport` accepts external report kinds. `prompt_research` and
`challenge_report` are reserved producer kinds.
