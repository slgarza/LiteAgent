# Development

[Project README](../README.md)

Use Go 1.25+ for scoped filesystem operations. Packaging uses Bash and Python 3. Node is optional for JavaScript syntax checks; there is no frontend build step.

```bash
go run ./cmd/liteagent serve --no-open --port 8797 --data /tmp/liteagent-dev
go test -race ./...
go vet ./...
node --check web/app.js
node --check web/markdown.js
node --check web/procedures.js
node --check web/manage.js
node --check web/skills.js
node --check web/notifications.js
node --check web/setup.js
```

Use a separate port/data directory from the normal app. Tests use temporary directories and local fake providers without live credentials or model inference.

## Browser verification and screenshots

Chrome must be installed. Tests may download a matching ChromeDriver; the optional cache contains the driver, not the user's browser profile.

```bash
LITEAGENT_BROWSER_TEST=1 \
LITEAGENT_TEST_DATA=/tmp/liteagent-browser-cache \
LITEAGENT_SCREENSHOT_DIR=/tmp/liteagent-screenshots \
go test ./internal/app \
  -run 'TestBrowserIntegration|TestAgentBrowserE2E|TestWorkspaceUI' -v
```

`history_test.go` checks action recovery after provider failure and restart, chat/reset isolation, paginated Unicode history, bounded summaries, compaction references, separate error budgets and balanced skipped calls at the action limit.

`context_window_test.go` exercises provider metadata, bounded request projection, the order of trimming, tool/reasoning pairing and the last request's reported context through a synthetic provider.

`procedures_test.go` exercises ordered steps, inherited model overrides, skill snapshots, the previous result handoff, editing, cancellation and restart recovery with synthetic providers. `TestWorkspaceUI` covers the editor, reordering, model discovery and a complete procedure from **Run now** to the chat trace.

