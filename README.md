# ge - Text Editor

`ge` is a lightweight, Emacs-like text editor written in Go.

Its workspace model separates the working environment from the screen layout. A Workspace can contain multiple RootTrees, each defining a different arrangement of editor views and other components. This makes it possible to switch between working layouts without managing separate editor instances.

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
  - Markdown (without inline elements)
- Search prompt with interactive searching
- Extended commands, including shell-command integration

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

## Project Status

### Recent Work

- Explorer leaf is in the implementation testing phase.
- Save and restore per-file cursor positions when buffers are closed and reopened.
- Save and restore workspaces, including RootTree layouts and each view's file and cursor position.
- Preserve workspace context for marks and adjust mark positions as files are edited.
- Add commands to save and rename workspaces and RootTrees.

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

## Installation

Install the standard build:

```bash
go install github.com/ge-editor/ge@latest
```

To enable Tree-sitter syntax highlighting (C runtime):

```bash
go install -tags=cts github.com/ge-editor/ge@latest
```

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

## Workspaces and Layouts

A Workspace and the layout of each of its RootTrees can be saved in a workspace file. A saved layout includes splits and the file and cursor position of each view. By convention, workspace files use the `.ge-workspace` extension.

```bash
ge --work project.ge-workspace   # Load a workspace file (repeatable)
ge --default-work                # Restore the default workspace
```

### Workspace files

- `--work FILE` (or `--work=FILE`) loads `FILE`. With several `--work` options, the first one is displayed.
- Every workspace is saved automatically: ge checks them every 5 seconds, writes only files for workspaces that changed, and saves once more when quitting. A workspace loaded with `--work` is saved back to its file.
- The default workspace is saved to `default.ge-workspace` in the state directory (`~/.local/state/ge/` on Linux, next to `marks.json`). Without `--default-work`, the saved file is not read, but a normal start still replaces it, so `--default-work` restores the last session.
- A workspace created in the switch menu has no file yet. It is saved to `workspaces/<name>.ge-workspace` in the state directory (the name is URL-escaped). When quitting, ge asks for the file of every workspace whose file was not chosen, like `C-x C-w` does for a buffer; empty input keeps the state-directory file. `.ge-workspace` is appended when the name does not end with it, including for `--work`.

### Names

- A workspace and one of its RootTrees are written as `workspace-name.roottreename`. Neither name may contain a `.`.
- Two workspaces may have the same name only when both have a file and the files differ. A RootTree name must be unique within its workspace.

### Workspace commands

Use `ESC-x` to run these commands:

- `workspace-save [FILE]` saves the current workspace, to `FILE` if given (an existing file is only overwritten after a y/n confirmation). Without `FILE`, it saves to the workspace's current file; if none was chosen yet, ge asks for one.
- `workspace-rename [TARGET] [NEWNAME]` renames a workspace (`TARGET` is `workspace-name`) or a RootTree (`workspace-name.roottreename`). Without `NEWNAME`, ge asks for it, starting from the old name. Without `TARGET`, it renames the current workspace. When several workspaces have the name, the current one is used.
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

## Extended Commands

Use `ESC-x` to run an extended command. Type a command name and press Enter; commands with completions show matching choices as you type.

| Command | Function |
|---|---|
| `language NAME` (aliases: `lang`, `set-language`) | Set the active buffer's language mode. Press Enter after `language` to browse available modes, or type a mode name. |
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
| `C-x p` | Switch workspace / RootTree |
| `M-g` (`Alt+g`) | Go to line (prompt) |
| `C-/` | Undo |
| `C-x /` | Enter redo mode; press `/` to repeat redo, `C-g` to exit |

### View and buffer operations

| Key | Function |
|---|---|
| `C-x w` | View operations mode |
| `C-x 0` | Kill active view |
| `C-x 1` | Kill all views but the active one |
| `C-x 2` | Split active view vertically |
| `C-x 5` | Split active view horizontally |
| `C-x 9` | Toggle maximize active view |
| `C-x o` | Cycle through views |
| `C-x C-b` | Switch buffer in the active view (prompt) |
| `C-x k` | Kill buffer in the active view |

### Workspace / RootTree switch menu

| Key | Function |
|---|---|
| `C-n`, `Down` | Move selection down |
| `C-p`, `Up` | Move selection up |
| `Home` | Select first entry |
| `End` | Select last entry |
| `Enter` | Switch to selected workspace / RootTree |
| `Insert` | Create a RootTree in the selected workspace |
| `Delete` | Delete selected RootTree (confirmation) |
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
| `1`, `2`, `3`, `4`, ... | Select view |

### Cursor movement and text editing

| Key | Function |
|---|---|
| `C-f`, `Right` | Move cursor one character forward |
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
| `C-l` | Center view on the line containing the cursor |
| `C-m`, `Enter` | Insert a newline and auto-indent |
| `C-j` | Insert a newline |
| `C-h`, `Backspace` | Delete one character backward |
| `C-d`, `Delete` | Delete one character in place |
| `C-k` | Kill line |
| `C-u` | Kill line backward |

### Search and replace

| Key | Function |
|---|---|
| `C-s` | Open search prompt (interactive search as you type) |
| `C-s` (while search prompt is active) | Move to next match |
| `C-r` (while search prompt is active) | Move to previous match |
| `C-y` | Yank (paste) from the kill buffer |

### Mark and region operations

| Key | Function |
|---|---|
| `C-@`, `C-Space` | Set mark |
| `C-x C-x` | Swap cursor and mark locations |
| `M-u` (`Alt+u`) | Open the Mark list; Enter jumps in the current context, while `Alt+Enter` restores the workspace and RootTree when possible |
| `C-w` | Kill region between cursor and mark |
| `ESC-w`, `M-w` | Copy region between cursor and mark |
| `C-y` | Yank (paste) previously killed or copied text |
| `C-x i` | Yank (paste) from clipboard text |

### Advanced

| Key | Function |
|---|---|
| `M-p` | Command palette |
| `F2` | Refactoring |
| `F4` | Case operations |
| `C-x =` | Show information about the character under the cursor |
| `C-x I` | Insert date |
| `C-z` | Suspend |
| `ESC-x` | Execute extended command |

### Keyboard macros

| Key | Function |
|---|---|
| `C-x (` | Start keyboard macro recording |
| `C-x )` | Stop keyboard macro recording |
| `C-x e` (`e...`) | Stop keyboard macro recording and execute it |

## Components

The editor is designed with a modular package structure.

- `editorleaf` — editor UI and view handling
- `ge` — entry point and key definitions
- `gelog` — logging
- `gecore` — core editor logic and text processing
- `keychord` — keyboard input and key sequences
- `language` — language- and file-type-specific support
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

<img src="./docs/screenshot.png" width="600" alt="ge text editor screenshot">

## License

This project is licensed under the MIT License.
