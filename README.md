# AI Coding Agent Bot

An event-driven, Git-provider-agnostic and AI-agent-agnostic automation platform that turns issue and pull request comments into controlled software engineering tasks.

Open [index.html](index.html) in a browser for a four-step walkthrough of the planned GitLab workflow. Choose English or 日本語 in the header, or open `index.html#ja` for Japanese. The example runs offline and posts no comments.

## Run the local preview

The current implementation accepts signed GitHub issue and pull request conversation comments, queues tasks in SQLite, and generates deterministic previews for `@ai-bot plan` and `@ai-bot analyze`. The architecture below also describes planned features. The preview runtime does not call a model or check out repositories.

| Go module | Responsibility |
| --- | --- |
| Root (`issuebot.local/app`) | HTTP gateway, SQLite queue, configuration, and worker entry point |
| `modules/core` | Task types, command parser, worker, and runtime interface |
| `modules/github` | Webhook authentication, event normalization, GitHub authorization, and comment publication |

Use Go 1.24 or later. From the repository root:

```sh
go build ./cmd/issuebot
go test ./... ./modules/core/... ./modules/github/...
GITHUB_WEBHOOK_SECRET=demo-secret ISSUEBOT_REPOSITORY_IDS=123 go run ./cmd/issuebot -demo
```

Send the signed fixture from a second terminal. The first delivery returns HTTP 202 and prints a preview to the server terminal. Repeating the command returns HTTP 204.

```sh
fixture=tests/fixtures/webhooks/github-issue-comment.json
signature=$(openssl dgst -sha256 -hmac demo-secret "$fixture" | awk '{print $NF}')
curl -i http://127.0.0.1:8080/webhooks/github/local \
  -H 'Content-Type: application/json' \
  -H 'X-GitHub-Event: issue_comment' \
  -H 'X-GitHub-Delivery: demo-1' \
  -H "X-Hub-Signature-256: sha256=$signature" \
  --data-binary @"$fixture"
```

### Connect a GitHub test repository

1. Set `GITHUB_WEBHOOK_SECRET` to a random secret, `ISSUEBOT_REPOSITORY_IDS` to a comma-separated list of numeric repository IDs, and `GITHUB_BOT_LOGIN` to the dedicated account's login. Supply a repository-scoped token for that account as `GITHUB_TOKEN`. Scope it to read repository metadata and write issue or pull request comments. [GitHub collaborator permissions](https://docs.github.com/en/rest/collaborators/collaborators#get-repository-permissions-for-a-user) · [GitHub issue comment permissions](https://docs.github.com/en/rest/issues/comments#create-an-issue-comment)
2. Run `go run ./cmd/issuebot`. The server listens on `127.0.0.1:8080` by default. Override it with `ISSUEBOT_LISTEN` if required by your proxy.
3. Configure a repository webhook for **Issue comments**, select JSON, and use the same secret. Point GitHub at `/webhooks/github/local` on your HTTPS proxy. [GitHub webhook validation](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries)
4. Add `@ai-bot plan` as a collaborator with write access. The worker checks the current repository and actor IDs and verifies the actor's write permission before posting.

Use `ISSUEBOT_DB` to change the SQLite file location. The default files are `issuebot-demo.db` and `issuebot.db` for demo and GitHub modes respectively. Repeated deliveries and repeated comment IDs are deduplicated. On graceful shutdown, the worker stops taking new tasks and lets the current task finish within its existing 30-second timeout. It allows another 5 seconds to save the outcome. Expired claims and failed publication attempts are marked `indeterminate` for manual review. GitHub comments carry an `issuebot-task` HTML marker with the task ID.

## 1. Overview

Developers interact with an AI bot directly from GitHub, GitLab or other Git hosting platforms using mentions and commands. The bot receives webhook events, validates authorization, schedules tasks, invokes an isolated coding agent, and reports results back to the originating issue or pull request.

### Goals