`status_test.go` covers opt-in skill preloading, usage parsing across all adapters, missing/zero/invalid metrics, incomplete responses, persistence and rollback, active-request status, chat isolation and credential redaction. Usage field definitions follow the [Ollama API](https://docs.ollama.com/api/usage), [OpenAI Chat API](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create), [Responses API](https://developers.openai.com/api/reference/resources/responses/methods/create) and [Claude cache accounting](https://platform.claude.com/docs/en/build-with-claude/prompt-caching).

`TestWorkspaceUI` covers detailed status with synthetic token/cache data at desktop and mobile sizes, VS Code estimates per reply and chat, stale connection errors, action/failure settings, browser-local thinking visibility across reloads without configuration changes, queueing while busy, editing/removing follow-ups, pending Steer state, queue deletion and mobile queue layouts, model-supplied Thinking notes, preserved panel expansion, safe text rendering, metadata-based reasoning choices and unknown-capability fallback, composer controls, model discovery, missing/empty Ollama setup, automatic discovery of newly installed models, settings, notifications, schedules, chat deletion, Quit and responsive layouts. Its screenshots use fake conversations and providers. Stubbed permissions and audio devices let the test verify notification behavior and audio scheduling. Lifecycle tests check shutdown authorization, cancellation, socket/storage-lock release and desktop instance discovery.

`TestWorkspaceUI` also exercises the native Markdown renderer using a synthetic model reply. It checks common formatting, literal HTML and code, HTTP(S) link handling and the removed renderer globals.

Inspect each screenshot before copying selected images into `docs/screenshots/`. Never publish live-user captures. Record fixture provenance in the screenshot index.

## Office compatibility tests

Normal Go tests generate synthetic OOXML in temporary directories and cover text across styled runs, tables, slide order, shared strings, typed cells, formulas, pagination, conflict checks, cancellation, package limits and a fake-provider edit/verification loop.

An optional independent-reader check uses `scripts/test-office.py`. Install `python-docx`, `python-pptx` and `openpyxl` in a temporary Python environment, then point `LITEAGENT_OFFICE_TEST_PYTHON` at its interpreter. Optionally set `LITEAGENT_OFFICE_TEST_LIBREOFFICE` to render all three edited fixtures to PDF with a fresh, isolated profile:

```bash
LITEAGENT_OFFICE_TEST_PYTHON=/path/to/test-env/bin/python \
LITEAGENT_OFFICE_TEST_LIBREOFFICE=/usr/bin/libreoffice \
go test ./internal/app -run TestOfficeApplicationCompatibility -v
```

This check creates its own documents and never opens user files. These Python libraries and LibreOffice are test-only; the packaged application has no Office runtime dependency.

## VS Code bridge

The optional extension is plain JavaScript with Node/VS Code built-ins and no runtime npm dependencies. Its bridge translates the OpenAI Chat subset used by LiteAgent into the public `vscode.lm` API. Credentials of other extensions are never read. The generated VSIX stays in ignored `dist/`.

```bash
node --test extensions/vscode-bridge/bridge.test.js
python3 scripts/test-vscode-bridge.py
python3 scripts/build-vscode-bridge.py
```

Packaging needs Node.js 22+, npm and Python, and downloads pinned `@vscode/vsce`. The host test requires desktop VS Code and a display. `LITEAGENT_CODE_BIN` can select its executable. It creates temporary user/extension directories and registers a synthetic language-model provider, so it does not use a signed-in account. A completion marker is required for success. Protocol tests cover authentication, origin/host checks, discovery, tool-result translation, mixed thinking/text/data responses, unknown-part compatibility, opaque metadata exclusion, response bounds, access/quota failures, context limits and cancellation. The host fixture checks native thinking/data conversion, empty replies and replies with missing token counts. Chrome checks the Settings flow and partial token usage in chat and `/status`. Real-provider behavior and Windows extension runtime still need manual verification.

See [VS Code setup](VSCODE.md) for the supported protocol and lifecycle.

## Document changes

Add user-visible changes under Unreleased in [CHANGELOG.md](../CHANGELOG.md). Update the affected guides/examples and describe concrete behavior and validation in commits. At release, date the version and align `internal/app/version.go`, README and user guide. State any untested platform behavior.

## Before committing

`.gitignore` cannot protect already tracked or forcibly staged files. Inspect staged paths and check staged bytes:

```bash
git add cmd internal web scripts docs README.md AGENTS.md CHANGELOG.md \
  LICENSE THIRD_PARTY_NOTICES.txt go.mod go.sum .gitignore .gitattributes
git diff --cached --stat
python3 scripts/check-repository.py --staged
```

The check validates allowed paths, common credential patterns and relative Markdown links. It reports filenames/rules without matched secret values and does not read the runtime directory. Pattern checks do not detect every secret; source and image review still matter.

## Packages

```bash
./scripts/build.sh
LITEAGENT_GO_BIN=/path/to/go ./scripts/build.sh
```

The second form selects a toolchain. `dist/` receives Linux/Windows AMD64 binaries, unpacked distributions, ZIPs and checksums. An explicit package list includes application binaries, docs and licenses, never runtime folders. Replacement does not delete existing local runtime directories. Generated packages are excluded from Git.

Chrome, browser sessions, models and credentials are not included. Windows is cross-compiled and still needs runtime validation.

### Windows desktop and console builds

On Windows, build the production executable with:

```powershell
go build -tags desktop -ldflags "-H=windowsgui" -o LiteAgent.exe ./cmd/liteagent
```

The [Go linker flag](https://pkg.go.dev/cmd/link) chooses the Windows GUI subsystem. The Windows-only `desktop` build tag enables native error dialogs, local diagnostics and reopening an existing instance. ChromeDriver and the browser launcher hide their child consoles. The server runs until **Quit LiteAgent**, process termination or system shutdown; closing a browser tab does not stop it.

Ordinary `go run` and builds keep the development console. Build the terminal client with:

```powershell
go build -o LiteAgent-console.exe ./cmd/liteagent
.\LiteAgent-console.exe chat
```

`scripts/build.sh` cross-compiles both Windows variants. Check the resulting PE subsystem (GUI for the desktop executable, console for the terminal executable), then validate launch, relaunch, startup errors, ChromeDriver and Quit on real Windows before claiming platform support. Wine checks do not replace that validation.

`skill_packages_test.go` covers migration, revision conflicts, rollback, startup cleanup, ZIP/YAML/path limits, lossless resource export, paginated Unicode reads, template-copy guards, disabled schedules and GitHub imports through a synthetic transport. `TestWorkspaceUI` imports synthetic browser Files, edits a resource, exports the package, checks mobile layout and selects `/skill` without running live inference.
