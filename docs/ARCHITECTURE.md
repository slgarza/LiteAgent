# Architecture

[Project README](../README.md)

One process binds to loopback, serves embedded assets, stores durable state and runs the scheduler. The web and terminal clients use the same API. There is no hosted backend.

```mermaid
flowchart LR
    Web[Web chat] --> API[Loopback API]
    CLI[Terminal client] --> API
    API --> Store[Local JSON store]
    API --> Agent[Agent run]
    Scheduler[Scheduler] --> Agent
    Scheduler --> Store
    Agent --> Provider[Model provider]
    Agent --> Browser[Chrome / WebDriver]
    Agent --> Files[Scoped filesystem]
    Agent --> MCP[Configured MCP servers]
    Agent --> Store
```

## Source map

| Location | Responsibility |
| --- | --- |
| `cmd/liteagent/main.go` | Process entry |
| `internal/app/service.go` | Flags, listener, data lock, startup/shutdown |
| `internal/app/lifecycle.go`, `mode_*.go`, `process_*.go` | Desktop relaunch checks, Quit endpoint, build mode and child console behavior |
| `internal/app/server.go` | Routing, public state, run launch/cancellation, chat deletion |
| `internal/app/agent.go` | Context and model/tool loop |
| `internal/app/provider.go`, `responses.go` | Model protocols |
| `internal/app/filesystem.go`, `desktop_*.go` | File tools and Desktop discovery |
| `internal/app/office.go`, `office_sheet.go` | Bounded OOXML reading and targeted document/spreadsheet edits |
| `internal/app/browser.go`, `driver.go` | WebDriver and driver installation |
| `internal/app/scheduler.go`, `schedules_api.go` | Jobs and durable occurrence claims |
| `internal/app/skill_packages.go`, `skill_api.go`, `skill_tools.go` | Package parsing, revision storage, import/export and paginated resource tools |
| `internal/app/store.go` | Serialized state mutations and atomic persistence |
| `internal/app/commands.go`, `chat_commands.go`, `cli.go` | Commands and terminal client |
| `internal/app/connections.go`, `settings.go`, `mcp.go` | Connections, generation settings, MCP |
| `internal/app/notifications.go` | Completed events for browser alerts |
| `web/` | Embedded chat, settings and notifications |
| `extensions/vscode-bridge/` | Optional local HTTP bridge into VS Code's public Language Model API |

Tests live beside implementation. The `web` package embeds only UI files, excluding runtime data and documentation screenshots.

## Execution

`runMu` serializes active-run transitions, queue mutations and steering delivery. Skill preloading uses explicit IDs only; keyword ranking is confined to the requested `skills_search` tool. The system prompt and skill tool descriptions require user intent before discovery/use. A run persists its chat/record and captures configuration before starting the worker. The worker saves events and final status, finishes any linked schedule and clears active state. Cancellation stops requests and closes tools. Successful calls and failures have independent budgets (30 and 10 by default). Exhausting either gives one tool-free final model request; pending batch calls receive skipped results to preserve protocol pairing. Ambiguous browser action or MCP outcomes stop the reply for verification.

Pending messages are persisted separately from runs. A queued message is claimed in the same `Store.Update` transaction that creates its run, preserving the submission ID. Only one worker runs; queued work starts after the previous worker’s tool cleanup. The scheduler also checks ready queued work before scheduled agent jobs. Pending work pauses on Stop, unsuccessful replies and restart. Terminal queue records retain submission IDs for deduplication and are removed with the conversation.

Steering targets an explicit active run in the same chat. The worker consumes pending instructions and records their user events atomically at model/tool boundaries. Remaining tool calls receive skipped results before the new user instruction, preserving provider protocol pairing. Accepting the final model response seals the run under `runMu`, so late steering stays queued. In-flight tools finish normally; steering does not retry external actions.

Deleting another chat leaves the active run alone. Deleting the active chat marks it pending, cancels and waits on its completion channel without holding `runMu`. The chat, runs and linked schedules are then removed in one store update. An interrupted delete request keeps the conversation for a later retry.