- Support multiple Git providers and AI agent runtimes through adapters.
- Run agents locally, on private infrastructure, or in the cloud.
- Automate implementation, code review, testing, bug investigation and documentation.
- Support asynchronous execution, retries, cancellation, auditing and cost controls.
- Require human review before merging generated changes.

### Non-goals

- Building a new foundation model or coding agent from scratch.
- Automatically deploying generated code to production.
- Providing unrestricted shell or infrastructure access to agents.

## 2. Example usage

```text
@ai-bot plan
@ai-bot implement Add Redis distributed locking with unit tests.
@ai-bot review Focus on security and concurrency.
@ai-bot test
@ai-bot analyze Investigate the reported timeout.
@ai-bot status
@ai-bot cancel <task-id>
@ai-bot retry <task-id>
```

| Command | Behavior | Default permission |
|---|---|---|
| plan | Produce an implementation plan | Read |
| analyze | Investigate code and report findings | Read |
| review | Review PR/MR changes | Read |
| implement | Modify code and propose PR/MR | Write to bot branch |
| fix | Implement a targeted fix | Write to bot branch |
| test | Generate and execute tests | Write to bot branch |
| docs | Generate documentation | Write to bot branch |
| status | Report task state | Authorized requester |
| cancel | Request task cancellation | Owner or administrator |
| retry | Create a new attempt | Authorized requester |

Commands must appear at the beginning of a new comment, outside quoted text and code blocks. A mention alone is not an execution command.

## 3. System architecture

```mermaid
flowchart TD
    GH[GitHub Webhooks] --> GW[Webhook Gateway]
    GL[GitLab Webhooks] --> GW
    BB[Bitbucket Webhooks] --> GW
    GT[Gitea / Forgejo Webhooks] --> GW
    GW --> V[Provider Adapter / Signature Verification]
    V --> N[Normalized Event]
    N --> P[Command Router / Authorization Policy]
    P --> O[Task Store / Transactional Outbox]
    O --> Q[Task Queue]
    Q --> W[Agent Worker / Orchestrator]
    W --> S[Isolated Workspace]
    S --> A[Agent Runtime Adapter]
    A --> C[Codex CLI]
    A --> CC[Claude Code]
    A --> OC[OpenCode / Custom Agent]
    W --> R[Result Publisher]
    R --> API[Git Provider API Adapter]
    API --> GH2[GitHub Issue / PR]
    API --> GL2[GitLab Issue / MR]
    API --> OT[Other Providers]
    W --> O
```

### Components

| Component | Responsibility |
|---|---|
| Webhook Gateway | Receive raw events, authenticate, enforce payload limits |
| Provider Adapter | Normalize events and expose Git hosting operations |
| Command Router | Parse mentions and map commands to workflows |
| Policy Engine | Validate requester, repository and command permissions |
| Task Store | Persist tasks, leases, attempts, audit records and outbox |
| Task Queue | Deliver work asynchronously, with retry and DLQ support |
| Worker | Claim tasks, manage cancellation, timeouts and execution |
| Workspace Manager | Create isolated repositories and clean up artifacts |
| Agent Adapter | Translate execution requests into runtime-specific operations |
| Result Publisher | Publish comments, branches and PRs/MRs idempotently |

## 4. Git provider integration

The following is a proposed compatibility roadmap, not a claim of implemented support.

| Provider | Incoming event | Authentication | Outbound identity | Phase |
|---|---|---|---|---|
| GitHub Cloud / Enterprise | `issue_comment` (created), `pull_request_review_comment` (created) | HMAC-SHA256, `X-Hub-Signature-256` | GitHub App installation token | MVP |
| GitLab SaaS / Self-Managed | Note Hook, new Issue/MR comment | Configured signing mechanism; legacy `X-Gitlab-Token` where applicable | Scoped bot or project access token | MVP |
| Bitbucket Cloud | `issue:comment_created`, `pullrequest:comment_created` where available | Provider-supported webhook signature | Scoped access token / OAuth | Phase 2 |
| Gitea / Forgejo | Issue and PR comment events | Provider/version-specific HMAC signature | Scoped bot token | Phase 2 |
| Azure DevOps | PR comment service hook; other work-item triggers where supported | Configured service-hook authentication | Scoped service identity | Phase 3 |

