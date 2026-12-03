# ge - Text Editor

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

> **Note:** This project is currently in beta. It may experience bugs, crashes, or other issues.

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

The diagram illustrates the concepts; Explorer is currently in implementation testing.

## Features

### Editing

- Emacs-like text editor experience
- Basic text editing capabilities
- Undo and redo
- Syntax highlighting:
  - Go
  - JavaScript (`.js`, `.mjs`, `.cjs`, `.jsx`)
  - Markdown (without inline elements)
- Search prompt with interactive searching
- Find file starts in the directory most recently used by that workspace, displays the home directory as `~`, and expands `~` and `~user` when opening files
- Match brackets, toggle comments on the marked region, and open URLs from the editor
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
- Save and restore per-file cursor positions when buffers are closed and reopened
- Commands to save and rename workspaces and RootTrees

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
make sure it is on `PATH` to use these features for Go files. JavaScript mode
uses `typescript-language-server` (with `typescript`); `ESC-x
javascript-install-tools` installs both with npm. A JavaScript project root is
found by `tsconfig.json`, `jsconfig.json` or `package.json` (as well as
`go.mod` and `.git`). JavaScript is not formatted before saving; format with
the language server (`lsp-format`). Servers are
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
| `lsp-code-action-quickfix` | List and apply code actions for the cursor or selected region. |

Language servers may not implement every operation. Multi-file edits are
validated and shown for confirmation before application; applied edits remain
unsaved and can be undone through the normal buffer undo history.

The editor also binds `F1` to the hover viewer, `F2` to rename the symbol
(after checking that rename is available), and `F3` to LSP completion. `F5`
and `Alt+z` open an interactive shell in the directory of the current file.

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

- Add automatic language-server completion with a filterable candidate list and inline documentation.
- Add Explorer file creation, trash-aware deletion, and copying of selected paths; add file-name matching to the Explorer search.
- Add workspace and RootTree creation/deletion from the switch menu, with confirmation for destructive actions.
- Improve workspace startup from a directory by offering its saved workspace file, and keep directory workspaces separate from the default workspace.
- Add JavaScript syntax highlighting and Language Server Protocol support through `typescript-language-server`, including a command to install its tools.
- Make buffer closing workspace-specific: other workspaces that show the same buffer keep it, and each workspace returns to its own previous buffer or an unnamed buffer.
- Start Find file in the directory last opened through Find file in that workspace; show file names with their directories in the buffer list.
- Simplify the workspace switch menu to aligned workspace and RootTree names.
- Add `--exe-name` to choose the name used for settings, state, and log files.
- Add Language Server Protocol support (hover, go to definition, completion, references, rename, symbols, formatting, code actions, diagnostics), starting with `gopls` for Go.
- Rework search into a multi-line form with Replace, Match Case, Whole word, and Regex options. Results follow edits, stay after the search ends, and replace-all is a single undo step.
- Add multiple cursors (`ESC-x multiple-cursors`).
- Add a PathScope (`all`, `workspaces`, `current`) to limit the Mark list, the recent-file list and the explorer's file list and search, with `workspace-set-scope` to save it per workspace.
- Add `recent-open` to reopen recently opened files.
- Detect files changed on disk by other programs, with `reload-file` and a confirmation before overwriting.
- Show the cursor row, marks, and trailing whitespace with background colors instead of an underline. Show the state and keys of a mode in the echo line.
- Add indent and outdent of a region (`C-x >`, `C-x <`) and word deletion (`Shift-Backspace`, `Shift-Delete`).
- Add `C-x C-o` to switch views by label, and list buffers most recently used first.
- Add `go-install-tools` for Go buffers and an interactive shell that keeps your shell's startup files.
- Add bracket matching, comment-region toggling, URL opening, and deletion of case selections.
- Improve Find file completion for `.` and `..`, start it in the current directory, and support home-directory paths.
- Explorer leaf is in the implementation testing phase.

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

**Additional features**

- Limited Org-mode support
- Explorer leaf

### Not Planned (Currently)

The following features are not currently planned:

- **Macro Language**
  - Keyboard macro recording and playback are already supported.
- **Plugin System**
  - Custom functionality can be implemented directly in the `ge` package using `keyset_foo.go` files, including features that might otherwise be provided by a macro language or plugin system.
- **Built-in Terminal**
  - Can be implemented as an additional leaf.