Filesystem operations use a separate lock. Office tools share the same `os.Root` and replacement/hash path as text tools. Bounded ZIP packages are interpreted through their relationships; changed XML is patched by byte range and untouched package parts are copied without reserialization. Worksheet edits invalidate the calculation chain and request recalculation in the spreadsheet application. Store updates do not take that lock. Avoid waiting for a worker while holding any lock it needs.

Cross-turn context combines bounded user/reply text with deterministic summaries derived from saved tool/observation/error events. These include run/event references and distinguish an error or missing result from confirmed execution. `conversation_history` provides paginated lookup of saved prompts, replies and action evidence, including work recorded before a failed final answer. The lookup is scoped to the current chat and reset boundary and excludes thinking events. Clipped text carries the saved run or event reference.

An interactive run captures approved memory notes at launch. Notes are stored locally, shown as background context, and managed through `/memory`. A model can propose a note during an interactive run. Approval updates the note and records the command in one store transaction. Scheduled jobs receive their explicit task and procedure context. Deleting a chat removes its pending proposals.

Within a run, the initial compaction pass keeps the newest three tool results and makes head/tail excerpts of large older outputs with saved-event references. The request uses a copy of the messages. Stored event text is bounded to 18,000 characters. History retrieval is bounded and cancellation-aware.

Each model request starts with the configured recent-turn window and the existing byte ceiling. LiteAgent uses available model metadata to estimate an input budget, including an output reserve for shared context windows. The request projection drops complete older exchanges first, then shortens tool observations as needed. It retains the active request, steering, tool pairing and saved history. Older providers without capacity metadata use the baseline window. This projection requires no additional inference and persists the last request's context metrics on its run.

`usage.go` captures numeric response fields through a request-local context value. Requests, elapsed model time, totals, coverage and last-request counts are persisted on each run with rollback on save failure. The VS Code adapter reads explicitly marked tokenizer estimates and tracks their coverage separately from provider-reported tokens. Missing values remain absent. Failed completions can record usage without retaining partial tool calls. The read-only `conversation_usage` tool returns saved per-reply and conversation metrics on request.

`GET /api/status?chat_id=ID` builds a read-only report from a consistent state/execution snapshot, then releases `runMu` before formatting. It performs no model discovery, inference or browser requests. The web panel and `/status` command share this report. Token totals, queue counts and reply details are scoped to the selected chat. Endpoint userinfo/query/fragment and saved secrets are excluded. Last-request context provenance comes from the worker's projection.

## Persistence and schedules

`Store.Update` serializes mutations and writes a complete replacement state file. Failed mutation/save restores prior in-memory state. Startup marks unfinished runs interrupted and pauses affected jobs. An OS file lock prevents two services from using the same data directory.

The scheduler checks every five seconds. An occurrence and its run are claimed in one transaction. Agent jobs wait while another operation is active and reminders can be recorded immediately. Missed occurrences run once on return. Failed or interrupted jobs pause for review.

A multi-step procedure owns one execution slot from the first step through cleanup. LiteAgent resolves skill revisions and model configurations at launch and records each step's status and result. Each step uses the existing model and tool loop with its task and skill. It receives up to 4,000 characters from the preceding step as reference data. The run timeout applies to the whole procedure and action budgets apply to each step. A failed or stopped step ends the sequence.

### Supporting concurrent chats

The single active slot currently owns the run ID, cancellation and steering for the whole workspace. To add concurrency, replace it with an active-run registry under `runMu` and enforce one live run per chat. A global worker cap controls admission. Start by validating a two-slot configuration with the same pool able to admit more. Stop, Steer, delete, timeouts and queue transitions need to target a specific run. The scheduler can claim an available slot for an entire procedure.

Store transactions and filesystem hash checks can serve multiple workers. MCP clients already have a per-run lifecycle. Chrome shares a profile, tabs and observation IDs. Hold an exclusive, cancellable browser lease from first browser use through each run's cleanup to prevent one chat from invalidating another's page state. Separate browser profiles can support parallel browser operations later.