Bitbucket Data Center is a separate integration. Event names, signature support, token scopes and feature availability must be validated against each supported server version. GitHub PR conversation comments arrive via `issue_comment`; inline review comments use a different event. GitLab personal accounts do not provide a general per-user mention webhook: configure project or group webhooks instead.

### Webhook endpoints

```http
POST /webhooks/github/{integration_id}
POST /webhooks/gitlab/{integration_id}
POST /webhooks/bitbucket/{integration_id}
POST /webhooks/gitea/{integration_id}
POST /webhooks/azure-devops/{integration_id}
```

Each integration has a registered tenant, provider instance, secret reference, bot identity and repository allowlist. Never infer trust from a clone URL in the payload.

Verify signatures against the original request bytes before parsing JSON. Reject invalid authentication, unsupported actions and oversized payloads. Acknowledge accepted events only after durable persistence; do not execute agents in the HTTP request lifecycle.

### Normalized event

```json
{
  "schema_version": 1,
  "integration_id": "company-gitlab",
  "provider": "gitlab",
  "delivery_id": "delivery-uuid",
  "event_type": "comment.created",
  "repository": {"id": "200", "full_name": "company/backend"},
  "target": {"type": "issue", "number": 123},
  "actor": {"id": "100", "username": "developer"},
  "comment": {"id": "789", "body": "@ai-bot implement"}
}
```

Use stable provider IDs scoped to the integration. Resolve repository metadata and current permissions through trusted provider APIs. Ignore bot-generated events and edited comments by default.

### Go provider interfaces

```go
type WebhookAdapter interface {
    Verify(ctx context.Context, headers http.Header, body []byte) error
    Normalize(ctx context.Context, headers http.Header, body []byte) ([]Event, error)
}

type GitProvider interface {
    GetRepository(ctx context.Context, ref RepositoryRef) (Repository, error)
    GetTarget(ctx context.Context, ref TargetRef) (Target, error)
    GetPermissions(ctx context.Context, repo RepositoryRef, actorID string) (Permissions, error)
    PostComment(ctx context.Context, ref TargetRef, body string) (string, error)
    CreateChangeRequest(ctx context.Context, req ChangeRequest) (ChangeRequestResult, error)
}
```

Interfaces are illustrative; domain types and provider-specific error mappings must be implemented. Keep webhook verification separate from authenticated outbound API clients.

## 5. Agent runtime abstraction

| Runtime | Proposed execution mechanism |
|---|---|
| Codex CLI | `codex exec` |
| Claude Code | `claude -p` |
| OpenCode | `opencode run` |
| Custom agent | SDK, subprocess or authenticated HTTP API |

```go
type AgentRuntime interface {
    Name() string
    Execute(ctx context.Context, req AgentRequest, sink EventSink) (AgentResult, error)
}
```

`AgentRequest` includes task ID, workspace path, prompt, approved model, execution deadline and tool policy. `AgentResult` includes exit status, summary, changed files, artifacts and usage metrics when available.

Use subprocess argument arrays rather than shell interpolation. Pin and test CLI versions. Cancellation must terminate the entire sandbox/process group, not just the parent process. The runtime adapter must not be the sole security boundary.

Authentication is runtime-specific. Personal subscriptions may be suitable for individual experiments where permitted, but do not assume unlimited usage or authorization for shared unattended workloads. API credentials and subscription usage are separate; validate applicable terms and limits before deployment.

## 6. Task lifecycle