- **Code Folding**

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
| `git-hunk-show` | Show the source of the commit in the minibuffer. In it, `w` copies it, `r` puts it back, `q` or Enter closes it. |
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
ge DIR                           # Load DIR/<dirname>.ge-workspace after a y/n, if it exists
```

### Workspace files

- `--work FILE` (or `--work=FILE`) loads `FILE`. With several `--work` options, the first one is displayed.
- Every workspace is saved automatically: ge checks them every 5 seconds, writes only files for workspaces that changed, and saves once more when quitting. A workspace loaded with `--work` is saved back to its file.
- The default workspace is saved to `default.ge-workspace` in the state directory (`~/.local/state/ge/` on Linux, next to `marks.json`). Without `--default-work`, the saved file is not read, but a normal start still replaces it, so `--default-work` restores the last session.
- `ge DIR` (a directory argument, without `--work` and `--default-work`): if `DIR/<dirname>.ge-workspace` exists (for `ge .` in `~/go/hyo`, `hyo.ge-workspace`), ge asks `[y/n]` whether to load it. Without the file, or after `n`, the workspace is named after the directory (`hyo.main`) as before, but it is not the default workspace: `default.ge-workspace` is left alone, and its file is undecided like that of a workspace created in the switch menu (see below). `ge` and `ge FILE` still use the default workspace.
- A workspace created in the switch menu has no file yet. It is saved to `workspaces/<name>.ge-workspace` in the state directory (the name is URL-escaped). When quitting, ge asks for the file of every workspace whose file was not chosen, like `C-x C-w` does for a buffer; empty input keeps the state-directory file. `.ge-workspace` is appended when the name does not end with it, including for `--work`.

### Names

- A workspace and one of its RootTrees are written as `workspace-name.roottreename`. Neither name may contain a `.`.
- Two workspaces may have the same name only when both have a file and the files differ. A RootTree name must be unique within its workspace.

### Workspace commands

Use `ESC-x` to run these commands:

- `workspace-save [FILE]` saves the current workspace, to `FILE` if given (an existing file is only overwritten after a y/n confirmation). Without `FILE`, it saves to the workspace's current file; if none was chosen yet, ge asks for one.
- `workspace-set-scope [FEATURE] [all|workspaces|current|inherit]` shows or sets the PathScope of the current workspace (see "Mark list scope"). `workspace-set-scope current` sets the default of the workspace, `workspace-set-scope mark all` sets one feature, and `inherit` removes an entry. The setting is saved in the workspace file.
- `workspace-or-roottree-rename [TARGET] [NEWNAME]` renames a workspace (`TARGET` is `workspace-name`) or a RootTree (`workspace-name.roottreename`). Without `NEWNAME`, ge asks for it, starting from the old name. Without `TARGET`, it renames the current workspace. When several workspaces have the name, the current one is used.
- Files given on the command line are not part of the restored layout: the first one is opened in the active view.

### Cursor positions

For regular files, ge saves the cursor position when a buffer is closed and restores it when the file is opened again. When a workspace is restored, its saved cursor positions take precedence for files in its layout. A `+LINE` or `+LINE:COLUMN` command-line position sets the starting position for the file opened from that command-line argument.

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
| `all` | every mark (the default) |
| `workspaces` | marks of the open workspaces, except the default one |
| `current` | marks of the current workspace |

A workspace without directories (ge started as `ge file.go`, without a directory) has the working directory of ge as its directory in a scope. `recent-open` (feature `recent`) works the same way, by the directory of the file. The explorer's file list (`files`) and search (`search`) list or search the directories of the scope; there `all` is every open workspace, the default one included (see `explorerleaf/README.md`).

The echo line shows the state while the list is open, for example `scope: current  12/48` (12 marks are in the scope, 48 marks exist). Change the scope for this list only by typing it in the filter input and pressing Enter: `|all`, `|workspaces` or `|current` (`|a`, `|w` and `|c` also work, and Tab completes). The filter text is cleared by the command. To filter by text that starts with `|`, write `\|` first. The change ends when the list closes. To keep a scope, set it with the `workspace-set-scope` command.


Use `ESC-x` to run an extended command. Type a command name and press Enter; commands with completions show matching choices as you type.

| Command | Function |
|---|---|
| `language NAME` | Set the active buffer's language mode. Press Enter after `language` to browse available modes, or type a mode name. |
| `reload-file` | Reload the file from disk, replacing the buffer. |
| `shell` | Open an interactive shell in the directory of the current file. |
| `recent-open` | Choose a recently opened file from a list. In the filter, `\|all`, `\|workspaces`, `\|current` change the scope. |
| `multiple-cursors` | Define multiple cursors (see "Multiple cursors"). |
| `select-leaf` | Show the selected leaf type (for example the Explorer) in the current pane. |
| `go-install-tools` | In Go buffers: install or update gopls, dlv, staticcheck, gotests, impl, and goplay in the terminal. |
| `javascript-install-tools` | In JavaScript buffers: install or update typescript and typescript-language-server with `npm install -g` in the terminal. |
| `! COMMAND` | Run a shell command and insert its standard output at the cursor. |
| `\| COMMAND` | Send the region between the mark and cursor to a shell command and replace the region with its standard output. |

For example, select a region by setting the mark with `C-space` and moving the cursor, then run `ESC-x | sort -u`. A failed command or a successful command with no output leaves the region unchanged.

## List of Keybindings

### Basic

| Key | Function |
|---|---|
| `C-g` | Universal cancel button |
| `C-x C-c` | Quit ge |
| `C-x C-s` | Save file (may prompt) |
| `C-x C-w` | Save file as (prompt) |
| `C-x C-f` | Open file |
| `C-x p` | Switch workspace / RootTree (workspace and RootTree names appear in aligned columns) |
| `M-g` (`Alt+g`) | Go to line (prompt) |
| `C-/` | Undo |
| `C-x /` | Enter redo mode; press `/` to repeat redo, `C-g` to exit |

Find file (`C-x C-f`) starts with the directory of the last file opened through
Find file in the current workspace. Before one is opened, it uses the active
file directory, then the workspace’s first directory, then the current working
directory. The starting path ends with a separator, so the next text narrows
entries in that directory. The home
directory is displayed as `~`; `~user` names another user's home directory.
Prefix a tilde with a backslash (for example `\~notes`) to open a name that
literally starts with `~`. Completion includes hidden entries when typing `.`
or `..`.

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
| `C-x o`, `[F6]` | Cycle through views |
| `[F1]` | Show the language server's documentation for the symbol at the cursor in a scrollable minibuffer viewer |
| `[F2]` | Rename the symbol through the language server, after reviewing and confirming the proposed edits |
| `[F3]` | Complete the identifier at the cursor using the language server |
| `[F5]`, `Alt+z` | Open an interactive shell in the current file's directory |
| `C-x C-o` | Switch view: press the label shown on a view to select it (`h`, `v`, `k` also work); `C-g` quits |
| `C-x C-b` | Switch buffer in the active view (prompt). The buffers are listed most recently used first, with each file name and its directory |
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
| `M-Delete` | Delete selected workspace (confirmation) |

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
| `C-s` | Open the search form. If results of earlier searches remain, ge first asks whether to clear them `[y/n]`; otherwise the new results overlap the old ones |

The form has the fields `Search` and `Replace` (the latter only while Replace is on). Both may have several rows. The results are updated as you type and stay after the form closes. `Enter` types a newline in a field.

| Key (in the form) | Function |
|---|---|
| `Tab` | Move to the other field |
| `M-r` | Toggle Replace |
| `M-c` | Toggle Match Case |
| `M-w` | Toggle Whole word |
| `M-x` | Toggle Use Regex |
| `C-s` | Move to next match |
| `C-r` | Move to previous match |
| `M-Enter` | Without Replace: finish the search. With Replace: replace this match and go to the next |
| `M-a` | With Replace: replace all matches (one undo step), then finish |
| `M-p` | Bring the older text of the history of this field (what was searched for, or what was replaced with) |
| `M-n` | Bring the newer text of the history of this field; after the newest, what you had typed |
| `C-g` | Cancel |

The history is kept for the next time (`search_history.json` in the state directory, next to the ESC x history). What is searched for is recorded when you go to a match (`C-s`, `C-r`), replace, finish with `M-Enter`, or the form is closed; what is replaced with is recorded when you replace. Each text is recorded as typed, including blanks at its ends and an empty replacement.

### Mark and region operations

| Key | Function |
|---|---|
| `C-@`, `C-Space` | Set a mark at the cursor, or unset it if one is already there |
| `C-x C-x` | Swap cursor and mark locations |
| `M-u` (`Alt+u`) | Open the Mark list (each file is shown with the folder above it, `ge/main.go`, or `~/` for the home directory); Enter jumps in the current context, while `Alt+Enter` restores the workspace and RootTree when possible. `Delete` or `C-d` removes the selected mark; `\|all`, `\|workspaces`, `\|current` change the scope |
| `C-w` | Kill region between cursor and mark |
| `ESC-w`, `M-w` | Copy region between cursor and mark |
| `C-y` | Yank (paste) previously killed or copied text |
| `C-x i` | Yank (paste) from clipboard text |
| `C-x >` | Indent region (lines between the cursor and the mark)  |
| `C-x <` | Outdent region (lines between the cursor and the mark) |

### Advanced

| Key | Function |
|---|---|
| `M-p` (`Alt+p`) | Quick open: type to narrow a list of the files under the directories of the workspace and the open files outside of them (the recently opened files are not listed: see `recent-open`), and press Enter to open one in the current pane. The text after the last `/` is the file name, the text before it the directory just above the file: `ge/main.go` is `main.go` in a directory `ge`, and a directory called exactly `ge` comes before one that only contains it (`gecore`). The input matches the file name, a part of it, or the starts of its words (`mf` for `mark_format.go`, `mw` for `MainWindow.go`); characters that are only scattered in the name do not match (`main` does not match `excommand_codeaction.go`). Start the input with `@` to list the definitions (symbols from the language server) of the current file and of the open files of the same file type, and press Enter to move to one; a mark is left where the cursor was |
| `C-x =` | Show information about the character under the cursor |
| `C-x I` | Insert date |
| `C-z` | Suspend |
| `ESC-x` | Execute extended command |
| `M-p`, `M-n` (in the `ESC-x` prompt) | Older / newer entry of the command history |
| `Delete` (in the `ESC-x` prompt) | While the history is listed, remove the selected entry |

Language server operations are also available as `ESC-x` commands; see
[Language Server Protocol](#language-server-protocol).

### Multiple cursors

Start with `ESC-x multiple-cursors`. While defining, the other keys move the real cursor as usual.

| Key | Function |
|---|---|
| `Space` | Set or unset a cursor at the real cursor (defining) |
| `Enter` | Finish defining: only the multiple cursors are shown, and typing, `Enter`, `Backspace`, `Delete`, `C-d`, `C-k`, `C-y`, and `Tab` act at every cursor. The cursor movement keys (`C-f`, `C-b`, `C-n`, `C-p`, `C-a`, `C-e`, arrows, `Home`, `End`) move all cursors |
| `C-g` | Leave the mode and discard the cursors |

### Explorer leaf

| Key | Function |
|---|---|
| `C-n`, `Down` / `C-p`, `Up` | Move selection down / up |
| `C-v`, `PageDown` / `M-v`, `PageUp` | Move one page down / up |
| `Home`, `ESC <` / `End`, `ESC >` | Select first / last entry |
| `Enter` | Activate the selected entry |
| `Backspace`, `C-h` | Delete one character of the filter |
| `C-u` | Clear the filter |
| `C-l` | Reload |
| `Tab` | Switch to the next mode |
| `Delete` | Files mode: delete the selected file or directory after `y/n`. It is moved to the trash when possible; otherwise it asks again before deleting it permanently. Workspace directories are not deleted |
| `Insert` | Files mode: ask for a name and create a file in the selected directory (or next to the selected file). `sub/name` makes the directories too; a name ending with `/` makes a directory |
| `C-w` | Copy the full path of the selected entry to the kill buffer (Files and Search modes) |

### Keyboard macros

| Key | Function |
|---|---|
| `C-x (` | Start keyboard macro recording |
| `C-x )` | Stop keyboard macro recording |
| `C-x e` (`e...`) | Stop keyboard macro recording and execute it |

## Function Keys on Editorleaf

| Key | Function |
|---|---|
| `C-x o`, `[F6]` | Cycle through views |
| `[F4]` | Select the word at the cursor; press again to change its case |
| `[Alt+F4]` | Select text between the mark and cursor, then use `[F4]` to change its case |
| `Delete`, `C-d` (during case selection) | Delete the selection and leave it in the kill buffer |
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

<img src="./docs/screenshot.jpg" width="600" alt="ge text editor screenshot">

## Acknowledgements

ge was originally inspired by [godit](https://github.com/nsf/godit) .

## License

This project is licensed under the MIT License.