Capture the connection, model and generation settings per run. With Ollama, `OLLAMA_NUM_PARALLEL` controls how many requests a model can process at once. Loading several distinct models depends on `OLLAMA_MAX_LOADED_MODELS` and available RAM or VRAM. Cloud and VS Code models can share rate limits even when their model IDs differ. [Ollama concurrency](https://docs.ollama.com/faq#how-does-ollama-handle-concurrent-requests) · [OpenAI limits](https://developers.openai.com/api/docs/guides/rate-limits) · [VS Code language models](https://code.visualstudio.com/api/extension-guides/ai/language-model#rate-limiting)

Verify that two synthetic model requests can remain in flight together and that a third waits at capacity. Test FIFO ordering within a chat, scoped cancellation and deletion, restart recovery, and Chrome lease handoff when a worker times out.

## Interface

The chat renders assistant and command text through `web/markdown.js`. It creates a fixed set of DOM elements and appends reply text through text nodes. Only validated absolute HTTP(S) links become anchors. Code and unsupported HTML remain literal. The renderer bounds nesting and switches very large replies to plain text.

The UI polls state and ignores stale responses using a revision counter. The composer opens a compact model/reasoning panel. `GET /api/reasoning` discovers controls for the selected model without holding `runMu`; a bounded in-memory cache is scoped to provider, endpoint, model and credential. State polling never performs network discovery. Unknown capabilities expose only Auto in the picker. Visible reasoning is stored as `thinking` events and rendered in a separate collapsible timeline; opaque provider blocks remain confined to the current tool loop. The browser-local Show thinking preference only changes rendering; it does not control model reasoning effort or alter context. Saved credentials never enter public state. Notification preferences and delivery markers are browser-local; desktop alerts require permission and audio requires a page interaction.

`web/setup.js` renders Ollama setup and handles Quit. Installed Ollama models refresh while idle; the UI distinguishes an unreachable server, an empty list and a missing saved model. Discovery lists names without downloading weights or invoking inference. The Windows desktop build reuses a matching running instance, logs diagnostics locally and exits through the same cancellation/cleanup path as the console build.

See [Filesystem](FILESYSTEM.md) and [Data](DATA.md) for boundaries and limits.

The `vscode` provider uses the same tool-call wire format as OpenAI Chat, with a separate local endpoint and token. Its optional extension owns model discovery and request translation. VS Code model access remains under the provider's consent/quota controls. Tool execution remains in LiteAgent; no VS Code agent session or other chat history is intercepted. See [VS Code bridge](VSCODE.md).

## Skill packages

`Store.skillsMu` serializes package mutations. Imports validate bounded UTF-8 YAML, portable paths and a manifest before writing a private staging directory under `skills/<hash-of-id>/`. Files are published as an immutable content-addressed revision, then `Store.Update` atomically commits the metadata. Persistence failure removes a newly published revision and rolls back state. Edits require the current revision and, for individual resources, the prior file hash. Reads use `os.Root`, reject links and verify the stored content hash. GitHub imports use a pinned commit and never fetch unrelated repository blobs.

Each worker captures the skill catalog at launch, independently of later edits, disable operations or deletion. New calls use those captured revisions; metadata mutations become visible on the next reply. Startup prunes obsolete revisions and removed packages before workers start. Legacy plain-text procedures migrate under the same IDs. Disabling holds `runMu` and `skillsMu`, then pauses linked schedules in the same state transaction. Schedule creation/resume rejects unavailable skills.

Skill discovery returns bounded metadata; selected instructions are bounded and explicitly mark truncation. `skills_files` and `skills_read` page through resources; `skills_copy_resource` uses the existing filesystem lock, cancellation, home root and prior-hash guard to copy binary templates to work files. Scripts and foreign command dispatch are stored but never executed. Global agent profiles are separate from imported `AGENTS.md`/`SOUL.md` resources. `web/skills.js` provides the library without a frontend build step.