```mermaid
stateDiagram-v2
    [*] --> Queued
    Queued --> Running
    Queued --> Cancelled
    Running --> Publishing
    Running --> RetryWaiting: transient failure
    RetryWaiting --> Queued
    Running --> Failed: permanent failure
    Running --> Cancelling
    Cancelling --> Cancelled
    Publishing --> Succeeded
    Publishing --> RetryWaiting: transient failure
    Publishing --> Failed
    RetryWaiting --> Cancelled
    Succeeded --> [*]
    Failed --> [*]
    Cancelled --> [*]
```

### Execution workflow

1. Authenticate and normalize the incoming webhook.
2. Parse the command and authorize the actor against the repository policy.
3. Persist the task and outbox entry atomically; acknowledge the webhook.
4. Dispatch to the queue and claim using a conditional lease.
5. Revalidate permissions, fetch issue/PR context and resolve an immutable base commit.
6. Create an isolated workspace and post an acknowledgement.
7. Load approved repository instructions and invoke the selected runtime.
8. Run configured lint, build, tests and secret scanning.
9. For write commands, validate the diff and push a task-specific bot branch.
10. Create or update a PR/MR, publish results and clean up the workspace.

Read-only commands never push branches. Failed quality gates prevent publication by default. Publication retries resume from checkpoints rather than rerunning the agent unnecessarily. Never automatically merge a change request.

### Reliability

- Deduplicate deliveries using integration ID and provider delivery ID; additionally enforce a unique command key based on integration, repository and comment ID.
- Use a transactional outbox to avoid losing tasks between persistence and queue publication.
- Assume at-least-once delivery; use conditional leases, heartbeats and fencing tokens.
- Serialize conflicting write tasks per repository/target; use independent workspaces for parallel tasks.
- Apply bounded exponential backoff with jitter, honor provider rate limits and send exhausted tasks to a DLQ.
- Use stable task markers in comments and branch names to reconcile uncertain API outcomes.
- Cancellation is cooperative until the sandbox is terminated; already published external effects may remain and must be reported.

## 7. Security architecture

Treat comments, issue descriptions, repository contents and agent outputs as untrusted input, including prompt injection attempts.

| Risk | Control |
|---|---|
| Forged webhook | Raw-body signature verification or configured secret authentication, TLS, replay protection where supported |
| Unauthorized command | Provider permission check, repository allowlist, command-level policy |
| Privilege escalation | Least-privilege credentials, separate read and publication identities where feasible |
| Prompt injection | Sandbox enforcement, restricted tools, approved workflow, human review |
| Credential exfiltration | No provider write tokens or cloud credentials inside agent sandbox; redacted logs |
| SSRF | Registered provider base URLs, restricted redirects and outbound allowlists |
| Malicious repository code | Isolated execution of tests/builds, no host mounts or Docker socket |
| Resource exhaustion | CPU, memory, disk, runtime and concurrency quotas |
| Supply-chain risk | Pinned images and dependencies, controlled package access |
| Unsafe changes | Protected branches, diff checks, secret scanning, mandatory review |

Use ephemeral non-root containers with restricted capabilities, read-only root filesystem where feasible, and network denied by default. For hostile multi-tenant workloads prefer stronger VM/microVM isolation. Fetch repositories and publish changes through trusted components outside the agent sandbox. Do not expose production networks or secrets to agents.

## 8. Deployment modes

### Local development / single host

```mermaid
flowchart LR
    G[Git Provider] --> H[HTTPS Gateway]
    H --> D[(SQLite Task Store)]
    D --> W[Local Worker]
    W --> C[Docker Sandbox]
    W --> P[Git Provider API]
```

Use a durable SQLite-backed queue for a single host. An HTTPS reverse proxy or approved tunnel is needed if the provider cannot reach the gateway. For production, avoid exposing the worker itself.

### AWS gateway + private/local workers

