# omnicode

**English** | [简体中文](README.zh-CN.md)

omnicode is a native code editor for macOS. Its quiet, Codex-inspired layout brings code editing, Markdown previews, an AI assistant, a terminal, and project management into one window.

[omnigo](https://github.com/herlanai/omnigo) powers the native windows, Go controls, editor, Markdown renderer, terminal, SQLite integration, and built-in AI services. The application composes public components in `internal/ui`, `internal/editor`, and `internal/forma` and keeps business logic separate. At startup, [omnifuse](https://github.com/herlanai/omnifuse) injects default settings, document storage, and the file refresh service. Each app instance shares one file I/O buffer allocated on demand.

## Run from source

Install Go 1.27.3 or later and `patch`. The wrapper applies fixes for long lines, terminal cursor timing, and oversized GPU frames to omnigo v0.1.16 in a temporary workspace. It leaves the module cache untouched and requires no local checkout of omnigo. Running `go run` directly skips these fixes.

```sh
go mod download
bash scripts/go-editor.sh run .
```

```sh
# Open a project
bash scripts/go-editor.sh run . /path/to/project

# Use a separate configuration directory
bash scripts/go-editor.sh run . --config-dir /tmp/omnicode-check /path/to/project

# Open a project and a file together
bash scripts/go-editor.sh run . /path/to/project /path/to/main.go

make build         # bin/omnicode
make bundle        # .app and .dmg for the current Mac
make bundle-intel  # Intel Mac (x86_64)
make bundle-all    # Separate Apple Silicon and Intel installers
make test
```

On macOS, omnigo renders window controls with Metal by default. Layout, glyph preparation, and event handling still run on the CPU. If Metal initialization fails, the window uses CPU rendering. Frames larger than 16 million physical pixels use the CPU until the window fits the GPU budget again. Set `OMNICODE_RENDERER=cpu` before launch to force CPU rendering. Screenshots use the software renderer.

The pure Go build requires neither Node.js nor CGO. Separate arm64 and x86_64 packages support macOS 13.5 and later. Cross-building on Apple Silicon checks the architecture of the Intel executable and runtimes. Testing on Intel hardware is a separate step.

## Files and editing

- Resize or hide the file tree. Folders load as you expand them. You can also refresh manually.
- Right-click to create files and folders, rename, copy, cut, paste, copy absolute or relative paths, reveal items in Finder, or move them to Trash. You can create and paste at the root or in empty space.
- The internal clipboard supports folders and refuses to overwrite existing items. Moves and renames update open tabs. Before moving a file to Trash, omnicode saves pending edits and stops if the save fails.
- Tabs mark unsaved changes. Closing a tab or window prompts you to save when needed.
- The editor supports syntax highlighting, line numbers, indentation guides, bracket matching, multiple cursors, folding, undo and redo, find and replace, Go formatting, and word wrap. The status bar shows cursor position and encoding.
- Quick Open filters by name or relative path. Press Enter for the first match or click any result. System file dialogs, application menus, and shortcuts are also available.

### Saving and external changes

Existing files save after 750 ms of inactivity and immediately before closing. For a new file, press ⌘ S to choose a path. A failed save leaves edits intact, shows a status message, and avoids repeated retries of the same version. Saves use a temporary file in the same directory and atomic replacement, preserving permissions and CRLF or LF endings.

Directory changes refresh automatically. Every 500 ms, omnicode checks open text files for external changes. Clean files reload with their selection and scroll position intact. If you have unsaved edits, the editor keeps them, reports the conflict, and refuses to overwrite the external version.

### Search and limits

Text files must be UTF-8 and at most 8 MiB. Quick Open indexes up to 20,000 files and shows up to 100 results. It skips directories such as `.git`, `node_modules`, and `vendor`.

Click the sidebar search icon or press ⌘ P to search paths and file contents with a case-insensitive literal query. Each content match shows a snippet, path, and line number. Click to jump to the selected text. Open buffers take precedence over disk contents.

Content search runs in the background after a short typing delay. Changing the query cancels the previous search. It skips binary files, files over 8 MiB, and excluded build and dependency directories. The search returns up to 100 content matches and scans up to 128 MiB or five seconds. If you reach a limit, narrow the query.

## Keyboard shortcuts

Use ⌘ on macOS and Ctrl on Windows or Linux.

| Action | Shortcut |
| --- | --- |
| Open file / folder | ⌘ O / ⌘ Shift O |
| New file | ⌘ N |
| Save / Save As | ⌘ S / ⌘ Shift S |
| Close tab | ⌘ W |
| Quick Open | ⌘ P |
| Toggle sidebar | ⌘ B |
| Find | ⌘ F |
| Markdown preview | ⌘ Shift V |
| Format Go | Alt Shift F |
| Undo / redo | ⌘ Z / ⌘ Shift Z |

Toggle word wrap at the bottom of the file tree. Right-click in the editor for commands including find and replace and multi-cursor editing.

## Markdown and document previews

### Markdown

Edit `.md` files directly, adjust the live split preview, or switch to reading mode for a narrower text column and more generous line spacing. Navigate by heading and track character and heading counts. The preview resolves local images, relative links, and heading anchors.

The formatting menu inserts headings, emphasis, links, images, lists, tasks, quotes, code blocks, and tables through the editor's usual undo and save workflow. Inspired by [quiet-md](https://github.com/s1dashu/quiet-md), this native editor currently supports source editing only. Block-based visual editing, PDF export, and LaTeX typesetting are unavailable.

### Images and PDFs

- The image viewer supports PNG, JPEG, GIF (first frame), WebP, BMP, TIFF, and SVG. Zoom, reset to 100%, or fit to the window.
- The PDF reader uses macOS Core Graphics for page navigation, zoom, and fit. It renders pages as images up to 1,800 pixels on the longest side. Text selection, search, annotations, and password unlocking are unavailable.
- Both viewers are read-only and excluded from autosave. Media files are limited to 128 MiB and bitmaps to 40 megapixels. HEIC, AVIF, and ICO are unsupported.

### Office and data files

- **XLSX** supports sheet switching, row filtering, and copying. Select a cell, edit the field above the grid, then press Enter or click the checkmark to write the change. Until then, the input is a draft. Numbers are stored as numbers. Start formulas with `=` or prefix text with a single quote to preserve leading zeros, as in `'00123`. Saves check for external changes and use atomic replacement.
- **XLSM and XLTX** open read-only. Macros never run.
- **CSV and TSV** support read-only browsing, filtering, and copying of UTF-8 data, including quoted multiline fields.
- **PPTX** opens inline with Quick Look on macOS. The play button opens a separate resizable, scrollable preview. No Office installation, upload, or document changes are required. Quick Look controls font, chart, and animation fidelity. You can also open the default app or switch to a copyable text and notes view in slide order. Other platforms provide the text view.

[Excelize](https://xuri.me/excelize/en/) reads Excel files in pure Go. The grid omits charts, formatting, and merged-cell layout. It displays cached formula results, which may be blank, without full recalculation. Select a cell to inspect its formula. Files are limited to 64 MiB compressed and 256 MiB expanded. Sheets show the first 10,000 rows and 100 columns. Saving XLSX preserves hidden data beyond those limits. Convert `.xls`, `.xlsb`, and `.ppt` to XLSX or PPTX first.

### HTML preview

Right-click an HTML or HTM file and choose **Preview**. The system WebView supports local CSS, JavaScript, images, and project-root-relative paths. Refresh saves edited project files and bypasses the cache. The static server listens only on `127.0.0.1` and stops when the window closes. It excludes directory listings, hidden files, and symlinks outside the project. Pages have no native bridge access. Use Vite, Next.js, or another development server for framework-specific features.

## Terminal

Press Ctrl + backtick to toggle the terminal. Commands keep running while hidden. Open up to 16 independent shells and split each tab vertically or horizontally into two panes. Click **+** to start in the current project or right-click a folder to choose the working directory.

The pane menu lets you split, rename, clear, restart, close, or add visible text to an AI draft. The magnifier searches the screen and scrollback. omnigo's PTY and VT components handle wide Chinese characters, combining characters, and scrollback without CGO or a separate terminal library.

## Recent projects and local storage

The welcome page lists up to 20 distinct project paths, most recent first. Click a row to reopen a project. The remove icon deletes only the history entry. Missing paths show an error and can still be removed. Startup opens a fresh workspace unless you pass a project or file on the command line.

The pure Go SQLite plugin from omnigo stores recent projects in `recent_projects` in `~/Library/Application Support/omnicode/cache.sqlite` on macOS. No separate database installation or download is required. History starts with the first version that records it. Older directories with different capitalization remain readable without copying or overwriting the database or WAL files. If storage fails, the editor displays a warning and keeps working. Tests and screenshots leave the user database untouched.

## Settings and AI engines

Open Settings with the lower-left gear, the system status menu, or ⌘ ,. Choose the system, light, or dark theme, set interface and editor fonts, and adjust interface, editor, and terminal font sizes. Changes take effect immediately and persist in SQLite.

Choose a default engine and configure its CLI path. Settings detects common paths and preserves manual overrides. Click the sparkle icon at the top right to open the AI panel. Sending a task starts the selected engine in the current project's working directory.

- **[Pi](https://pi.dev/docs/latest/models)** ships with Node in the installer. Supply your model API key. Choose a `deepseek-flash` or `glm-5.3` template or add a custom model. Set the default model, provider ID, actual model ID, endpoint, protocol, and key to match your provider. Template names do not guarantee API availability.
- **[CodeBuddy CLI](https://www.codebuddy.cn/cli/)** requires a separate installation and uses its own login and model settings.
- **[DSH](https://deepseek-harness.github.io/deepseek-harness/guide/quickstart)** requires its own installation and credentials. omnicode can launch DeepSeek Harness.app directly from `/Applications` or `~/Applications` without a global command.

### Conversations, queues, and context

The panel supports multi-turn chat, Markdown replies, stopping tasks, starting sessions, and hiding the panel. Start a new session after changing projects. Verify that the provider model ID, credentials, and CLI version are valid.

- While a task runs, press Enter or click the queue icon to queue up to 20 follow-up tasks. Edit, reorder, or remove them as needed. Each task captures its context and engine settings without API keys. Earlier replies are added when it starts. Failures, stops, pending approvals, and restarts pause the queue until you resume it.
- Click **+** to attach open project files, including unsaved edits. Preview or remove attachments in the draft. Adding a file again updates its snapshot. Each draft supports 12 attachments, up to 64 KiB each and 256 KiB total. Selection-based questions and permission rules still apply.
- Select a hunk in the AI diff window and add feedback to the original chat draft with the before and after code and location. This leaves sending and approval to you. See [Orca workflow improvements](docs/orca-ai-improvements.md).
- Requests pass arguments directly to the CLI without shell interpolation. The previous eight messages provide context. Full messages and drafts share `os.UserConfigDir()/omnicode/cache.sqlite` with project history. The latest session reopens per project. History lists the most recent 100 sessions and retains older records.
- Sending, completing a task, and closing the window trigger saves. Streaming replies and drafts write at most once every 500 ms. Storage errors appear in the panel. Restarting restores interrupted content without running tasks automatically.
- Pi and CodeBuddy stream JSON events. CodeBuddy requires `--output-format stream-json --include-partial-messages`. Replies render incrementally with separate tool progress and thinking status. Final events fill missing text without duplicating streamed content. Model errors mark tasks as failed. Raw tool output and command bodies stay hidden by default.

### File permissions and recovery

AI engines can use their CLI tools and edit project files. Stopping a task terminates the engine process group. Completed edits remain. After a task, omnicode refreshes the tree and clean text buffers. Local edits retain conflict protection.

**Approval before edits** is the default under Settings → AI engines → File permissions. The engine works on a temporary copy. The macOS sandbox limits writes to the temporary runtime and CLI state directories, protecting the original project. Unsupported platforms refuse this mode. Every 700 ms, omnicode checks changes and shows affected files, first changed lines, and side-by-side diffs. After completion, approve individual files, approve all, or reject changes. Approval checks for external edits and symlink substitutions. Resolve pending approvals before switching projects, starting a session, or closing the window normally.

Before applying an approved edit or deletion, omnicode saves the original content and permissions in SQLite. Click the history icon in the path bar to compare the current disk version on the left with a backup on the right. Review and restore the version you need. To recover deleted files, right-click the project root and choose **AI modification backups**. Each absolute file path can have multiple versions.

**Full control** runs directly in the project without app-level approval. Engine permissions still apply. The diff includes all observed workspace changes during the task, including edits by you or other programs.

Both modes skip `.git`, `node_modules`, `vendor`, `.idea`, `bin`, `artifacts`, and `.venv`. Original files are streamed to local temporary storage and verified individually. Approval copies recreate internal symlinks to copied targets and omit external, broken, or uncopied links. Approval tracks regular files only. Special files can prevent startup, empty directory changes are excluded, and builds may fail when dependency directories are omitted.

### Credentials and engine behavior

**Pi** uses the configured default model and API key. Temporary model files stay in an isolated directory and leave user Pi settings unchanged. Settings masks keys and stores them **unencrypted** in the local user database (directory `0700`, database `0600`). Keys stay out of temporary model files, command arguments, and chat history. Legacy environment variables remain a fallback. Only Pi uses these keys.

**CodeBuddy** runs with `--permission-mode dontAsk` and process-scoped `--settings`. It grants `Read`, `Write`, and `Edit` for the resolved project path, plus Glob, Grep, and a fixed set of inspection commands (`pwd`, `ls`, `ls -la`, `git status`, `git status --short`, `git diff`, and `git diff --stat`). It grants no unrestricted Bash, Write, or Edit access, avoids `bypassPermissions`, and leaves disk settings unchanged. CodeBuddy handles protected paths, outside-project access, and existing deny rules. These rules alone provide no OS-level isolation.

**DSH** uses the [bundled command runtime](https://github.com/deepseek-ai/deepseek-harness/blob/master/apps/desktop/README.zh.md#bundled-command-runtime) with a headless profile. A temporary patch enables only the normally disabled credentials, authorization, and deepseek-account services. It reads the desktop model choice from `$DSH_HOME/profiles/desktop/cordis.patch.yml` or keeps the headless default. It leaves the exclusive desktop profile and global configuration alone, copies no keys, and removes the patch after the task. omnicode neither injects Pi keys into DSH nor resolves model key environment variables for it.

## Language support

The Go LSP client provides native completions and diagnostics without an AI key. The installer bundles gopls v0.24.0, typescript-language-server 6.0.3 with TypeScript 6.0.3, Pyright 1.1.414, and vscode-langservers-extracted 4.10.0 for HTML, CSS, and JSON. JavaScript services use the bundled Node runtime. Go projects require a local Go SDK. Startup checks common locations including Homebrew and `/usr/local/go/bin`.

- Go, JS/TS (including JSX/TSX), HTML, CSS, SCSS, and Less offer automatic completion. Press Ctrl+Space to invoke it manually, use arrows to select, Tab or Enter to accept, and Esc to dismiss.
- Right-click a symbol in Go, JS/TS, JSX/TSX, or Python (`.py` and `.pyi`) and choose **Find References**. Click a location below the editor to jump there.
- Use F12 or ⌘-click for definitions. Python also supports **Go to Definition** in the context menu. Pyright prefers `.venv/bin/python` or `venv/bin/python`. Configure other environments and import paths in `pyrightconfig.json` or `pyproject.toml`. Dynamic members depend on static analysis.
- Errors appear underlined. JSON diagnostics cover syntax and suggestions depend on context. Type, documentation, and diagnostic hover tips are temporarily disabled. `HoverTipsEnabled` in `internal/editor` can restore them.
- Language services synchronize unsaved buffers, cancel stale background requests, convert between UTF-16 and byte offsets, and exit on project changes or shutdown. Initial indexing may take time. Other languages retain basic editing.
- Numbered snippets place the cursor at the first placeholder. Tab navigation across placeholders, snippet variables and transforms, automatic imports, multi-file refactoring, and quick fixes are unavailable. Completions requiring additional edits are omitted to avoid incomplete insertions.

## Git

The native Git panel adapts poprsi's workflows to omnicode's theme, icon toolbar, and hidden title bar. It manages the current repository root without a separate project registry. Cloning opens the new project immediately.

- **Changes** compares working tree and staged changes. Stage or unstage all files, a file, a hunk, or individual lines. Discard lines, select multiple items or ranges with Shift, drag to select text, open files, copy paths, reveal in Finder, or move to Trash.
- **Commits** supports push after commit, warnings for staged files over 10 MiB, and AI-generated messages that you review before committing.
- **History** shows a graph of the latest 100 commits, the working tree, commit search, patch previews, local and remote branches, and tags.
- **Branches** supports creation, switching, remote tracking, merging, rebasing, comparison, renaming, safe deletion, and pushing a specific branch.
- **Sync** supports fetch, push, remote branch lookup, fast-forward, merge and rebase pulls, merge options, progress, stopping, and continuing or aborting unfinished operations.
- **Stashes** supports create, preview, apply, pop, and drop. Configure the author and remote URL or open the remote in a browser.
- **Ignore rules** can target files, extensions, parent directories, or custom patterns at project, local, or global scope. Preview rules before writing.
- **AI review** opens a separate window with scope selection, additional instructions, streaming output, and a stop button. Bundled Open CodeReview runs rule checks. The selected AI engine handles model analysis.

AI review and commit messages use a fixed snapshot that excludes sensitive, binary, oversized, and conflicted files. The macOS sandbox blocks access to the original project. Other operations use system Git and existing credentials. Network access requires an explicit action. Working tree mutations suspend editing and autosave and cannot overlap AI writes. Destructive and history-changing operations require confirmation. Refresh after stopping network operations to verify the result.

Tags provide history access only. Interactive rebase and three-way conflict editors are unavailable. Text diffs are limited to 2 MiB and line operations to 5,000 lines. Use whole-file actions or the terminal for special files. See the [Git migration checklist](docs/git-migration.md).

## HTTP requests

Click the globe in the sidebar to open `requests.http` in the current project, or open a `.http` or `.rest` file from the tree. Separate requests with `### Name`. Define `@baseUrl = http://localhost:8080` at the top and use `{{baseUrl}}` in URLs, headers, or bodies. Leave a blank line between headers and the body.

Place the cursor in a request and click the play icon, or select a URL or request block and choose **run** from the context menu. Click **+** to append a request or the copy icon to generate a cURL command. Request files use normal autosave and Git workflows. Responses stay in the current tab and include status, elapsed time, headers, and up to 1 MiB of body text. Requests can be canceled, time out after 30 seconds, and show the original 3xx response for redirects.

## Project structure

| File | Responsibility |
| --- | --- |
| `main.go` | Window lifecycle, native menus, CLI, and screenshots |
| `app.go` | Workspace state, file tree, tabs, shortcuts, and layout |
| `viewer.go`, `viewer_text.go`, `viewer_pdf_*.go` | File dispatch and standalone viewers |
| `terminal_panel.go` | PTY terminal and split panes |
| `workspace.go` | Document loading, saving, file tree, and quick indexing |
| `fileops.go` | Context menus, naming dialogs, and file operations |
| `fileops_test.go` | Menu, creation, rename, copy, move, and Trash tests |
| `icons.go` | Native drawing of small outline SVG icons |
| `workspace_test.go` | Disk safety and native interaction tests |

Use simple outline icons for toolbar actions. Keep descriptions in tooltips and provide accessible names.

## Tests and screenshots

```sh
go test ./...
go vet ./...
mkdir -p artifacts
bash scripts/go-editor.sh run . -screenshot artifacts/editor.png . main.go
bash scripts/go-editor.sh run . -preview -screenshot artifacts/markdown.png . README.md
```

The screenshot command uses the native UI's software renderer without launching a browser. The output directory must exist. Tests cover editing, undo, Quick Open, Markdown previews, sidebar controls, tab closing, autosave timing, background saves, conflicts, CRLF, permissions, symlinks, and rejection of binary or oversized files. Git tests use temporary repositories and local bare remotes.

Optional integration checks run separately.

```sh
# Real language services
OMNICODE_LSP_TEST=1 go test -run 'Test(LSP|BundledLanguage|NativeLSP|NativeSnippet)' -v .

# Bundled Open CodeReview without a model call
OMNICODE_GIT_OCR_TEST=1 go test -run TestGitBundledOCRRuntime .

# macOS graphical session and a local PPTX fixture
OMNICODE_PPTX_NATIVE_TEST=/absolute/path/to/fixture.pptx go test -run ^TestQuickLookNativePreview$ -count=1

# Calls the configured CodeBuddy service to create and read a temporary file
OMNICODE_CODEBUDDY_WRITE_TEST=1 go test -run ^TestCodeBuddyLiveWorkspaceWrite$ -count=1
```

The Quick Look test verifies inline rendering, hiding and restoring the preview on tab switches, and cleanup on close. It writes `artifacts/pptx-inline-preview.png`.

## macOS packaging and installation

`make bundle` prepares the pinned language servers (`make lsp-runtime`) and Pi runtime (`make pi-runtime`). Pi 0.81.1 and Node 24.15.0 use `packaging/pi/package-lock.json` and official Node SHA-256 checksums. The app includes dependencies and licenses in `Resources/pi`. It uses the bundled runtime even if older settings specify an external Pi path. No global Pi, npm, Node, or first-launch engine download is needed.

`make bundle-intel` produces `bin/omnicode-macOS-x86_64.dmg`. Apple Silicon builds produce `bin/omnicode-macOS-arm64.dmg`. Separate `bin/macos-x86_64/` and `bin/macos-arm64/` directories keep target-specific binaries and dependencies apart. Packaging verifies downloads and Mach-O architectures for Node, gopls, and the review runtime. Cross-building requires no Rosetta.

Packaging creates a fresh bundle, signs the app and native dependencies locally, and tests Pi startup with a minimal PATH on native builds. It mounts the DMG to verify signatures, the icon, runtimes, and the Applications shortcut.

To install, open the DMG and drag `omnicode.app` onto **Applications**. Save your work and quit the app before replacing `/Applications/omnicode.app`.
