# ge - Text Editor

English | [日本語](README.ja.md)

`ge` is a lightweight, Emacs-like text editor written in Go.

**ge is not an extensible editor; it is a reconfigurable editor core.**

Rather than relying on runtime plugins or accumulating configurable features, ge is designed to be composed for specific purposes. Its functionality and behavior are determined primarily at build time, keeping the editor's structure explicit and predictable.

## Workspace Model

ge separates the working environment from the screen layout.

A **Workspace** represents a working environment and can contain multiple **RootTrees**. Each RootTree defines a layout of Leaves, such as editors and other user interface components.

This separation allows different working contexts and screen layouts to coexist and be switched independently.

## Reconfiguration

ge provides a core architecture that can be assembled with purpose-specific components.

- **userleaf** — User-defined components, such as Explorer or mail client.
- **language** — Language-specific functionality, including syntax analysis and LSP integration.
- **locale** — Locale-specific input and key handling.

Rather than adding functionality through plugins, these components are incorporated into the editor at build time.

## Design Overview

The editor's workspace model has three main concepts:

- **Workspace** represents a working environment and groups its associated directories and resources.
- **RootTree** defines a screen layout within a Workspace by arranging and splitting Leaf instances. A Workspace can contain multiple RootTrees for different tasks or layouts.
- **Leaf** is a functional unit of the editor, such as an Editor or Explorer. Each Leaf provides its own functionality and interaction; the RootTree determines how Leaf instances are arranged on screen.

```mermaid
flowchart TD
    W[Workspace] --> R1[RootTree A]
    W --> R2[RootTree B]
    R1 --> E1[Editor Leaf]
    R1 --> X1[Explorer Leaf]
    R2 --> E2[Editor Leaf]
    R2 --> E3[Editor Leaf]
```

The diagram illustrates the concepts.

## Features

### Editing

- Emacs-like text editor experience
- Basic text editing capabilities
- Undo and redo
- Syntax highlighting:
  - Go
  - JavaScript (`.js`, `.mjs`, `.cjs`, `.jsx`)
  - TypeScript (`.ts`, `.mts`, `.cts`) and TSX (`.tsx`)
  - C (`.c`) and C++ (`.cc`, `.cpp`, `.cxx`, `.hpp`, `.hh`, ...); a `.h` file is C++ unless its directory has C sources and no C++ sources
  - PHP (`.php`, `.phtml`, ...; the text outside `<?php ... ?>` is not colored)
  - HTML (`.html`, `.htm`, `.xhtml`; the code of `<script>` as JavaScript, of `<style>` as CSS)
  - CSS (`.css`) and SCSS (`.scss`; what the SCSS grammar cannot read, such as `!default` and maps, is partly uncolored)
  - Markdown (without inline elements)
  - Org (`.org`, in every build: no tree-sitter)
- Search prompt with interactive searching
- Find file starts in the directory most recently used by that workspace, displays the home directory as `~`, and expands `~` and `~user` when opening files
- Match brackets, toggle comments on the marked region, and open URLs from the editor
- Folding: hide a function, a Markdown section, ... behind its first row (`C-c @`)
- Case selection can be deleted while keeping the selected text in the kill buffer
- Extended commands, including shell-command integration
- Language Server Protocol (LSP) support for language modes that provide a server
  - Diagnostics, hover documentation, and go to definition
  - Completion, references, and symbol rename
  - Buffer and workspace symbol lists, formatting, and code actions

### Workspace and Layout

- Multiple workspaces and RootTrees
- Split and rearrange views
- Save and restore workspace layouts, including each view's file and cursor position
- Save and restore per-file cursor positions and folds when buffers are closed and reopened
- Commands to save and rename workspaces and RootTrees
- Reopen workspaces opened before from a list (`workspace-open`); a workspace is saved when it is closed

### Marks and Navigation

- Marks for returning to previously recorded locations
- Preserve workspace context in marks
- Adjust mark positions as files are edited

### Customization and Portability

- Customizable themes
- Portable design, including the build environment

### Language Server Protocol

LSP features are available when the active language mode provides a language
server and its executable is installed. Go mode uses `gopls`; install it and
make sure it is on `PATH` to use these features for Go files. JavaScript,
TypeScript and TSX modes use the language server of TypeScript: with
TypeScript 7 or later on `PATH`, `tsc --lsp --stdio`; with an older one,
`typescript-language-server` (with `typescript`). `ESC-x
javascript-install-tools` (`typescript-install-tools` in TypeScript buffers)
installs both with npm. A JavaScript or TypeScript project root is found by
`tsconfig.json`, `jsconfig.json` or `package.json` (as well as `go.mod` and
`.git`). They are not formatted before saving; format with the language
server (`lsp-format`). C and C++ modes use `clangd` (one server for both),
which reads the compile flags from `compile_commands.json` or
`compile_flags.txt`; a C or C++ project root is found by those files or
`.clangd` (as well as `.git`). Install `clangd` and `clang-format` with the
package manager of the system (for example `apt install clangd
clang-format`, or `brew install llvm`). A C or C++ buffer is formatted with
`clang-format` before saving when the project has a `.clang-format` (or
`_clang-format`); without one it is saved as it is, and `lsp-format` formats
it with clangd. PHP mode uses Phpactor (`phpactor language-server`); a PHP
project root is found by `composer.json`, `.phpactor.json` or `.phpactor.yml`.
Install Phpactor as its documentation says (the `phpactor.phar` of its
releases, put on `PATH` as `phpactor`). A PHP buffer is also checked with
`php -l` when it is opened and after every save (`ESC-x lint` checks it at
once); its errors are shown with the diagnostics of the language server. A
missing `php` is told once in the echo line. CSS and SCSS modes use
`vscode-css-language-server --stdio`; `ESC-x css-install-tools`
(`scss-install-tools` in SCSS buffers) installs it with npm
(`vscode-langservers-extracted`). Servers are
managed per workspace and project root, and are shut down when the workspace
closes or ge exits.

Use `ESC-x` to run the language commands:

| Command | Function |
|---|---|
| `lsp-hover` | Show documentation for the symbol at the cursor. |
| `lsp-goto-definition` | Jump to the symbol's definition. |
| `lsp-completion` | Request and apply a completion at the cursor. |
| `lsp-find-references` | List locations that use the symbol. |
| `lsp-rename-symbol NEWNAME` | Rename the symbol across files after reviewing and confirming the proposed edits. |
| `workspace-edit-undo` | Undo the most recent multi-file rename or code action. |
| `lsp-document-symbols` | List symbols in the current buffer and jump to one. |
| `lsp-workspace-symbol QUERY` | Find workspace symbols matching a query. |
| `lsp-format` | Format the current buffer with the language server. |
| `lint` | Check the current buffer with the checker of its language mode (`php -l` for PHP). |
| `lsp-code-action-quickfix` | List and apply code actions for the cursor or selected region. |
| `lsp-status` | Show the language server and project root for the current buffer, plus server state. |