```mermaid
flowchart TD
    G[Git Providers] --> AP[API Gateway]
    AP --> L[Lambda Webhook Handler]
    L --> DB[(DynamoDB Tasks / Outbox)]
    DB --> DS[DynamoDB Streams / Outbox Dispatcher]
    DS --> Q[SQS]
    Q --> W[Local or Private Worker - Long Polling]
    Q --> DLQ[Dead Letter Queue]
    W --> S[Isolated Agent Sandbox]
    W --> P[Git Provider APIs]
    W --> DB
    SM[Secrets Manager] --> L
    SM --> W
    L --> CW[CloudWatch]
    W --> CW
```

The worker initiates outbound HTTPS connections; no inbound public port is required on the local machine. Configure queue visibility extension, task leases, retention, outbox reconciliation and DLQ alarms. A worker can also run on EC2 or ECS with a suitable isolation strategy. Keep long-running agent execution out of Lambda.

## 9. Proposed repository structure

```text
ai-coding-agent-bot/
├── cmd/
│   ├── gateway/
│   └── worker/
├── internal/
│   ├── domain/
│   ├── webhook/
│   ├── provider/
│   │   ├── github/
│   │   ├── gitlab/
│   │   ├── bitbucket/
│   │   └── gitea/
│   ├── agent/
│   │   ├── codex/
│   │   ├── claude/
│   │   └── opencode/
│   ├── command/
│   ├── policy/
│   ├── orchestrator/
│   ├── workspace/
│   ├── publisher/
│   ├── queue/
│   ├── store/
│   └── telemetry/
├── configs/
├── deployments/
│   ├── docker/
│   └── terraform/aws/
├── tests/
│   ├── fixtures/webhooks/
│   ├── contract/
│   └── integration/
├── AGENTS.md
├── Makefile
├── go.mod
└── README.md
```

## 10. Configuration example

The following YAML is a proposed configuration contract, not an existing executable configuration.

```yaml
server:
  listen: ':8080'
  max_webhook_bytes: 2097152

integrations:
  - id: company-github
    provider: github
    base_url: https://github.com
    bot_username: ai-bot[bot]
    mention: '@ai-bot'
    webhook_secret_ref: env:GITHUB_WEBHOOK_SECRET
    credential_ref: env:GITHUB_APP_PRIVATE_KEY
    app_id: 12345
    installation_id: 67890
    repositories: [company/backend]
  - id: company-gitlab
    provider: gitlab
    base_url: https://gitlab.example.com
    bot_username: ai-bot
    mention: '@ai-bot'
    webhook_secret_ref: env:GITLAB_WEBHOOK_SECRET
    credential_ref: env:GITLAB_BOT_TOKEN
    repositories: [company/backend]

queue:
  driver: sqlite # alternatively sqs
store:
  driver: sqlite # alternatively dynamodb
  path: ./data/tasks.db

agents:
  codex:
    driver: codex-cli
    enabled: true
  claude:
    driver: claude-code
    enabled: false

routing:
  plan: codex
  analyze: codex
  review: codex
  implement: codex
  test: codex

worker:
  concurrency: 2
  timeout: 30m
  max_attempts: 3
  workspace_root: /var/lib/agent-bot/workspaces

security:
  sandbox: docker
  network: deny-by-default
  allow_auto_merge: false
  require_quality_gates: true
  write_commands_min_role: developer
```

Map `developer` to provider-specific effective write permissions; do not compare raw role names across providers. Runtime network access needed for model APIs must be explicitly allowed via a controlled proxy or equivalent mechanism. Secrets are references, never plaintext committed to Git.

## 11. Data model and management API

| Entity | Key fields |
|---|---|
| Integration | ID, tenant, provider, instance, secret references, policy |
| Event | Integration ID, delivery ID, normalized payload, received time |
| Task | ID, command key, target, requester, status, runtime, base SHA, timestamps |
| Attempt | Task ID, attempt number, lease, fencing token, error, usage |
| Publication | Task ID, branch, commit SHA, PR/MR ID, comment IDs |
| Outbox | ID, task ID, delivery state, retry time |
| Audit | Actor, action, target, decision, timestamp |

Proposed authenticated management endpoints:

