# Changelog

Record user-visible work under **Unreleased**, grouped as Added, Changed, Fixed or Removed. At release, move entries into a dated version and align `internal/app/version.go`, the README and user guide.

## Unreleased

### Added

- Procedures can run an ordered chain of saved skills and custom instructions on demand or on a schedule. Each step can select a saved connection or model. The chat records step progress and results.

- Reviewed local memory for preferences and lessons across chats. Use `/memory` to save, review, approve or forget notes for future replies.
- VS Code bridge 0.1.2 records tokenizer-based input and output estimates per reply and conversation, with coverage in `/status` and access through the agent.

- Agent Skills packages with YAML `SKILL.md`, preserved OpenClaw/Hermes metadata, companion resources and explicit compatibility notes. Import one package from ZIP, a selected folder or a public GitHub repository; export it as a ZIP.
- Skills library with file inspection, paginated previews, guarded text editing, package updates, disable/enable and **Use**. `/skill NAME [TASK]` selects a package explicitly; resources load on request, and binary templates can be copied to working files. Scripts and dependency installers remain unsupported.
- Automatic migration of saved procedures while preserving IDs and schedule links; immutable package revisions keep active work consistent during updates. Disabling a skill pauses its schedules.

- Detailed `/status` shared by the web panel and terminal: runtime/build, local/UTC time, uptime, connection/authentication type, session usage, context/cache, execution, queue and limits. No inference calls or saved credentials are used in the report.
- Persisted per-run model request counts, elapsed time and provider-reported token/cache metrics. Missing values and older unmeasured replies are identified explicitly; incomplete responses can retain usage without executing partial calls.

- Recorded action summaries in subsequent turns and a paginated `conversation_history` tool for retrieving earlier saved results within the same chat/reset boundary. Actions performed before a failed final response remain available.
- Browser-local Show thinking setting, with collapsed panels containing only model-provided notes and an explanation of how thinking differs from action evidence.

- Native reading and targeted editing of existing Excel `.xlsx`, Word `.docx` and PowerPoint `.pptx` files within the home directory. Includes paginated sections/text, Word and slide table text, worksheet values/formulas, format preservation and SHA-256 conflict checks. No Office or Python runtime is required.
- Office package bounds, atomic batch cell updates, protected/signed document edit checks, and synthetic compatibility tests with independent readers and optional LibreOffice rendering.

- Persistent follow-up queue above the composer: send while the agent works, edit or remove pending messages, and use Steer to apply a follow-up to the current reply at the next safe boundary.
- Queued messages run in order after successful replies. Stop, failed replies and restarts pause pending work; Resume starts only messages that have not been executed.

- Collapsible Thinking history alongside actions, using model-returned reasoning and Responses summaries, with a truthful waiting state and preserved expansion while the chat updates.
- Model-specific reasoning discovery from Ollama thinking metadata, Claude capabilities and compatible model metadata; the selector shows only reported controls and explains when only Auto is available.

- Optional VS Code extension and a named VS Code provider in Settings, routing text and tool calls through models exposed by the public Language Model API. Includes local token authentication, explicit model authorization, discovery, context checks, cancellation and timeout handling.
- Local VSIX packaging, protocol tests, an isolated VS Code host test with a synthetic model, and setup documentation/screenshots. Generated extensions are excluded from Git.
- Windows desktop build without a console, startup error dialogs and a local diagnostic log; the console build remains available for development and terminal commands.
- Quit LiteAgent in the sidebar, with graceful server shutdown and cancellation of active work. Reopening the desktop executable connects to the existing instance when its data directory matches.
- Ollama setup guidance for unavailable servers, empty model lists and missing selected models, with a small-model download command and a link to API settings.
- Automatic refresh of installed Ollama models while idle; the main picker no longer presents a missing default model as ready.

### Fixed

- VS Code Bridge 0.1.4 continues a request when the model tokenizer is unavailable, accepts UTF-8 text data with a charset parameter and reports when model streams finish without a usable answer. The VS Code authorization test now checks for answer text.
- LiteAgent preserves available bridge token estimates on empty replies and shows the bridge's error message in chat. Per-reply counts and `/status` indicate missing input or output measurements.

- About opens the bundled third-party license texts offline. The repository and package notices list the components included in current builds.

