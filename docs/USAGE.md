# LiteAgent user guide

[Back to the project README](../README.md)

A local AI chat with browser and local file tools, persistent skills and scheduled reminders. One small Go executable serves the chat and runs the agent. The application is independently implemented; no OpenClaw or Hermes code is included.

**Version 0.3.0.** The interface and commands are in English; the model is instructed to reply in the user's language. Browser automation is tested with real Chrome on Linux; provider protocols use mock servers in tests. The Windows executable is cross-compiled and still needs testing on Windows. Actual model reliability depends on the model and your tasks.

## Start chatting

Configure a remote model with an API key, or a local model through Ollama. Chrome is required only for browser automation. Go, Node and Python are not required to run an already compiled package.

**GitHub currently contains source code only.** Its **Code → Download ZIP** does not contain the compiled application, and no binary Release has been published. `dist/` is generated locally by the build script and excluded from Git. If you downloaded source, install **Go version 1.25 or newer** and follow the [source instructions in the README](../README.md#run-from-github-source). Go is the language/compiler used to turn the code into an executable.

On Windows, fully extract the source ZIP and open PowerShell in the folder containing `go.mod`, `cmd`, `internal` and `web`. `Test-Path .\go.mod` must return `True`. If Go reports `go.mod file not found`, compilation has not produced `LiteAgent.exe`; fix the working directory first. The README includes an example that starts the executable only after a successful build.

The following instructions apply when you already have a compiled package:

**Windows:** extract `LiteAgent-windows-amd64.zip` and open `LiteAgent.exe`. The chat opens at `http://127.0.0.1:8787`. The production executable runs without a console window. Use **Quit LiteAgent** in the sidebar to stop the server, cancel active work and stop processing reminders until the next launch. Closing a browser tab leaves the server running; reopening the same executable/data folder brings back the running instance. Desktop notifications still require an open tab. Startup errors appear in a Windows dialog; diagnostics go to `liteagent.log` in the runtime data directory. `Start-LiteAgent.bat` uses a portable `data` folder next to the executable. Quit any instance using the default port before switching data folders, or use another `--port`.

When building from source, use `go build -tags desktop -ldflags "-H=windowsgui" -o LiteAgent.exe ./cmd/liteagent` for this behavior. `go run ./cmd/liteagent serve` and ordinary Go builds retain a console for development. The packaged `LiteAgent-console.exe` provides terminal commands and console diagnostics.

**Linux:** extract `LiteAgent-linux-amd64.zip`, open a terminal in that folder and run `./liteagent`. If extraction did not preserve executable permissions, run `chmod +x liteagent` first. Keep that terminal open; Ctrl+C or **Quit LiteAgent** stops the server.

Open **Settings → Models & API keys** to save and activate an Ollama, OpenAI-compatible or Anthropic connection. Each profile keeps its own endpoint, model and optional key. In the terminal, `/onboard` still guides you through setup. The web `/onboard` opens the connection settings. The **model and reasoning selector beside Send** opens a compact panel to change either setting. **Refresh models** updates the list and rereads the selected model’s reasoning controls. Switching models resets reasoning to Auto. The selection is saved and applies to all chats; finish or stop an active reply before switching. `/models` and `/model MODEL_ID` remain available in the web chat and CLI, including for providers that do not list models.

When adding or editing a connection, the **Model** dropdown loads IDs directly from the provider before you save. Enter the base URL and, for OpenAI or Claude, your API key; use **Fetch models** to refresh the list. Existing connections can reuse their saved key for discovery without exposing it to the browser. Previously used models appear separately as a fallback. Choose **Enter model ID manually** for an endpoint that does not list models. Discovery does not save or activate a connection, and changing the endpoint cancels an outstanding lookup. A listed model is not a guarantee of chat or tool support; choose a text model that supports your selected API.

The selector describes the known local Qwen profiles in English: 0.6B prioritizes speed for basic chat, 4B balances speed and capability for everyday tasks, and 8B prioritizes capability with longer waits on CPU. **About this model** opens a detail popup with suggested uses, limitations and expected response time when a profile exists. Models without a profile show only their name. The description stays out of the conversation. These are qualitative guides, not timing guarantees. Friendly labels keep the original model IDs as option values and hover titles.

If another application uses port 8787:

```text
LiteAgent.exe serve --port 8797
```

On Linux, substitute `./liteagent` for `LiteAgent.exe` in the examples. Use `serve --no-open` to start without opening the web chat. For a machine without a desktop, send `/config headless true` before using browser tools.

## Workspace controls

**Commands** opens a searchable glass palette, also available with **Ctrl/Cmd+K**. Typing `/` in the composer shows matching commands. Use arrows and Tab to complete them. In the web UI, `/help`, `/status`, `/config`, `/skills`, `/models` and `/procedures` open their corresponding panels. Commands with arguments and terminal commands use the shared backend.

**Settings** contains six sections:

- **Chat & runs:** temperature, output token limit, Ollama context size, history window, request/run timeouts, separate successful-action/failure limits, thinking visibility and custom instructions.
- **Models & API keys:** named provider profiles; add, edit, fetch and select available models, test discovery, activate and remove connections. API keys are never returned to the browser. An empty key preserves the existing credential only for the same provider and endpoint; a checkbox explicitly removes it. Pasting a new key clears that checkbox. Changing endpoints never carries a saved key to the new address. Editing the active profile updates the current connection.
- **Notifications:** enable desktop alerts, mute or enable the chime, choose whether to be notified about replies while away, and test delivery. Preferences are saved in this browser.
- **Procedures** lets you create and edit multi-step workflows, inspect timing and results, and run or schedule work. Reminders and existing scheduled tasks are also listed here. The sidebar **Procedures** button opens this section.
- **Skills** lets you import, inspect, edit, update, export, disable and use skill packages. Remove references to a skill from Procedures before deleting it.
- **MCP servers:** save Streamable HTTP endpoints with optional bearer tokens; discover tools, enable/disable, edit or remove servers.

While a reply is running, **Enter** or the send button adds a follow-up to the **message queue** above the composer. Stop remains available. Ready messages run one at a time, in submission order, after the current reply completes successfully. Each queued message becomes a separate reply with that conversation’s history and the model configuration saved when its execution starts. Queues belong to their conversations; work in another chat does not expose its pending message text here.

Use **Steer** on a queued message to apply it to the current reply in the same conversation. The message shows **Steering…** until the current model request or tool finishes. LiteAgent then sends the new text as a user instruction to the model. It discards any unexecuted plan from the earlier model response or skips the remaining calls in a tool batch. A tool already in progress is allowed to finish. Applied instructions appear as **Steered** messages in chat and remain part of later conversation context. A follow-up that selects a skill the current reply did not load stays queued for its own reply.

The queue supports **edit** and **remove** before execution. **Stop**, an unsuccessful reply, or restarting LiteAgent pauses pending messages. Use **Resume** on a paused message when ready; failed or interrupted actions are never replayed automatically. Deleting a conversation removes its queued messages as well. The queue survives page reloads and accepts up to 20 pending messages across conversations, with the normal 12,000-byte message limit. Steering within one reply is limited to 24,000 bytes. Slash commands continue to run directly rather than entering the queue. See the [desktop queue](screenshots/queue.png) and [mobile queue](screenshots/queue-mobile.png).

The **Reasoning** selector applies globally to subsequent replies and scheduled executions. It lists only controls reported for the selected model by its API. Ollama supplies `thinking.values` and `thinking.default` through `/api/show`; these can be on/off controls or model-defined effort names. Claude model metadata supplies supported thinking types and effort levels; LiteAgent offers effort controls when adaptive thinking is supported. Compatible model endpoints can advertise `supported_reasoning_efforts`. The standard OpenAI model endpoint and older servers may not report these capabilities: the picker then offers **Auto**, with an explanation, instead of guessing levels from the provider or model name. VS Code uses model defaults. Temperature stays unset unless explicitly chosen.

Auto sends no effort override. `/reasoning` refreshes the current model’s metadata; **Refresh models** does the same in the picker. An existing manual override that cannot be confirmed is marked **saved · unverified** and can be reset to Auto. Advanced users can still set protocol-compatible overrides with `/reasoning MODE` when metadata is absent; support is then the server’s responsibility. When capabilities have been discovered, unsupported choices are rejected. Model discovery makes no inference calls and does not block Stop.

The collapsible **Show thinking** panel uses the same timeline style as actions, with a timestamp for each model response. It contains only text supplied by the model: Ollama `thinking`, compatible `reasoning_content`/`reasoning`, Claude visible thinking, or OpenAI Responses reasoning summaries. Responses summaries are requested for known summary-capable model families (GPT-5/6, o3 and o4-mini); other compatible models may return summaries directly. Signatures, redacted blocks and encrypted reasoning remain internal to the current tool loop. Visible notes are saved with local chat history and are separate from the final answer and Copy button. If the API returns no reasoning, no completed Thinking panel is invented. While waiting, the panel shows an explicit waiting status; text appears when each model request completes, without token streaming. Panels start collapsed and stay open during chat updates after expansion. **Settings → Chat & runs → Show thinking panels** hides or shows them immediately; this preference is saved only in this browser and does not change the model request. These notes explain the model’s approach; the action log records what actually executed. Visible thinking is not inserted into the next turn’s action summary; provider-required reasoning fields stay intact within the active tool loop. See the [fixture screenshot](screenshots/thinking.png).

Numeric generation settings accept zero as the built-in/provider default: output tokens (provider default; Claude 4096), Ollama context (16384), history (12 turns), and run timeout (1800 seconds). Request timeout defaults to **900 seconds (15 minutes)** and can be changed in **Settings → Chat & runs → Request timeout**, from 10 to 86400 seconds. It limits each model request; the separate run timeout limits the entire reply and its actions. Request timeout and successful action limit require explicit values. Model and run configuration is global; running jobs keep their starting configuration. Display preferences are browser-local.

**Successful action limit** defaults to **30** per reply (1–50). A call counts when its tool returns without an error; a failed call does not use this budget. **Tool failure limit** is a separate ceiling, default **10** (1–50; zero through the API or `/config` restores the default), preventing endless error loops. The reply stops immediately when a browser or remote tool action may have run and its outcome is unknown. On reaching either budget, the model gets one final request without tools to report results and unfinished work. Existing saved action limits are retained; change an older value of 20 in Settings or with `/config max_steps 30`. See [run settings](screenshots/run-settings.png).

**Recent turns in context** is the maximum number of earlier exchanges automatically considered for your next message, default **12**. One turn is your request plus its reply and recorded action summary. The history-size ceiling is 16,000 bytes. When the model's input capacity is known, LiteAgent estimates the full request size, including tool definitions, and removes older exchanges first. It can shorten tool observations while keeping references to their saved text. The current request and steering instructions stay in context. Older exchanges remain available through history lookup. Use `/context` for the candidate history and `/status` for what the latest request sent. `/reset` starts a new context boundary.

## Detailed status

`/status` opens a live panel in the web UI and returns the same report in terminal chat. It does not call the model or check provider connectivity. The panel refreshes while open and shows application version/build, local and UTC clocks, application uptime, platform, selected model/connection, sanitized endpoint, authentication type, reasoning, chat age/ID, actions, pending messages, limits, skills and automation counts. See [desktop status](screenshots/status.png) and [mobile status](screenshots/status-mobile.png).

Token totals cover measured model requests in the selected chat, including repeated input across tool steps. **Usage coverage** shows how many requests supplied metrics. Older replies have no retroactive measurements. Input/output counts are read from Ollama, Chat Completions-compatible APIs, Responses and Claude when present. Claude input includes uncached tokens plus cache reads/writes. Failed or output-limited model requests retain any reported usage, without executing partial tool calls. Counts survive restarts.

The VS Code bridge displays separate tokenizer estimates below each reply and in `/status`. If the bridge returns a partial estimate, the reply shows the known count and `/status` gives separate input and output coverage. Ask the agent “How many tokens did the previous reply and this chat use?” to query the saved totals. VS Code's public API provides no billing or subscription quota figures. See [VS Code token usage](VSCODE.md#token-usage).

**Last request input** shows input tokens from the provider or bridge. **Last request context** shows how many earlier turns and bytes LiteAgent sent, its estimate for the full request, and the input budget when known. **Automatic history** shows the recent exchanges eligible for the next turn. Cache hits refer to the latest request. Older replies can lack the context measurements. Uptime measures the LiteAgent process.

## Memory across chats

Use `/memory add Prefer dates in YYYY-MM-DD format` to save a short note, or tell the agent what to remember. Review its proposals with `/memory pending`, then use `/memory approve ID` or `/memory reject ID`. Use `/memory list` to find approved notes and `/memory forget ID` to remove one from future context. If you review a note in chat, that review can remain in the saved conversation.

Approved notes are included in future interactive chats, including after `/reset`. Scheduled runs use their own configured task and skill. Keep secrets out of memory because notes become part of the request to your chosen model. Use [skill packages](#skill-packages) for reusable procedures.

## Terminal chat

```text
LiteAgent-console.exe chat
LiteAgent-console.exe chat --port 8797
LiteAgent-console.exe chat --chat CONVERSATION_ID
LiteAgent-console.exe chat --data data
```

On Linux, use `./liteagent` in these terminal examples. The CLI connects to LiteAgent on the chosen port, or starts its own local server if none is running. It shares conversations, settings, skills and schedules with the web chat. Use `/chats` and `/resume ID` to continue a conversation, and `/exit` to leave the CLI. Reminders appear while the CLI is open.

When the CLI starts its own server, exiting also stops that server. When it connects to an existing server, exiting leaves the server running. `--data PATH` chooses storage when starting a new server; an existing server keeps its own storage.

To send one message to an already running server:

```text
LiteAgent-console.exe run "Open https://example.com and tell me the heading"
```

## Commands

Commands work without a model, except `/models`, which contacts the configured provider.

| Command | Purpose |
| --- | --- |
| `/onboard` | Connect a model through a guided conversation |
| `/cancel` | Leave setup without saving unfinished changes |
| `/config` | Show settings and the supported configuration commands |
| `/config SETTING VALUE` | Change a setting; e.g. `/config timezone America/Mexico_City` |
| `/status` | Runtime, connection, session usage, context/cache, execution, queue and limits |
| `/memory` | Manage saved preferences and learning proposals between conversations |
| `/models` | List models available from the provider |
| `/model MODEL_ID` | Switch the configured model |
| `/skills` | Open the library / list installed skills |
| `/skill NAME [TASK]` | Explicitly use a skill by its slug or ID, with optional task details |
| `/procedures` | Open Procedures or list saved workflows and reminders in terminal chat |
| `/procedures run ID` | Start a saved procedure |
| `/notifications` | Open sound and desktop notification settings in the web chat |
| `/stop` | Cancel the current reply and browser operation |
| `/new` | Start a fresh conversation |
| `/reset` or `/clear` | Reset this chat’s model context while keeping its history and schedules |
| `/reasoning MODE` | Set reasoning; omit MODE to discover model controls |
| `/context` | Show context turns and byte size |
| `/rename TITLE` | Rename the current conversation |
| `/retry confirm` | Repeat the last user request; browser actions may repeat |
| `/crons` | List all scheduled jobs |
| `/cron` | Show cron management commands |
| `/chats` | List conversations and their IDs |
| `/resume ID` | Return to a conversation |
| `/help` | Show command help and examples |

Settings include `provider`, `url`, `model`, `key`, `timezone`, `headless`, `max_steps`, `max_tool_failures`, `timeout`, `thinking`, `browser_path`, `driver_path`, `reasoning`, `temperature`, `max_tokens`, `context_tokens`, `history_turns`, `run_timeout` and `system_prompt`. Set temperature to `auto`, and custom instructions with `/config system_prompt TEXT` (or `clear`). For Ollama models, `/config thinking false` disables extended reasoning when supported, `/config thinking true` enables it, and `/config thinking auto` restores the model default. `/config key clear` removes a saved key. Changing provider or URL clears the old key. Set browser or driver paths to `auto` to restore detection.

Keys entered during onboarding or through `/config key` are hidden from conversation history and model context. The CLI does not create a shell history file, but terminal input itself can be visible. Setup is complete after settings are saved; `/models` checks model discovery, and a normal message checks inference.

Local models on CPU may take several minutes to process the first message, especially with tools or a long conversation. New installations allow up to 900 seconds per model request; existing settings are preserved. Adjust this in **Settings → Chat & runs → Request timeout** or with `/config timeout 900`. For longer tasks, also increase **Run timeout**, which caps the entire execution. `/config` shows the current timeout. Listing models successfully does not verify inference speed. The agent keeps its system prompt stable so the model can reuse cached instructions and tool definitions across turns.

## Providers

| Provider in `/onboard` | Default URL | Requirements |
| --- | --- | --- |
| `ollama` | `http://127.0.0.1:11434` | Running Ollama and a downloaded model supporting tool calls |
| `openai` | `https://api.openai.com/v1` | OpenAI or compatible Chat Completions API and a model supporting tools |
| `openai-responses` | `https://api.openai.com/v1` | OpenAI API key and a Responses-compatible model (including supported Codex models) |
| `anthropic` | `https://api.anthropic.com` | Anthropic API key and model ID |
| `vscode` | `http://127.0.0.1:8788/v1` | Running LiteAgent VS Code bridge, its local token and an exposed model |

### First local model

[Install Ollama](https://ollama.com/download), then open the Ollama application. If no server is running, start `ollama serve` in another terminal and keep it open. Download a small initial model from PowerShell or a terminal:

```bash
ollama pull qwen3:0.6b
ollama list
```

LiteAgent queries Ollama's [installed model list](https://docs.ollama.com/api/tags) on connection and roughly every 15 seconds while idle with the model menu closed. **Check again** on the setup card or **Refresh models** in the picker refreshes it immediately. It does not download or load every listed model into memory. Select an installed entry beside Send; Ollama loads the selected model when a request needs it.

If Ollama is unavailable, the chat shows installation/startup instructions and the configured address. If its list is empty, it shows the download command. If the saved model is absent, choose an installed model. The main Ollama picker only offers installed entries, and ordinary messages stay disabled until the selected model is listed. Slash commands and API connection settings remain available. Discovery proves installation, not successful inference: a model can still fail if memory is insufficient or the requested features are unsupported.

[Qwen3 0.6B](https://ollama.com/library/qwen3:0.6b) is a small option for basic chat, with limited reliability on complex tool tasks. For the larger Qwen3 8B GGUF model, the [official model card](https://huggingface.co/Qwen/Qwen3-8B-GGUF) provides:

```bash
ollama run hf.co/Qwen/Qwen3-8B-GGUF:Q4_K_M
```

After downloading, this command opens an interactive Ollama chat. Enter `/bye` to leave it. Keep the Ollama application/server running and choose **`hf.co/Qwen/Qwen3-8B-GGUF:Q4_K_M`** in LiteAgent; `qwen3:8b` is a separate ID and requires its own download. You can use `ollama pull` with either ID when you only want to download it. See the [Ollama CLI reference](https://docs.ollama.com/cli).

If the Ollama app is already running, do not launch a second server. LiteAgent does not install Ollama or bundle model weights. Downloads require internet access. The adapter defaults to a 16K context and preserves the model’s sampling defaults unless you override temperature; memory requirements and tool reliability vary by model and hardware.

### VS Code model bridge

Select **VS Code · model bridge** in connection Settings to route requests through models exposed by VS Code's public Language Model API. Install and start the optional extension, copy its bridge token into LiteAgent, then fetch and select a model. Keep VS Code open. If needed, authorize the model using **LiteAgent: Authorize and Test a Model** in VS Code. See [installation and troubleshooting](VSCODE.md).

The bridge token authenticates a local connection. The selected provider's account access and usage limits still apply. The bridge does not import subscription credentials or read other chat panels. It supports text and tool calls, uses default reasoning/sampling/output settings, and sends system instructions as initial user content because the public consumer API exposes only user/assistant roles. LiteAgent continues to execute its own tools.

### Remote providers

Choose **OpenAI Chat** for Chat Completions-compatible servers, or **OpenAI Responses / Codex models** for models served through the Responses API. Claude uses Anthropic Messages. Responses requests use `store: false` and retain encrypted reasoning items internally across tool calls. Model availability depends on API access. LiteAgent does not reuse Codex, ChatGPT or Claude Code subscription/login sessions; configure API credentials separately.

## Everything else is a conversation

Examples after connecting a model:

- “What skills do you have?”
- “Do you have superticket installed?”
- “Open the browser so I can sign in.”
- “Open https://example.com and tell me the heading.”
- “Create a folder on my Desktop and save this page as index.html.”
- “Read ~/Desktop/my-page/index.html and change its heading.”
- “Remember this procedure as superticket: open [URL], find the ticket summary, read the total and verify the date.”
- “Install this skill from [direct Markdown URL].”
- “Remind me every day at 2 PM to review the tickets.”
- “Run superticket every day at 2 PM.”
- “Pause the superticket schedule.”

The model receives tools for these operations. Successful tool calls create real saved skills and schedules; the action log is expandable inside the assistant's message. Direct Markdown URLs remain available through chat for importing instructions without companion files.

## Skill packages

Open **Settings → Skills → Import** and choose a ZIP, folder or public GitHub repository. A package contains `SKILL.md` with YAML frontmatter (`name` and `description`) followed by instructions. Companion files can live in `references/`, `assets/`, `scripts/`, `templates/` or other relative folders:

```text
report-check/
  SKILL.md
  references/checklist.md
  assets/template.xlsx
  scripts/check.py
```

This is compatible with the shared [Agent Skills format](https://agentskills.io/specification) used by [OpenClaw](https://docs.openclaw.ai/tools/skills) and [Hermes](https://hermes-agent.nousresearch.com/docs/user-guide/features/skills). It is format compatibility, not a guarantee that another agent's tools or runtime are available. Original frontmatter, unknown metadata, licenses and resource bytes survive import/export. **Format valid** means the document was parsed; **Needs adaptation** identifies scripts, declared tools, dependencies or platform requirements that need review. Dependencies are reported from metadata, not installed or tested automatically. `AGENTS.md` and `SOUL.md` inside a package are ordinary resources; importing them does not change LiteAgent's global behavior.

Use **Files** to inspect resources without running the agent. Text previews have pages; **Edit file** loads the complete text for files up to 64 KiB and saves with revision/hash checks. **Edit** changes the procedure's name, description and body while retaining unknown frontmatter and companion files. For larger procedure bodies, use **Files → SKILL.md**. **Update** replaces the whole package from a selected source, retaining its ID and schedule links. **Export ZIP** includes the current `SKILL.md` and all companion files. [Desktop library](screenshots/skills-library-desktop.png), [mobile library](screenshots/skills-library-mobile.png) and [resource editor](screenshots/skills-resource-desktop.png) show synthetic examples.

For GitHub, provide a public repository URL, optionally a branch/tag/commit and a skill folder. Repository, `/tree/ref/folder` and `/blob/ref/folder/SKILL.md` URLs are accepted. When a branch contains slashes, use the repository URL and enter the branch and folder separately. Imports resolve to a commit SHA and download that revision; updates happen only when you choose **Update**. Private repositories and credential-bearing URLs are unsupported. Export or select the local folder instead. If an archive/repository contains several skills, choose one using **Skill folder inside the source** (`.` selects the source root). ZIP wrapper directories are removed automatically when there is only one skill.

Packages allow 128 files, 16 MiB total, 8 MiB per resource and 64 KiB for `SKILL.md`. ZIP uploads allow 32 MiB compressed and 64 MiB expanded across the archive before selecting a package. Links, traversal paths, duplicate/case-colliding paths, Windows reserved names and YAML aliases are rejected. Imported scripts can be inspected and exported, but LiteAgent cannot execute them, install dependencies or dispatch OpenClaw commands. A skill requiring those capabilities needs adaptation. Binary templates can be copied into a working folder with `skills_copy_resource` and then opened by the existing file tools; replacing an existing working file requires its previous SHA-256.

Choose **Use** to prepare `/skill ID` in the composer, add your task details and send. `/skill report-check Review this month's report` also works with the package slug. Skills preload only through explicit selection or scheduled execution. Ordinary chat does not inject procedures by matching words. Ask “Use the monthly report skill” or “Find the reporting skill” when needed; the model is instructed to discover/read only on request. List/search tools return summaries, and companion contents are read separately as needed. A prior reply's skill selection does not carry into the next request automatically. Updates apply to subsequent replies; an active reply keeps its starting package revisions.

Legacy saved skills migrate automatically into packages with the same IDs, display names and schedule references. **Disable** excludes the skill from new selections and pauses scheduled workflows that use it. Use **Resume** to re-enable a schedule after the skill is available. Old revisions remain on disk until startup to support active work. Back up the whole data directory, including `skills/`, to preserve package files.

## Procedures and reminders

Open **Procedures** in the sidebar to build an ordered workflow. A step can run a saved skill, follow custom instructions, or use both. This sequence can prepare a report.

1. Select the **Review figures** skill and specify the reporting period.
2. Add an instructions-only step to summarize discrepancies.
3. Select another saved connection or model and the **Write report** skill. Add instructions such as “Use five bullets and identify open questions.”

The [desktop editor](screenshots/procedures-builder-desktop.png) and [mobile editor](screenshots/procedures-builder-mobile.png) show the same controls. Ask the agent to save an ordered procedure in chat, or build it directly in the editor.

A model or connection change applies to that step and the following steps until another override. LiteAgent captures connections and skill revisions at the start of the run. Each step receives an excerpt of the previous step's result as context. When a step uses another provider, that provider receives the excerpt. Open the procedure's chat to see progress, the model used and saved results. A procedure supports up to 12 steps and 12,000 bytes of custom instructions across all steps.

Choose **Run on demand** to use **Run now**, or configure **daily**, **one-time** or **five-field cron** execution with an IANA time zone. Procedures also lists reminders and existing single-skill and AI-task schedules. The server checks schedules every five seconds. Scheduled work waits for the current agent operation to finish and runs the oldest due job first. Reminders are saved as messages and can arrive while another operation is active. Check `/status` or set `/config timezone YOUR_ZONE` for the workspace default.

**LiteAgent and the computer must be running.** There is no Windows service, automatic startup, sleeping-PC wake-up, email or mobile push in this version. Keep the web chat open for browser notifications; the tab can stay in the background. In **Settings → Notifications**, click **Enable desktop alerts** and accept the browser permission prompt. **Test notification** checks the in-app card, desktop alert and sound. Audio requires an interaction with the page and can be muted independently. If permission is blocked or desktop alerts are unsupported, in-app cards still appear. Clicking an alert opens its conversation. Reminders and finished scheduled tasks notify across chats; ordinary reply alerts apply only while away and can be disabled. The first visit silently records historical alerts, subsequent polls do not replay delivered alerts, and browsers supporting Web Locks coordinate delivery across tabs.

Missed occurrences are handled once when the server resumes. An occurrence and its execution are committed atomically before any agent action. A failure or cancellation stops the remaining steps and records the results already saved. Failed, cancelled, timed-out and interrupted scheduled executions pause their job. **Run now** starts a new execution from the first step, so review completed actions before running a procedure again.

### Terminal examples

```text
/procedures
/procedures add {"title":"Review figures","kind":"procedure","repeat":"manual","steps":[{"task":"Check the totals"},{"task":"Summarize the results"}]}
/procedures run ID
/procedures history ID
/cron next 0 14 * * 1-5 America/Mexico_City
```

`/cron next` previews five occurrences. Cron fields are minute, hour, day of month, month and day of week. Cron accepts ranges, lists and steps with minute precision. Standard cron day-of-month/day-of-week matching applies. Daylight-saving transitions can skip a scheduled time or cause it to run twice. A one-time schedule at a nonexistent local time is rejected. A successful **Run now** leaves the next scheduled occurrence in place.

Deleting the conversation currently in use stops its run, waits for tool cleanup, then removes its history and linked procedures. The delete button shows progress while waiting. Files already saved and website actions remain in effect. Edit or delete procedures that reference a skill before removing that skill.

## Browser and memory

LiteAgent uses Selenium's W3C WebDriver protocol directly, without a Python or Selenium runtime. It downloads a matching ChromeDriver from Google's Chrome for Testing distribution on first use if needed. Chrome must already be installed; the browser keeps its normal sandbox.

Browser tools operate a real Chrome session: opening pages, typing, clicking and downloading are real actions. The model cannot execute arbitrary Python/Selenium scripts. To verify browser control, give it a concrete task on a test page and inspect the action log and the page result; a conversational description of its capabilities alone does not test them.

The dedicated browser profile preserves sign-in sessions. Ask to open the browser and sign in manually there. Tools support navigation, reading page text and controls, clicking, typing, selecting options, keyboard keys, scrolling, waits, tabs, iframes, JavaScript dialogs and checking downloaded filenames, sizes and completion. No arbitrary model-generated JavaScript is executed.

Local file tools are enabled for the current user's home directory, including its Desktop and Downloads folders. `filesystem_info` reports the operating system and actual Desktop location (XDG on Linux, Known Folders on Windows). `filesystem_list`, `filesystem_read`, `filesystem_mkdir`, `filesystem_write` and `filesystem_edit` perform real directory and text-file operations. Paths can be absolute, start with `~/`, or be relative to home. Operating-system permissions still apply; paths outside home and symbolic links escaping that directory are rejected. A Desktop redirected outside home is reported as outside the available scope.

Text files, including HTML, CSS, JavaScript and Markdown, can be up to 1 MiB and must use UTF-8. `filesystem_stat` inspects file metadata without reading content. Reads and directory listings support pagination and optional snapshot checks; listings sort directories first and names alphabetically, with a 10,000-entry scan limit. See [Filesystem behavior](FILESYSTEM.md). New files never silently replace an existing file. To change a file, the agent reads it and supplies its SHA-256; a changed file must be reread. Updates stage complete contents before replacing the destination. Targeted edits require exactly one matching fragment. Successful file operations appear in the action log, and the agent is instructed to read back saved files before reporting completion. These tools do not run scripts or delete files.

For existing Excel (`.xlsx`), Word (`.docx`) and PowerPoint (`.pptx`), the agent can use `filesystem_office_read` to discover sheets, document parts and slides, then read their cells or paragraphs. It can replace text in Word/PowerPoint paragraphs, including tables, and change Excel cell values or formulas with `filesystem_sheet_set`. Examples: “In Documents/Budget.xlsx, change Ventas!B2 to 25 and verify”, “Replace the project name in Documents/Proposal.docx”, or “Change the title on slide 2 of Documents/Deck.pptx”. Documents must be inside home and at most 32 MiB, with bounded expanded contents. These operations preserve untouched package parts and cell/run formatting; replacement text inherits the first matched run’s style. No Office installation, Python or extra plugin is needed.

Excel reads expose raw stored values and formulas; cached results may be stale. LiteAgent requests recalculation on the next spreadsheet application open, but does not calculate formulas itself. Dates stored as numbers include the workbook date system. It does not create Office documents, change their layout, inspect images/charts visually, edit fields/tracked changes, or support legacy `.xls/.doc/.ppt`, encrypted/macro-enabled documents or PDFs. Signed/protected documents are read-only. See [Office behavior and limits](FILESYSTEM.md#office-documents).

Conversations survive restarts. The recent history includes action summaries that distinguish recorded results, errors and requests whose outcome is unknown, including actions performed before a model response failed. Commands, reminders and scheduled runs are skipped when selecting conversational turns. Large tool observations can be condensed to excerpts with references to the saved events. The `conversation_history` tool can page through full saved prompts, steering instructions, replies and event text in this chat since its last `/reset`. Saved events are bounded to 18,000 characters. Thinking is excluded from this lookup. Check current pages and files before repeating changes, especially after errors or interruptions. Saved history remains until you delete its conversation. Storage usage grows with history, and the JSON store is intended for a small local workspace.

Current limits: Chrome 115+, one browser profile and one active agent operation, up to 120 visible controls and bounded page text per observation, a default 30-successful-action limit, a separate 10-failure limit and a configurable 30-minute reply deadline. Built-in tools provide no desktop application control, visual screenshot reasoning, deep shadow DOM support, CAPTCHA automation, file uploads, shell execution or PDF/legacy binary document parsing. Replies appear when the model responds; there is no token streaming yet. A completed reply means the model stopped, not independent proof that a website task succeeded.

## MCP over HTTP

MCP supports the Streamable HTTP transport: initialization, protocol negotiation, session IDs, paginated tool discovery, JSON/SSE replies and tool calls. Both local and remote endpoints are supported. Optional authentication uses a bearer token. Supported protocol versions are 2025-03-26, 2025-06-18 and 2025-11-25. Discovery runs at the start of each reply, and enabled tools also participate in scheduled automation. Test & tools only discovers tools; it does not invoke them.

Text and structured tool results are sent to the model and recorded in the action log. The tool list is capped at 64 external tools across enabled servers. Server request timeouts and Stop cancellation apply during discovery and execution. A missing response or tool error stops the run without retrying an action whose effect may be unknown. A failed enabled server reports an explicit error; disable it to continue without its tools. Sessions are closed after each run when the server supports termination.

This lightweight client does not launch stdio processes, implement the legacy HTTP+SSE transport, OAuth login, resources/prompts, sampling, elicitation or remote asynchronous tasks. Enabled MCP tools can perform real external actions according to their server implementation. Configure servers you intend the agent to use.

## Automation API

`GET /api/health` identifies the local app and its data directory for desktop relaunches. `POST /api/shutdown` requires the same local host/origin checks and `X-LiteAgent: 1` header as other writes; it acknowledges shutdown, then cancels active work and closes the service. The UI exposes this action as **Quit LiteAgent**.

The local API still requires `X-LiteAgent: 1` for writes. `POST /api/connections/models` discovers models for an unsaved provider/endpoint/key, optionally reusing a matching saved connection's key by ID. It does not modify settings. `POST /api/chat` accepts `queue_if_busy: true` to save a follow-up instead of rejecting a busy agent. It returns either a run or a queued-message record, both with `id`, `chat_id` and `status`. `GET /api/state` includes pending `queue` entries for the selected chat and `can_steer`. `POST /api/queue/ID` supports `steer` (with the expected active `run_id`), `edit` (with `message` and `expected_message`), `remove` and `resume`. An optional `request_id` on chat submissions provides deduplication across queueing, execution and steering; retrying the same payload with the same ID returns the recorded run, even after a restart. Reusing the ID for another payload is rejected. The web chat retains the ID after a failed transmission until the submission succeeds or changes.

`GET /api/schedules` and `POST /api/schedules` list and create procedures, reminders and other schedules. Use `kind: "procedure"` with a `steps` array containing `skill_id`, `task`, `connection_id` and `model` fields as needed. `POST /api/schedules/ID` supports pause, resume, run and delete actions. Edit a definition by sending `{"action":"update","schedule":{...}}`. The update keeps the existing ID, conversation and execution history. Creation accepts a `request_id` to deduplicate requests after a lost response.

## Storage

Default: `%AppData%\LiteAgent` on Windows, or the user's configuration directory followed by `/LiteAgent` on Linux. Use `--data PATH` for portable storage. The server takes an operating-system file lock so two instances cannot run against the same data directory.

```text
state.json          Settings, connection profiles, MCP servers, chats, skill metadata and schedules
skills/             Private package revisions, instructions and companion resources
browser-profile/    Agent browser cookies and sessions
downloads/          Downloaded files
drivers/            Cached ChromeDriver
chromedriver.log    Driver diagnostics
liteagent.log       Windows desktop server diagnostics
```

State uses atomic file replacement. On POSIX, the state file has `0600` permissions. Provider keys and MCP bearer tokens are stored locally without encryption; Windows user-profile permissions apply. The data directory is excluded from packages and should not be committed or shared.

The server binds to `127.0.0.1`, validates host/origin and requires an application header for writes. It is intended for one local user. With a remote provider, the conversation, selected skills, relevant browser content and text read through file tools are sent to that provider. Stopping a reply cannot undo website actions or file changes already performed.

## Build and verify

Go 1.25 or newer (for the scoped filesystem operations):

```bash
go test -race ./...
go vet ./...
LITEAGENT_BROWSER_TEST=1 go test ./internal/app -run 'TestBrowserIntegration|TestAgentBrowserE2E|TestWorkspaceUI' -v
./scripts/build.sh
```

Browser tests operate real headless Chrome against local fixtures and may download a matching driver. Tests also cover action recovery after provider failure and restart, bounded history retrieval and reset isolation, successful-action/failure budgets and final summaries, queued submission deduplication, safe steering between tool calls, queue pause/restart recovery, model-specific reasoning discovery, visible reasoning history, provider reasoning payloads, signed Claude thinking preservation, reset boundaries, duplicate submissions, credential redaction, profile activation, MCP JSON/SSE sessions and cancellation, cron/DST behavior, failure pausing, restart recovery and fair scheduling. `TestWorkspaceUI` exercises the settings, glass palette, model popup and management forms in real Chrome at desktop/mobile sizes. Mock model tests do not establish the reasoning quality of a real model.

The build script needs Bash and Python 3 for packaging. It generates Linux and Windows AMD64 executables, ZIPs and SHA256 checksums. Windows packages include both the desktop `LiteAgent.exe` and terminal `LiteAgent-console.exe`. Binary sizes exclude Chrome, ChromeDriver, local data and model weights.

## Code and dependencies

The Go application uses `github.com/robfig/cron/v3` for standard cron parsing and time-zone calculations. `agent.go` handles conversation and tools; `browser.go` and `driver.go` handle WebDriver; `provider.go` adapts model protocols; `commands.go` implements chat commands; `scheduler.go` handles saved procedures and schedules; `store.go` persists data; `server.go` serves the API and embedded chat; `cli.go` implements terminal chat.

The UI follows familiar chat conventions using Open WebUI's documented interface as a reference. LiteAgent renders common chat Markdown with its own code, including headings, tables, lists, quotes, emphasis, code and absolute HTTP(S) links. Raw HTML, image markup and unsupported link destinations display as text. Long replies can fall back to plain text to keep the chat responsive. The original reply remains available through **Copy**.

Application code is under the proprietary license. Use **About → Third-party notices** to read the bundled licenses offline. The distribution includes the same texts in `LICENSES.txt`. [Application license](../LICENSE) · [Third-party inventory](../THIRD_PARTY_NOTICES.txt)

Protocol references used by the adapters: [OpenAI Chat Completions](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create), [OpenAI Responses](https://developers.openai.com/api/reference/resources/responses/methods/create), [Ollama chat](https://docs.ollama.com/api/chat), [Ollama thinking metadata](https://github.com/ollama/ollama/blob/main/docs/capabilities/thinking.mdx), [Claude model capabilities](https://platform.claude.com/docs/en/api/models/retrieve), [OpenAI model metadata](https://developers.openai.com/api/reference/resources/models/methods/retrieve), [Responses reasoning summaries](https://developers.openai.com/api/docs/guides/reasoning#reasoning-summaries), [Claude thinking](https://platform.claude.com/docs/en/build-with-claude/thinking-steering-and-cost), [MCP Streamable HTTP](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports), and [robfig/cron](https://pkg.go.dev/github.com/robfig/cron/v3).