```http
GET  /healthz
GET  /readyz
GET  /api/v1/tasks
GET  /api/v1/tasks/{id}
POST /api/v1/tasks/{id}/cancel
POST /api/v1/tasks/{id}/retry
```

Enforce tenant and repository authorization on every management operation. Health endpoints must not expose secrets or internal task data.

## 12. Observability and cost management

Use structured logs and OpenTelemetry-compatible traces with task ID, integration ID, delivery ID and attempt number. Record queue depth, oldest task age, webhook rejection rate, execution duration, failure rate, retries, provider API throttling and sandbox resource usage.

Record model/token usage only when the runtime exposes reliable metrics. Support per-tenant and per-repository concurrency, daily task limits, execution deadlines and configurable budget policies. Subscription limits may not expose a reliable programmatic balance; handle quota exhaustion explicitly rather than assuming unlimited capacity.

Redact credentials, sensitive prompts and source code from operational logs. Define retention and deletion policies for task artifacts.

## 13. Testing strategy

- Unit tests: command parsing, authorization, state transitions, signature verification and idempotency.
- Provider contract tests: real sanitized webhook fixtures, invalid signatures, duplicate events, bot loops and API errors.
- Runtime contract tests: fake agent executable, timeouts, cancellation, output parsing and missing usage data.
- Integration tests: queue/store recovery, outbox dispatch, lease expiry and publication reconciliation.
- Security tests: malicious prompts, repository scripts, path traversal, SSRF and attempted credential access.
- End-to-end tests: GitHub and GitLab test repositories from mention to PR/MR creation.

## 14. Implementation roadmap

| Phase | Deliverables | Acceptance criteria |
|---|---|---|
| 1 — MVP | Go gateway, GitHub/GitLab adapters, SQLite, Codex, local worker | Authorized comment creates exactly one logical task; result returns to originating issue |
| 2 — Reliability | Docker isolation, cancellation, retries, leases, PR/MR publishing | Duplicate deliveries and worker crashes do not create duplicate logical changes |
| 3 — Extensibility | Claude Code/OpenCode, Bitbucket Cloud, Gitea/Forgejo | New adapters pass shared contract tests without modifying core routing |
| 4 — Cloud | AWS Terraform, SQS, DynamoDB, monitoring, private workers | End-to-end execution without inbound worker access; DLQ and recovery tested |
| 5 — Enterprise | Tenant isolation, quotas, approval workflows, audit UI | Cross-tenant access denied; sensitive actions require configured approval |

Security-critical controls (authentication, authorization, isolation for real agent execution, and protected branches) are prerequisites for any real repository deployment, not optional future enhancements.

## 15. Technology stack

| Layer | Proposed technology |
|---|---|
| Language | Go |
| HTTP | net/http or Gin |
| Local persistence | SQLite |
| Cloud persistence | DynamoDB |
| Cloud queue | Amazon SQS |
| Runtime isolation | Docker; stronger isolation for untrusted tenants |
| Infrastructure | Terraform |
| Telemetry | slog, OpenTelemetry, CloudWatch |
| CI | GitHub Actions / GitLab CI |

## 16. References

- GitHub webhooks: https://docs.github.com/en/webhooks
- GitHub webhook events: https://docs.github.com/en/webhooks/webhook-events-and-payloads
- GitLab webhooks: https://docs.gitlab.com/user/project/integrations/webhooks/
- GitLab webhook events: https://docs.gitlab.com/user/project/integrations/webhook_events/
- Bitbucket Cloud webhooks: https://support.atlassian.com/bitbucket-cloud/docs/manage-webhooks/
- Gitea documentation: https://docs.gitea.com/
- Azure DevOps service hooks: https://learn.microsoft.com/en-us/azure/devops/service-hooks/overview

## Project status

The local GitHub preview is implemented. GitLab, isolated coding runtimes, branch and PR creation, automatic retries, and cloud deployments remain roadmap items. License selection is pending.