- Recover complete saved prompts, steering instructions and replies through paginated history when automatic context trims them.
- Keep follow-ups that select a new skill queued for their own reply, where the selected procedure can load.
- Stop a reply when a browser action may have succeeded but its outcome cannot be verified. Ignore stale connection errors when a newer chat refresh has already started.

- Removed automatic skill injection based on overlapping words in chat. Skills preload only through explicit selection or scheduled skill runs; model instructions require a user request before skill discovery/use and avoid redundant reads.

- Earlier tool results retain head/tail excerpts and saved-event references during compaction instead of losing everything after 500 characters.
- Failed tool calls no longer consume the successful-action budget. Reaching a tool budget allows one final tool-free model summary, and skipped calls keep provider protocol pairing intact.

- VS Code Bridge 0.1.1 no longer rejects complete model responses because they include thinking, data or future response parts. Visible thinking text reaches LiteAgent, plain-text/Markdown data is decoded, and opaque metadata is omitted. Stream failures still discard all partial output and tool calls.

### Changed

- Rename the schedules workspace to Procedures and add the `/procedures` command. Existing schedules and cron commands remain compatible.

- Render common chat Markdown with native DOM elements in LiteAgent. Raw HTML stays as text and only absolute HTTP(S) links are clickable. Remove the embedded Marked and DOMPurify scripts.
- Fit the model request to context capacity when available. LiteAgent drops older exchanges first, then shortens tool observations with links to saved history. `/status` shows what was sent. VS Code bridge 0.1.3 reports its model's input limit.

- New configurations default to 30 successful actions per reply, plus a separate configurable ceiling of 10 failed calls. Settings exposes both limits; saved action limits are retained.
- Explained Recent turns in context (up to 12 exchanges by default, subject to the history-size budget), saved history retrieval and thinking visibility in Settings, `/context` and the guides.

- Switching models resets reasoning to Auto, preventing an effort or toggle from being carried to a model with different controls. `/reasoning` reports model capabilities instead of a generic provider list.

- Clarified source versus compiled-package startup, Go version requirements, Linux and Windows commands, and the absence of published binaries or a tracked `dist/` directory.
- Added Windows ZIP extraction and project-folder checks, troubleshooting for missing `go.mod`, and conditional startup after a successful build.
- Documented Ollama installation, model downloads, exact Hugging Face model IDs, and Windows desktop versus console builds. Windows packages include both executables.

## 0.3.0 — 2026-11-15

First documented repository snapshot. Earlier local development was not versioned in Git; the baseline summary below records the behavior included in this version.

### Added

- Source repository, concise README, user/developer guides, `AGENTS.md` and screenshots from isolated fixtures.
- Repository checks for runtime files, common credential patterns and broken local documentation links.
- `filesystem_stat` for metadata without reading content.
- Optional file-hash and directory-snapshot checks for paginated reads and listings.

### Changed

- Organized source into `cmd/liteagent`, `internal/app`, `web`, `scripts` and `docs`.
- Centralized the version used by the CLI, local API and MCP client.
- Directory listings sort folders first and names alphabetically, report metadata and limit scans to 10,000 entries.
- File operations serialize within the application so concurrent edits cannot both replace the same old content.
- Packages include documentation without copying runtime directories.

### Fixed

- Rejected updates no longer create missing parent folders or treat a missing content field as an empty file.
- Replacement writes preserve permission bits and recheck cancellation before publishing.
- A delayed Settings close event no longer clears a connection editor opened immediately afterward.

### Included from local development

- Browser and local text-file tools, persistent chats, saved skills and scheduled work.
- Ollama, OpenAI-compatible, Responses and Anthropic adapters; HTTP MCP servers.
- Named API connections, provider model discovery and credential-preserving edits.
- Configurable request timeout with a default of 900 seconds.
- Notification chimes, desktop permissions and Settings for all crons and reminders.
- Deleting other chats during a reply; cancelling and cleaning up before deleting the active chat and its schedules.
- Compact model/reasoning controls beside Send and Stop, without unavailable-profile labels.

### Validation

- Automated checks cover file scope, hash conflicts, pagination, cancellation, provider protocols, persistence and scheduling.
- Real Chrome exercises composer, settings, notifications and chat deletion with temporary state and fake providers.
- Linux and Windows AMD64 packages build. Windows runtime testing remains outstanding.