Language servers may not implement every operation. Multi-file edits are
validated and shown for confirmation before application; applied edits remain
unsaved and can be undone through the normal buffer undo history.

The editor also binds `F1` to the hover viewer (or image information when the
cursor is on an embedded image), `F2` to rename the symbol
(after checking that rename is available), and `F3` to LSP completion. `Alt+z`
opens an interactive shell in the directory of the current file, and `F8` one
in the directory of the current workspace (see "Shell in the workspace
directory"). `F5` switches
to the next workspace, `F6` to the next RootTree in the current workspace, and
`F7` cycles through views in the current RootTree.

Completion also starts by itself when a trigger character of the language
server (for example `.` with gopls) is typed. The candidates are listed at the
cursor (below it, or above it near the bottom of the screen; at most 10 rows,
the rest scrolls), and the minibuffer shows the filter and the documentation of
the selected candidate:

| Key | Function |
|---|---|
| `Up` / `Down` / `C-p` / `C-n` | Select a candidate (`PgUp` / `PgDn`, `Home` / `End` too). |
| `Enter` | Apply the selected candidate. |
| `Tab` | Move between the filter and the documentation (scroll it with the cursor keys). |
| `Esc` | Close the documentation (`Tab` opens it again). |
| `C-g` | Cancel the completion. |

What is typed into the filter is not lost: when the completion is cancelled,
it goes into the buffer. A character that cannot be part of an identifier (for
example `(`) ends the completion and is typed into the buffer after it, and an
automatic completion ends when no candidate matches the filter.

## Project Status

### Recent Work

- Buffer list scope: `C-x C-b` chooses its buffers with a PathScope (feature `buffers`), as the Mark list and `recent-open` do. Type `|current` (the default, also in the default workspace), `|workspaces` (every open workspace but the default one) or `|all` (every open workspace) in the filter, and `Enter`; `Tab` completes a `|` term. An open buffer belongs to the workspaces it was shown in; a buffer of no workspace is listed when its path is in the scope (always with `|all`). The closed buffers are those of the workspaces in the scope; the lists of workspaces that are not open are not shown.
- `|dirty` in the buffer list shows only the open buffers with unsaved changes (no closed buffers); typing it again shows all of them. It is kept while the list is open.
- With a scope other than `|current`, each row of the buffer list shows its workspaces in a `[workspace]` column (`a/ge` for workspaces with the same name, `-` for a buffer of no workspace), and the text filter also matches that column. The echo line shows the scope and the counts (`scope: current  open 5/12  closed 3/7`).
- `Delete` / `C-d` in the buffer list closes an open buffer of this workspace or of no workspace (after `y/n`); on an open buffer of another workspace it only tells you so, since a buffer is closed in its own workspace.

### Planned Features

**Core improvements**

- Rendering optimization
- Functionality and codebase optimization
- Bug fixes and stability improvements

**Editing features**

- Search and replace
- Spell checker
- UTF-8 normalization

**Language and file support**

- Language package support for file types

### Not Planned (Currently)

The following features are not currently planned:

- **Macro Language**
  - Keyboard macro recording and playback are already supported.
- **Plugin System**
  - Custom functionality can be implemented directly in the `ge` package using `keyset_foo.go` files, including features that might otherwise be provided by a macro language or plugin system.
- **Built-in Terminal**
  - Can be implemented as an additional leaf.

## Installation

Install the standard build:

```bash
go install github.com/ge-editor/ge@latest
```

To enable Tree-sitter syntax highlighting (C runtime):

```bash
CGO_ENABLED=1 go install -tags="cts,cgo,hunspell" github.com/ge-editor/ge@latest
```

With the `git` build tag, the lines that changed since the last git commit are marked in the line number area (see [Changes since the last commit](#changes-since-the-last-commit)). It runs `git`. With `make`, `git` is in the default `TAG`; remove it to build without: `make TAG="cts cgo hunspell debug"`. With `go install`: `-tags="cts,cgo,hunspell,git"`.

With the `marklabel` build tag, the Mark list always shows the label stored when the mark was set. It does not read buffers or files. Without it, the list shows the text that is at the mark now. With `make`: `make TAG="cts cgo debug marklabel"`.

### Changes since the last commit

With the `git` build tag. The line number has a space on each side of it. A space shows two marks, one above the other (the upper half block `▀`, with a foreground and a background colour), so the line number area has room for four marks per row: two in the left space and two in the right one. `editorleaf.RegisterGutterProvider` adds what is marked there; a provider sets only the slots it owns.

The first provider compares the text of the buffer (saved or not) with the file of the commit `HEAD` and marks the lines in the left space:

| Mark | Meaning |
| --- | --- |
| green | a line that was added |
| amber | a line that was changed |
| red, lower half of the row above | lines that were deleted (upper half of the first row, if they were at the start) |

ESC x commands for the marked place at the cursor:

| Command | Description |
| --- | --- |
| `git-hunk-show` | Show the source of the commit in the minibuffer. In it, `w` copies it, `r` puts it back, Enter closes it. |
| `git-hunk-copy` | Copy the source of the commit (kill buffer and clipboard). |
| `git-hunk-revert` | Put the source of the commit back, as one undo step. |
| `git-refresh` | Read the commit again and compare again. |

The commit is read again when the repository changes (commit, checkout ...). A file that git does not know has no marks. A file that is not UTF-8 is not compared properly. A buffer that differs from the commit in more than about a thousand lines gets one mark for the whole changed part.

## Usage

After installing ge, start it by running `ge` in your terminal.

```bash
ge <text-file>
```

When no file is given, `ge` reads piped or redirected standard input into a `*stdin*` buffer. Pass `-` to read standard input explicitly, including when file paths are also given:

```bash
cat notes.txt | ge
ge < notes.txt
cat notes.txt | ge - other.txt
```

Use `+LINE` or `+LINE:COLUMN` before a file to start the cursor at that position. Lines and columns are 1-based; columns count characters. The position is clamped to the file's contents. A trailing position applies to the standard input buffer:

```bash
ge +12:4 main.go
cat notes.txt | ge +8
ge +20 -
```

`ge --version` prints the version and exits without starting the editor (the other arguments are ignored): the version with the build time and commit, then the Go version, the platform and the build tags. A build without `-ldflags` shows the commit that Go recorded in the binary.

```bash
$ ge --version
ge v0.1.28-dev - build 2026-12-08T10:20:00+0900, commit 1a2b3c4
go1.26.0 linux/amd64, tags cts,git
```

## Settings and state directories

The state (marks, cursor positions, the default workspace, ...) and the spell dictionaries are kept in directories named after the executable file: `~/.local/state/ge/` on Linux for `ge`. Another name gives another set of them, so a copy or a link of the binary called `ge2` does not share them. `--exe-name` gives the name without renaming the file:

```bash
ge --exe-name work               # ~/.local/state/work/, the log work.log next to the binary
ge --exe-name=work main.go
```

- The name takes the place of the executable file name without its extension; it is converted to lower case. It must not be empty or have a path separator.
- The option is read on its own, wherever it is on the command line. `ge --exe-name work --work x.ge-workspace` works as well.

## Workspaces and Layouts

A Workspace and the layout of each of its RootTrees can be saved in a workspace file. A saved layout includes splits and the file and cursor position of each view. By convention, workspace files use the `.ge-workspace` extension.

```bash
ge --work project.ge-workspace   # Load a workspace file (repeatable)
ge --default-work                # Restore the default workspace
ge DIR                           # Load DIR/<name>.ge-workspace after a y/n, if it exists
```

### Workspace files

- `--work FILE` (or `--work=FILE`) loads `FILE`. With several `--work` options, the first one is displayed.
- Every workspace is saved automatically: ge checks them every 5 seconds, writes only files for workspaces that changed, and saves once more when quitting. A workspace loaded with `--work` is saved back to its file.
- The default workspace is saved to `default.ge-workspace` in the state directory (`~/.local/state/ge/` on Linux, next to `marks.json`). Without `--default-work`, the saved file is not read, but a normal start still replaces it, so `--default-work` restores the last session.
- `ge DIR` (a directory argument, without `--work` and `--default-work`): if `DIR/<name>.ge-workspace` exists, where `<name>` is the directory name made a valid workspace name (for `ge .` in `~/go/hyo`, `hyo.ge-workspace`; in `~/go/a.a`, `a_a.ge-workspace`), ge asks `[y/n]` whether to load it. Without the file, or after `n`, the workspace is named after the directory (`hyo.main`, `a_a.main`) as before, but it is not the default workspace: `default.ge-workspace` is left alone, and its file is undecided like that of a workspace created in the switch menu (see below). `ge` and `ge FILE` still use the default workspace.
- A workspace created in the switch menu has no file yet. Until one is chosen, it is saved to `workspaces/<ID>.ge-workspace` in the state directory (named after the ID of the workspace, so a rename does not move it). `.ge-workspace` is appended when the name does not end with it, including for `--work`.
- Closing a workspace (`M-Delete` in the switch menu) saves it first, without waiting for the automatic save. A workspace whose file was not chosen asks for one first, as when quitting (empty input saves it to the state directory). A workspace that cannot be saved stays open. The file is kept: `workspace-open` opens it again.

### Choosing the file when quitting

When quitting, ge asks for the file of every workspace whose file was not chosen, like `C-x C-w` does for a buffer (`File to save workspace NAME in`). `workspace-save` asks the same way. The input starts with a suggested file that is named after the workspace; Enter saves there, and `C-u` removes it.

| Workspace | Suggested file |
|---|---|
| `ge DIR` (not saved) | `DIR/<workspace name>.ge-workspace`: `./a_a.ge-workspace` for `ge .` in `a.a/`, the file `ge DIR` looks for |
| Created in the switch menu | `<working directory>/<workspace name>.ge-workspace` |
| The default workspace, renamed | `<working directory>/<workspace name>.ge-workspace` |

After a rename, the new name is used (`./rename.ge-workspace`). The suggestion is shown relative to the working directory when it is under it, and as an absolute path otherwise. Empty input keeps the state-directory file; for the renamed default workspace, it gives the name `default` back and keeps `default.ge-workspace`.

The default workspace is always named `default`. Renamed to another name (`workspace-or-roottree-rename`), it is asked for like a workspace without a file. When a file is chosen, the workspace (with its ID and marks) moves there and `default.ge-workspace` is removed; the next `ge` starts a new default workspace. Renamed back to `default`, it is not asked for.

### Names

- The name of a saved workspace is the name of its file without `.ge-workspace`: `ge-dev.ge-workspace` is the workspace `ge-dev`. The file does not store the name (a `"name"` in it is ignored), so renaming the file renames the workspace. A `.` and the characters that a name may not have are replaced with `_` (`my.proj.ge-workspace` is `my_proj`).
- A workspace whose file was not chosen yet has a provisional name: the directory name for `ge DIR`, `default` for `ge`, the name typed in the switch menu. Its file in the state directory keeps it (`"name"`), and it names the suggested file (see above).
- A workspace and one of its RootTrees are written as `workspace-name.roottreename`. Neither name may contain a `.`, nor `/ \ : * ? " < > |` or a control character (the workspace name is a file name, on Windows too). A name typed with one of them is asked for again.
- Two workspaces may have the same name only when both have a file and the files differ. A RootTree name must be unique within its workspace.
- Workspaces that share a name are shown with the folders of their files before the name: `~/a/ge.ge-workspace` and `~/b/ge.ge-workspace` are `a/ge` and `b/ge` (and `a/ge.main` with a RootTree). When the folders have the same name too, more folders are added, as few as tell them apart (`w1/x/ge`, `w2/x/ge`). Every workspace of the name gets its folders; the default workspace stays `default`. The display name changes when a workspace of the same name is opened or closed; it is only shown, never written to a file. The switch menu, the Mark list (also for marks of workspaces that are not open, by the file the mark remembers), the rename commands and the messages use it, and a long one is cut at its start (`…/x/ge`).

### Workspace commands

Use `ESC-x` to run these commands:

- `workspace-save [FILE]` saves the current workspace, to `FILE` if given (an existing file is only overwritten after a y/n confirmation). Without `FILE`, it saves to the workspace's current file; if none was chosen yet, ge asks for one.
- `workspace-open` lists the workspaces that were opened before and opens the one chosen (see "Reopening a workspace").
- `workspace-set-scope [FEATURE] [all|workspaces|current|inherit]` shows or sets the PathScope of the current workspace (see "Mark list scope"). `workspace-set-scope current` sets the default of the workspace, `workspace-set-scope mark all` sets one feature, and `inherit` removes an entry. In the `ESC x` popup, choosing a feature lists its values (the first item, the feature alone, shows its scope), and choosing a value only writes it into the input: press Enter again to run it. The setting is saved in the workspace file. It also drops the scope chosen in this run of ge for the feature (all of them when the default is set), so that the setting applies at once. Without arguments, a scope chosen in this run is shown with `(session)`.
- `workspace-or-roottree-rename [TARGET] [NEWNAME]` renames a workspace (`TARGET` is `workspace-name`) or a RootTree (`workspace-name.roottreename`). Without `NEWNAME`, ge asks for it, starting from the old name. Choosing a target in the `ESC x` popup writes it into the input, so `NEWNAME` can be typed after it. Without `TARGET`, it renames the current workspace. Workspaces that share a name are chosen by their display names (`a/ge`, `a/ge.main`); their plain name is the current one, if it is one of them. Renaming a saved workspace renames its file in the same directory (`a.ge-workspace` becomes `b.ge-workspace`); an existing file is not overwritten, and the marks follow the new file. A workspace without a file changes its provisional name only, and the default workspace keeps `default.ge-workspace` (see "Choosing the file when quitting").
- Files given on the command line are not part of the restored layout: the first one is opened in the active view.

### Reopening a workspace

`ESC x workspace-open` lists the workspace files that were opened before, the most recent first, as `* name  directory` (`*` marks a workspace that is open). A file is recorded when its workspace is loaded (`--work`, `--default-work`, `ge DIR`, `ge-remote`, this list) or gets a file (`C-x C-w`, `workspace-save`, the prompt when quitting); a file renamed with its workspace keeps its entry under the new name. A workspace that is closed is recorded too, even one saved to the state directory. The list is kept with the state (`state.json`), up to 100 files.

The default workspace is always the first row, whether it has been saved or not. Type to filter by name and directory, then press Enter:

| Row | Enter |
|---|---|
| A workspace that is open | Switch to it |
| Its file exists | Load it |
| Its file was deleted | Remove the row from the list |
| Its file cannot be read | Show the error (the row stays) |
| The default workspace, neither open nor saved | Create a new default workspace |

`Delete` removes the selected row from the list (not the file); the default workspace stays.

### Shell in the workspace directory

`F8` opens an interactive shell, like `Alt+z`, in the directory of the current workspace (the workspace of the RootTree being displayed, whatever view has the focus). `exit` returns to ge. `Ctrl+Z` still suspends ge (job control).

| Workspace | Directory |
|---|---|
| File not chosen yet (the renamed default workspace too) | The directory of the suggested file: `./a.a` for `ge .` in `a.a/`; the working directory for a workspace created in the switch menu and for the renamed default workspace |
| File chosen | The directory of its `.ge-workspace` file; for the default workspace, the state directory (`~/.local/state/ge`) |
| Otherwise (the directory does not exist) | `~/.local/state/ge/workspaces`, created when missing |

### Cursor positions

For regular files, ge saves the cursor position and the folded ranges when a buffer is closed (and when ge quits) and restores them when the file is opened again. When a workspace is restored, its saved cursor positions take precedence for files in its layout. A `+LINE` or `+LINE:COLUMN` command-line position sets the starting position for the file opened from that command-line argument; the ranges folded over it are opened.

The state of each file is a small file of its own in the `views` directory of the state directory (`~/.local/state/ge/views/` on Linux). The rows are recorded with a hash of their text, so a file changed by another program gets its folds back on the rows that moved, and loses the ones whose rows are gone. The states not saved for 90 days, and the oldest beyond 1000, are removed. The cursor positions saved by earlier versions in `state.json` are still read, and are moved to the new files as they are saved.

## Marks

A Mark records a location, such as a position within a file, and can be used to return to a previous working context.

Marks store:

- Workspace name
- RootTree name
- Workspace file path, if the workspace was loaded from a workspace file

When opening a mark or navigating to its position, `ge` attempts to restore the original context in this order:

1. Open the mark in the workspace and RootTree where it was originally recorded.
2. If that is not possible, open it in the current workspace if the mark's location is within one of its directories.
3. Otherwise, open it using the existing behavior.

Marks are maintained as the buffer is edited:

- **Deleted:** Remove a mark if an edit deletes its position.
- **Adjusted:** Update a mark's position when an edit shifts it.

Use `M-u` (`Alt+u`) to open the Mark list. Filter marks and press Enter to jump to a mark in the current editing context, or `Alt+Enter` to restore the mark's workspace and RootTree when possible and open its file at the marked position.

### Mark list scope (PathScope)

The Mark list can be limited to a scope. A mark is in a scope when the workspace it was made in, or the directory of its file, belongs to the scope:

| Scope | Marks shown |
|---|---|
| `all` | every mark (the default in the default workspace) |
| `workspaces` | marks of the open workspaces, except the default one |
| `current` | marks of the current workspace (the default) |

A workspace without directories (ge started as `ge file.go`, without a directory) has the working directory of ge as its directory in a scope. `recent-open` (feature `recent`) works the same way, by the directory of the file. The explorer's file list (`files`) and search (`search`) list or search the directories of the scope; there `all` is every open workspace, the default one included (see `explorerleaf/README.md`).

The echo line shows the state while the list is open, for example `scope: current  12/48` (12 marks are in the scope, 48 marks exist). Change the scope by typing it in the filter input and pressing Enter: `|all`, `|workspaces` or `|current` (`|a`, `|w` and `|c` also work, and Tab completes). The filter text is cleared by the command. To filter by text that starts with `|`, write `\|` first.

A scope chosen this way is kept for the workspace until ge quits: the list opens with it again, also after the workspace is closed and opened again. It is not saved; to keep a scope across runs, set it with the `workspace-set-scope` command. The explorer works the same way: `explorer-scope`, `explorer-search-scope` and the Scope option of the search form change the pane, and new panes of the workspace start from that scope until ge quits.

The scope of a feature is, in this order:

1. the scope chosen in this run of ge
2. the entry of the feature in the workspace file (`settings.pathScope`, `workspace-set-scope mark all`)
3. the default of the workspace file (`workspace-set-scope current`)
4. `all` for the Mark list and `recent-open` of the default workspace, which gathers the files of every project
5. `current`


Use `ESC-x` to run an extended command. Type a command name and press Enter; commands with completions show matching choices as you type.

| Command | Function |
|---|---|
| `language NAME` | Set the active buffer's language mode. Press Enter after `language` to browse available modes, or type a mode name. |
| `info` | Show editor information in the F1 minibuffer viewer. |
| `reload-file` | Reload the file from disk, replacing the buffer. |
| `disk-watch [on\|off]` | Watch the file of the buffer for changes on disk, or stop watching it (without an argument, switch). See below. |
| `shell` | Open an interactive shell in the directory of the current file. |
| `recent-open` | Choose a recently opened file from a list. In the filter, `\|all`, `\|workspaces`, `\|current` change the scope (kept until ge quits). |
| `workspace-open` | Open a workspace that was opened before (see "Reopening a workspace"). |
| `multiple-cursors` | Define multiple cursors (see "Multiple cursors"). |
| `select-leaf` | Show the selected leaf type (for example the Explorer) in the current pane. |
| `go-install-tools` | In Go buffers: install or update gopls, dlv, staticcheck, gotests, impl, and goplay in the terminal. |
| `javascript-install-tools` | In JavaScript buffers: install or update typescript and typescript-language-server with `npm install -g` in the terminal. |
| `typescript-install-tools` | In TypeScript and TSX buffers: the same as `javascript-install-tools`. |
| `css-install-tools` | In CSS buffers (`scss-install-tools` in SCSS buffers): install or update vscode-langservers-extracted (vscode-css-language-server) with `npm install -g` in the terminal. |
| `! COMMAND` | Run a shell command and insert its standard output at the cursor. |
| `\| COMMAND` | Send the region between the mark and cursor to a shell command and replace the region with its standard output. |

For example, select a region by setting the mark with `C-space` and moving the cursor, then run `ESC-x | sort -u`. A failed command or a successful command with no output leaves the region unchanged.

### Files changed on disk

ge looks at the file of the active editor every 2 seconds. When another program changed it, ge asks `Reload it? (i: stop watching) [y/n/i]`:

| Key | Action |
|---|---|
| `y` | Reload the file (unsaved changes are discarded) |
| `n` | Keep the buffer; ge asks again when the file changes once more |
| `i` | Stop watching the file for this buffer until it is closed. The state mark shows `~-` (`~*` when modified) instead of `--` (`**`). `ESC-x disk-watch` watches it again |

Saving still checks the file: when it was changed on disk after it was read, ge asks before overwriting it, also when it is not watched. A file deleted on disk is marked `DD`; for a buffer that is not watched, ge does not stop to tell it.

## List of Keybindings

### Basic

| Key | Function |
|---|---|
| `C-g` | Universal cancel button |
| `C-x C-c` | Quit ge |
| `C-x C-s` | Save file (may prompt) |
| `C-x s` | Save all writable buffers |
| `C-x C-w` | Save file as (prompt) |
| `C-x C-q` | Toggle the buffer read-only state |
| `C-x C-f` | Open file |
| `C-x p` | Switch workspace / RootTree (workspace and RootTree names appear in aligned columns; workspaces that share a name are shown with their folders, `a/ge`) |
| `M-g` (`Alt+g`) | Go to line (prompt) |
| `C-/` | Undo |
| `C-x /` | Enter redo mode; press `/` to repeat redo, `C-g` to exit |
| `C-c v` | Toggle embedded images between inline display and their source references |
| `C-c .`, `C-c ,`, `C-c /` | Zoom the image at the cursor in, out, or back to its initial size |

Find file (`C-x C-f`) starts with the directory of the last file opened through
Find file in the current workspace. Before one is opened, it uses the active
file directory, then the workspace's first directory, then the current working
directory. The starting path ends with a separator, so the next text narrows
entries in that directory. The home
directory is displayed as `~`; `~user` names another user's home directory.
Prefix a tilde with a backslash (for example `\~notes`) to open a name that
literally starts with `~`. Completion includes hidden entries when typing `.`
or `..`. In the prompt, `Tab` completes with the selected candidate, `Enter` opens
it, and `M-Enter` opens the path as typed (a new file `foo` even while `foobar`
is listed).

### View and buffer operations

| Key | Function |
|---|---|
| `C-x w` | View operations mode |
| `C-c <left>` `C-c <right>` | Make the active view narrower / wider (`shrink-window-horizontally`, `enlarge-window-horizontally`) and enter the window size mode: the arrow keys alone go on resizing, any other key leaves the mode and is handled as usual |
| `C-c <down>` `C-c <up>` | Make the active view shorter / taller (`shrink-window`, `enlarge-window`) and enter the window size mode |
| `C-x 0` | Kill active view |
| `C-x 1` | Kill all other editor views (views of other types, such as the Explorer, stay) |
| `C-x 2` | Split active view vertically |
| `C-x 5` | Split active view horizontally |
| `C-x 8` | Switch the split direction of the active view |
| `C-x 9` | Toggle maximize active view |
| `C-x o`, `[F7]` | Cycle through views |
| `[F5]` | Switch to the next workspace |
| `[F6]` | Switch to the next RootTree in the current workspace |
| `[F1]` | Show the language server's documentation for the symbol, or image information when on an embedded image. In the viewer, `C-SPC` sets or clears its local mark, `M-w` copies the region, and `Enter` or `F1` closes it |
| `[F2]` | Rename the symbol through the language server, after reviewing and confirming the proposed edits |
| `[F3]` | Complete the identifier at the cursor using the language server |
| `[F12]` | Go to the symbol definition through the language server (`lsp-goto-definition`) |
| `Alt+]` | Go to the matching bracket when the language supports it |
| `Alt+;` | Toggle comments on the lines between the mark and cursor |
| `Alt+o` | Open the URL at the cursor; copies it to the kill buffer if no system opener is available |
| `[F4]` | Select the word at the cursor; press again to change its case |
| `Alt+F4` | Select the region between mark and cursor for case conversion |
| `Alt+z` | Open an interactive shell in the current file's directory |
| `[F8]` | Open an interactive shell in the directory of the current workspace |
| `C-x C-o` | Switch view: press the label shown on a view to select it (`h`, `v`, `k` also work); `C-g` quits |
| `C-x C-b` | Switch buffer in the active view (prompt). The open buffers come first, then the closed buffers (the files that were open but not shown when ge quit or a workspace was closed), each group most recently used first, with each file name and its directory. Which buffers are listed is the scope of the list: `\|current` (the default, also in the default workspace) lists those of the current workspace, `\|workspaces` those of every open workspace but the default one, `\|all` those of every open workspace; a buffer of no workspace is listed when its path is in the scope. `\|dirty` shows only the open buffers with unsaved changes (again: all of them). Type a term and press `Enter`; `Tab` completes it. With a scope other than `\|current`, a `[workspace]` column shows the workspaces of each buffer (`-` for none). A state mark shows whether a buffer is modified, read-only, or deleted on disk (a closed buffer has a blank second character). `Enter` switches to an open buffer or opens a closed one again (a closed file that is gone is removed from the list); `Delete` / `C-d` closes the selected open buffer of this workspace or of no workspace (after `y/n`), only tells about one of another workspace, and removes a closed one from the list |
| `C-x k` | Close the buffer in this workspace; panes here return to their previous buffers, while other workspaces keep showing it |

### Workspace / RootTree switch menu

| Key | Function |
|---|---|
| `C-n`, `Down` | Move selection down |
| `C-p`, `Up` | Move selection up |
| `Home` | Select first entry |
| `End` | Select last entry |
| `Enter` | Switch to selected workspace / RootTree |
| `Insert` | Create a RootTree in the selected workspace |
| `Delete`, `C-d` | Delete selected RootTree (confirmation) |
| `M-Insert` | Create workspace |
| `M-Delete` | Save and close the workspace of the selected row (confirmation); `workspace-open` opens it again |

### View operations mode

| Key | Function |
|---|---|
| `v` | Split active view vertically |
| `h` | Split active view horizontally |
| `k` | Kill active view |
| `t` | Insert view at the top |
| `r` | Insert view at the right |
| `b` | Insert view at the bottom |
| `l` | Insert view at the left |
| `s` | Switch split direction |
| `C-f`, `Right` | Expand/shrink active view to the right |
| `C-b`, `Left` | Expand/shrink active view to the left |
| `C-n`, `Down` | Expand/shrink active view to the bottom |
| `C-p`, `Up` | Expand/shrink active view to the top |
| `1`, `2`, ..., `a`, `c`, ... | Select the view with that label |
| `C-g` | Quit the mode |

### Cursor movement and text editing

| Key | Function |
|---|---|
| `C-f`, `Right` | Move cursor one character forward |
| `C-n`, `Down` | Move cursor to the next line |
| `C-p`, `Up` | Move cursor to the previous line |
| `Shift-Left` | Move cursor one word backward |
| `C-b`, `Left` | Move cursor one character backward |
| `Shift-Right` | Move cursor one word forward |
| `C-e` | Move cursor to the end of the logical line |
| `End` | Move cursor to the end of the line |
| `C-a` | Move cursor to the beginning of the logical line |
| `Home` | Move cursor to the beginning of the line |
| `C-v`, `PageDown` | Move view forward by half a screen |
| `M-v`, `PageUp` | Move view backward by half a screen |
| `ESC >` | Move cursor to the end of the file |
| `ESC <` | Move cursor to the beginning of the file |
| `C-l` | Redraw the screen and center view on the line containing the cursor |
| `C-m`, `Enter` | Insert a newline and auto-indent |
| `C-j` | Insert a newline |
| `C-h`, `Backspace` | Delete one character backward |
| `C-d`, `Delete` | Delete one character in place |
| `Shift-Backspace`, `M-Backspace` | Delete one word backward |
| `Shift-Delete`, `M-Delete` | Delete one word forward |
| `Tab` | Insert a tab |
| `C-k` | Kill line |
| `C-u` | Kill line backward |

### Search and replace

| Key | Function |
|---|---|
| `C-s`, `C-r` | Open the search form. Results of earlier searches remain and the new results overlap them; the `Initialize` option of the form clears them |

The form has a row of options (`Options: □Replace, ▣Match Case, □Whole word, □Use Regex, Initialize`) and the fields `Search` and `Replace` (the latter only while Replace is on). Both fields may have several rows. The results are updated as you type and stay after the form closes. `Enter` (or `C-j`) types a newline in a field. The form opens as it was left: the texts of `Search` and `Replace`, Replace on or off, and the conditions (Match Case, Whole word, Use Regex); the text is searched for again at once (the same results of the last search are refreshed, not overlapped). The search form of the explorer does the same with its fields, and keeps the result tree that is shown when it is of the same search. Its option row has `Scope: current` (current workspace / all workspaces) instead of `Initialize`.

| Key (in the form) | Function |
|---|---|
| `Tab`, `S-Tab` | Move the focus: `Search` → `Replace` (while Replace is on) → the option row → `Search` (`S-Tab` the other way) |
| `Left`, `Right` (`C-b`, `C-f`) | On the option row: choose an option |
| `Space` | On the option row: switch the chosen option (`Replace`, `Match Case`, `Whole word`, `Use Regex`); on `Initialize`, clear all search results and search the text again |
| `C-s` | Move to next match |
| `C-r` | Move to previous match |
| `M-Enter` | With Replace: replace this match and go to the next |
| `M-a` | With Replace: replace all matches (one undo step), then finish |
| `M-p` | Bring the older text of the history of this field (what was searched for, or what was replaced with) |
| `M-n` | Bring the newer text of the history of this field; after the newest, what you had typed |
| `C-g` | Close the form; the results stay |

The history is kept for the next time (`search_history.json` in the state directory, next to the ESC x history). What is searched for is recorded when you go to a match (`C-s`, `C-r`), replace, or the form is closed; what is replaced with is recorded when you replace. Each text is recorded as typed, including blanks at its ends and an empty replacement.

### Mark and region operations

| Key | Function |
|---|---|
| `C-@`, `C-Space` | Set a mark at the cursor, or unset it if one is already there |
| `C-x C-x` | Swap cursor and mark locations |
| `M-u` (`Alt+u`) | Open the Mark list (each file is shown with the folder above it, `ge/main.go`, or `~/` for the home directory); Enter jumps in the current context, while `Alt+Enter` restores the workspace and RootTree when possible. `Delete` or `C-d` removes the selected mark; `\|all`, `\|workspaces`, `\|current` change the scope, and `Tab` completes a `\|` term |
| `C-w` | Kill region between cursor and mark |
| `ESC-w`, `M-w` | Copy region between cursor and mark |
| `C-y` | Yank (paste) previously killed or copied text |
| `C-x i` | Yank (paste) from clipboard text |
| `C-x >` | Indent region (lines between the cursor and the mark)  |
| `C-x <` | Outdent region (lines between the cursor and the mark) |

### Advanced

| Key | Function |
|---|---|
| `M-p` (`Alt+p`) | Quick open: type to narrow a list of the files under the directories of the workspace and the open files outside of them (the recently opened files are not listed: see `recent-open`), and press Enter to open one in the current pane. Open buffers show a state mark for modified, read-only, or deleted files. The text after the last `/` is the file name, the text before it the directory just above the file: `ge/main.go` is `main.go` in a directory `ge`, and a directory called exactly `ge` comes before one that only contains it (`gecore`). The input matches the file name, a part of it, or the starts of its words (`mf` for `mark_format.go`, `mw` for `MainWindow.go`); characters that are only scattered in the name do not match (`main` does not match `excommand_codeaction.go`). Start the input with `@` to list the definitions (symbols from the language server) of the current file and of the open files of the same file type, and press Enter to move to one; a mark is left where the cursor was |
| `C-x =` | Show information about the character under the cursor |
| `C-x I` | Insert date |
| `C-z` | Suspend |
| `ESC-x` | Execute extended command |
| `M-p`, `M-n` (in the `ESC-x` prompt) | Older / newer entry of the command history |
| `Delete`, `C-d` (in the `ESC-x` prompt) | While the history is listed, remove the selected entry |

Language server operations are also available as `ESC-x` commands; see
[Language Server Protocol](#language-server-protocol).

### Folding

A range that the language knows (a function or a type of Go, a section of
Markdown: the ranges of Sticky Scroll) can be folded: its rows are hidden
behind its first row, which is shown with `...` after it. Every pane folds on
its own, and keeps its folds while it shows another buffer for a while (they
are dropped if the buffer changed in the meantime). The cursor goes over
folded rows; a search, a jump or an edit that brings it into a folded range
opens the range. The multiple cursors open every range.

| Key | Command | Function |
|---|---|---|
| `C-c @ C-c` | `fold-toggle` | Fold the range at the cursor, or open it |
| `C-c @ C-h` | `fold-hide` | Fold the range at the cursor |
| `C-c @ C-s` | `fold-show` | Open the range at the cursor and the ranges in it |
| `C-c @ C-t` | `fold-hide-all` | Fold every outermost range |
| `C-c @ C-a` | `fold-show-all` | Open every range |
| `C-c @ 1` ... `9` | `fold-level N` | Show the ranges down to level N; fold the ranges of level N |

The range at the cursor is the range whose first row is the cursor's row, else
the innermost range the cursor is in.

### Org mode

Org files (`.org`) are colored (headlines by level, TODO keywords, priority,
tags, timestamps, planning lines, drawers, blocks, lists, tables, emphasis,
links), Sticky Scroll keeps their headlines, and their headlines, drawers and
blocks fold. The TODO keywords of `#+TODO:` are used; `#+STARTUP:` folds the
file when it is opened (`overview`, `content`, `show2levels` ...,
`showall`, `showeverything`: the default). A file whose `#+STARTUP:` has one
of these words is always opened so, not with the folds it was left with (see
Cursor positions); the cursor position is restored, and the ranges that hide
it are opened.

| Key | Function |
|---|---|
| `Tab` (on a headline) | Cycle the subtree: FOLDED, CHILDREN, SUBTREE |
| `S-Tab` | Cycle the file: OVERVIEW, CONTENTS, SHOW ALL |
| `C-c C-n` / `C-c C-p` | Next / previous visible headline |
| `C-c C-f` / `C-c C-b` | Next / previous headline of the same level |
| `C-c C-u` | Up to the parent headline |
| `M-Left` / `M-Right` | Promote / demote the headline. In a list: outdent / indent the item (its text aligned with the item before) |
| `M-S-Left` / `M-S-Right` | Promote / demote the subtree. In a list: the item with its children |
| `M-Up` / `M-Down` | Move the subtree before / after its sibling (it stays folded). In a list: the item with its children |
| `M-RET` | A new headline after the subtree, at its level. In a list: a new item after the item (the next number; a checkbox when the item has one) |
| `M-S-RET` | The same, with the first TODO keyword; in a list, with a checkbox |
| `C-c C-c` | On a checkbox item: check / uncheck it. On another item: renumber the list and update the statistics. On a headline: set the tags. In a table: align it. On `#+TBLFM:`: compute the formulas |
| `C-c *` | In a table: compute its formulas |
| `Tab` / `S-Tab` (in a table) | Align the table and go to the next / previous cell (after the last cell: a new row) |
| `RET` (in a table) | Align the table and go to the same cell of the next row (after the last row: a new row) |
| `C-c C-t` | Cycle the TODO keyword (the keywords of `#+TODO:`, then none) |
| `S-Up` / `S-Down` | On a timestamp: change the year, month, day, hour or minutes (by 5) under the cursor. On a headline: raise / lower the priority (none, B, A / C, none) |
| `C-c ,` | Set the priority (A-C; nothing removes it) |
| `C-c C-q` | Set the tags (`a:b` or `a b`); they are aligned to column 77 |
| `C-c C-s` / `C-c C-d` | Set SCHEDULED / DEADLINE of the entry: `2026-12-10`, `12-10`, `today`, `tomorrow`, `+3d`, `+2w`, `+1m`, `fri`, with an optional time (`fri 10:00`). Nothing removes it |
| `C-c C-x p` | Set a property of the entry (the drawer is made under the headline); an empty value removes it |
| `C-c C-o`, `M-o` | Follow the link at the cursor (below). `M-o` off a link opens a URL as in any file |
| `C-c C-l` | Insert a link at the cursor, or change the link the cursor is on (target, then description) |

Links are `[[target]]` or `[[target][description]]`, and plain URLs:

- `https://...`, `mailto:...`, `doi:...`: opened by the system (`xdg-open`, `open`)
- `file:notes.org`, `./a.txt`, `/abs/path`, `~/x.org`: opened in the pane, relative
  to the directory of the file; `::*Heading`, `::#id`, `::42` (a line), `::text`
  after the path go to that place
- `*Heading` (a headline title), `#id` (a CUSTOM_ID property), `target`
  (`<<target>>`, `#+NAME: target`, a headline, the first line with the text):
  a place in the file

A mark is left where the cursor was, to come back.

As in Org, a link shows only its description (`[[target][description]]`) or
its target (`[[target]]`): the brackets and the target are hidden, except on
the row of the cursor, which is shown as it is written so that it can be
edited. `ESC x org-toggle-link-display` shows the links as they are written
(in that pane), and again only their descriptions.

Lists are `- `, `+ `, `1. `, `1) ` items, with the checkboxes `[ ]`, `[X]`,
`[-]`. The ordered lists are renumbered when they change. A checkbox item with
checkbox children is `[X]` when all of them are checked, `[ ]` when none is,
`[-]` else; the cookies `[n/m]` and `[n%]` of an item count its children's
checkboxes, and those of a headline the checkboxes of its text, or else its
child headlines with a TODO keyword that are done.

Tables are `| a | b |` rows and `|---+---|` rules. Aligning makes every cell of
a column as wide as the widest (display width: CJK characters take two
columns), puts the columns that are mostly numbers on the right, and draws a
rule typed as `|-` across the table.

`#+TBLFM:` lines under a table hold its formulas; `C-c C-c` on them (or `C-c *`
in the table) computes them and aligns the table. Column formulas (`$4=$2*$3`)
fill the rows below the first rule; field formulas (`@>$4=vsum(@I..@II-1)`)
come after them. References: `@N`, `@<`, `@>`, `@-1`, `@I`, `@II` for rows (the
rules are not counted), `$N`, `$<`, `$>`, `$-1` for columns; ranges `A..B` in
`vsum`, `vmean`, `vmin`, `vmax`, `vcount`; `abs`, `sqrt`, `exp`, `ln`, `floor`,
`ceil`, `round(x, n)`, `min`, `max`; `+ - * / ^`. A format follows `;`
(`%.2f`, `%d`, `f2`). An empty field is 0; what is not a number gives `#ERROR`.

`ESC x org-export-markdown` and `ESC x org-export-html` write the file (as it
is in the buffer) beside it, as `FILE.md` (GitHub flavored Markdown: tables,
task lists) or `FILE.html` (a page). They export the headlines with their TODO
keywords (and their tags in HTML), the text with its emphasis and links, the
lists, tables, source and example blocks, quotes and fixed-width lines;
`#+TITLE:` becomes the title (`#+AUTHOR:`, `#+DATE:` under it). They leave out
the comments, planning lines, drawers and properties, the subtrees tagged
`:noexport:`, the headlines that begin with `COMMENT`, and the
`#+BEGIN_EXPORT` blocks of the other format. A link to an `.org` file points to
its exported file; a link to a headline, a `CUSTOM_ID` or a `<<target>>` to
its anchor; a link to a picture without a description is the picture.

`ESC x org-agenda` lists the entries of the Org files for the week from today:
their timestamps (repeaters like `+1w` repeated), SCHEDULED and DEADLINE on
their days, and on today the deadlines that come within 14 days (or the `-Nd`
of their timestamp) and what is late (`Sched. 3x:`, `2 d. ago:`). `ESC x
org-todo-list` lists the entries with a TODO keyword that is not done. Type to
filter the list; Enter opens the file at the entry (a mark is left where the
cursor was). The Org files are those under the directories of the workspace's
scope for `agenda` (the current workspace by default; `ESC x
workspace-set-scope`), and the Org files that are open, wherever they are
(also when none is in the scope, and when one is not saved yet); an open file
is read from its buffer.

The export follows the settings of the file, with the defaults of Org:
`#+OPTIONS:` `toc:` (a table of contents; `t`, `nil` or a depth), `num:` (section
numbers), `H:` (the levels that are headlines, 3; deeper ones are list items),
`todo:`, `tags:`, `pri:` (nil), `p:` (the planning lines, nil), `prop:` (the
property drawers, nil), `author:`, `date:`, `title:`, `*:` (emphasis);
`#+SELECT_TAGS:` (`export`: when a headline has one, only those subtrees) and
`#+EXCLUDE_TAGS:` (`noexport`). In Markdown the links to headlines point to
the anchors GitHub makes from their text.

`Tab` elsewhere and the folding keys (`C-c @ ...`) work as in any file.
Org files are indented with spaces, with tabs of 8 columns.

### Multiple cursors

Start with `ESC-x multiple-cursors`. While defining, the other keys move the real cursor as usual.

| Key | Function |
|---|---|
| `Space` | Set or unset a cursor at the real cursor (defining) |
| `Enter` | Finish defining: only the multiple cursors are shown, and typing, `Enter`, `C-j`, `Backspace`, `C-h`, `Delete`, `C-d`, `C-k`, `C-u`, `C-y`, and `Tab` act at every cursor. The cursor movement keys (`C-f`, `C-b`, `C-n`, `C-p`, `C-a`, `C-e`, arrows, `Home`, `End`) move all cursors |
| `C-g` | Leave the mode and discard the cursors |

### Explorer leaf

| Key | Function |
|---|---|
| `C-n`, `Down` / `C-p`, `Up` | Move selection down / up |
| `C-v`, `PageDown` / `M-v`, `PageUp` | Move one page down / up |
| `Home`, `ESC <` / `End`, `ESC >` | Select first / last entry |
| `Enter` | Activate the selected entry. With `\|errors` / `\|warnings` in the Files mode: on a file row, fold or unfold its diagnostic rows; on a diagnostic row, open the file at that place |
| `Backspace`, `C-h` | Delete one character of the filter |
| `C-u` | Clear the filter |
| `C-l` | Reload |
| `Tab` | Switch to the next mode |
| `Delete` | Files mode: delete the selected file or directory after `y/n`. It is moved to the trash when possible; otherwise it asks again before deleting it permanently. Workspace directories are not deleted |
| `Insert` | Files mode: ask for a name and create a file in the selected directory (or next to the selected file). `sub/name` makes the directories too; a name ending with `/` makes a directory |
| `C-w` | Copy the full path of the selected entry to the kill buffer (Files and Search modes) |
| `+` / `-` | Search mode: unfold / fold the selected row of the result tree; `-` on a folded row goes to its parent. In the other modes they are typed into the filter |
| `C-s` | Open the search form of the explorer (switching to the Search mode with `Tab` opens it too) |
| `C-x k` | Close the Explorer pane when another pane remains |

In Files mode, type attribute terms such as `|modified`, `|untracked`, `|changed`, `|open`, `|dirty`, `|marked`, `|errors`, or `|warnings` to filter by row attributes. Terms separated by spaces are combined; comma-separated names in one term are alternatives. `|` names are described in the echo line while typing. `|deleted` lists Git-deleted files that are no longer on disk; activating one explains how to restore it.

### Keyboard macros

| Key | Function |
|---|---|
| `C-x (` | Start keyboard macro recording |
| `C-x )` | Stop keyboard macro recording |
| `C-x e` | Enter keyboard macro mode: each `e` runs the recorded macro; `C-g` quits |

## Function Keys on Editorleaf

| Key | Function |
|---|---|
| `C-x o`, `[F7]` | Cycle through views |
| `[F5]` | Switch to the next workspace |
| `[F6]` | Switch to the next RootTree in the current workspace |
| `[F1]` | Show the language server's documentation for the symbol, or image information when on an embedded image (`Enter` or `F1` closes the viewer) |
| `[F2]` | Rename the symbol through the language server, after reviewing and confirming the proposed edits |
| `[F3]` | Complete the identifier at the cursor using the language server |
| `[F4]` | Select the word at the cursor; press again to change its case |
| `Alt+z` | Open an interactive shell in the current file's directory |
| `[F8]` | Open an interactive shell in the directory of the current workspace |
| `[Alt+F4]` | Select text between the mark and cursor, then use `[F4]` to change its case |
| `Delete`, `C-d`, `C-w` (during case selection) | Delete the selection and leave it in the kill buffer |
| `Alt+]` | Move to the matching bracket, skipping brackets in code comments and strings when supported by the language mode |
| `Alt+;` | Toggle comments on the lines between the mark and cursor |
| `Alt+o` | Open the URL at the cursor; copies it to the kill buffer if no system opener is available |
| `lsp-goto-definition`, `[F12]` | Jump to the symbol's definition. |

## Remote Control

`ge-remote` controls a running editor instance from the command line. It can
open files, switch workspaces and RootTrees, list running instances, and read
or write the active buffer through standard input and output. Run
`ge-remote --help` for options and examples.

## Components

The editor is designed with a modular package structure.

- `editorleaf` — editor UI and view handling
- `explorerleaf` — Explorer pane: file list and mode switching
- `ge` — entry point and key definitions
- `gelog` — logging
- `gecore` — core editor logic and text processing
- `keychord` — keyboard input and key sequences
- `language` — language and file-type-specific support
- `locale` — localization support
- `theme` — theme management
- `utils` — shared helper utilities

## Development

```bash
git clone https://github.com/ge-editor/ge
cd ge
make
```

Known good version:

```text
github.com/gdamore/tcell/v3 v3.5.0
```

## Screenshot

![Screenshot](./docs/screenshot.png)

## Acknowledgements

ge was originally inspired by [godit](https://github.com/nsf/godit) .

## License

This project is licensed under the MIT License.
