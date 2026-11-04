# ge - Text Editor

**Note:** This project is currently in beta. It may experience bugs, crashes, or other issues.

## Recent Work

- Explorerleaf is currently in the implementation testing phase.
- Save and restore per-file cursor positions when buffers are closed and reopened.
- Save and restore workspaces, including their RootTree layout and each view's
  file and cursor position.
- Preserve workspace context for marks and adjust mark positions as files are
  edited.
- Added commands to save and rename workspaces and RootTrees.

## Features

- Emacs-like text editor experience
- Lightweight and responsive
- Easy-to-use interface
- Basic text editing capabilities
- Customizable themes
- Portable design, including the build environment
- Syntax highlighting
    - Go
    - Markdown (without inline)

## Planned Features

### Core Improvements
- Rendering optimization
- Functionality and codebase optimization
- Bug fixes and stability improvements

### Editing Features
- Search and replace
- Spell checker
- UTF-8 normalization

### Language & File Support
- Language package support (file type packages)

### Additional Features
- Limited Org-mode support
- Explorer View (leaf)

---

### Workspace

A Workspace groups the directories and other resources associated with a working environment.

### RootTree (View)

A RootTree defines a screen layout by arranging and splitting leafs. Multiple RootTrees can be used to maintain different working layouts within a Workspace.

### Leaf

A leaf is a functional unit of the editor, such as an Editor or Explorer. Each leaf provides its own functionality and interaction, while the RootTree determines how leafs are arranged on the screen.

### Mark

A Mark records a location, such as a position within a file, and can be used to return to a previous working context.

Marks store the following information:

- Workspace name
- Root tree name
- Workspace file path, if the workspace was loaded from a workspace file

When opening a mark or navigating to its position, `ge` attempts to restore the original context using the recorded information, in the following order:

1. Open the mark in the workspace and root tree where it was originally recorded.
2. If that is not possible, open it in the current workspace if the mark's location is within one of its directories.
3. Otherwise, open it using the existing behavior.

Marks are maintained as the buffer is edited:

- **Deleted:** Remove a mark if its position is deleted by an edit.
- **Adjusted:** Update a mark's position when an edit shifts it.

---

## Components

The editor is designed with a modular package structure.

- `editorleaf` — editor UI and view handling
- `ge` — Entry point and key definitions
- `gelog` — logging
- `gecore` — core editor logic and text processing
- `keychord` — keyboard input and key sequences
- `language` — language/file-type specific support
- `locale` — localization support
- `theme` — theme management
- `utils` — shared helper utilities

---

## Installation

```bash
$ go install github.com/ge-editor/ge@latest
```

To enable Tree-sitter syntax highlighting (C runtime):

```bash
$ go install -tags=cts github.com/ge-editor/ge@latest
```

## Development

```bash
$ git clone https://github.com/ge-editor/ge
$ cd ge
$ make
```

Known good version:

```txt
github.com/gdamore/tcell/v3 v3.5.0
```

---

## Usage

After installing ge, you can start it by running the ge command in your terminal.

```bash
./ge <text file>
```

When no file is given, `ge` reads piped or redirected standard input into a
`*stdin*` buffer. Pass `-` to read standard input explicitly, including when
file paths are also given:

```bash
cat notes.txt | ge
ge < notes.txt
cat notes.txt | ge - other.txt
```

Use `+LINE` or `+LINE:COLUMN` before a file to start the cursor at that
position. Lines and columns are 1-based; columns count characters. The
position is clamped to the file's contents. A trailing position applies to
the standard input buffer:

```bash
ge +12:4 main.go
cat notes.txt | ge +8
ge +20 -
```

### Workspace files

A workspace (its folders and the layout of each RootTree: splits, the file and
cursor position of each window) can be saved in a workspace file. By
convention its extension is `.ge-workspace`.

```bash
ge --work project.ge-workspace            # load a workspace file (repeatable)
ge --default-work                         # restore the default workspace
```

- `--work FILE` (or `--work=FILE`) loads FILE. With several `--work` options,
  the first one is displayed.
- Every workspace is saved automatically: ge checks them every 5 seconds,
  writes only the files of workspaces that changed, and saves once more when
  quitting. A workspace loaded with `--work` is saved back to its file.
- The default workspace is saved to `default.ge-workspace` in the state
  directory (`~/.local/state/ge/` on Linux, next to `marks.json`). Without
  `--default-work` the saved file is not read, but a normal start still
  replaces it, so `--default-work` restores the last session.
- A workspace created in the switch menu has no file yet. It is saved to
  `workspaces/<name>.ge-workspace` in the state directory (the name is URL
  escaped). When quitting, ge asks for the file of every workspace whose file
  was not chosen, like `C-x C-w` does for a buffer; empty input keeps the
  state directory file. `.ge-workspace` is appended when the name does not
  end with it (also for `--work`).

Names:

- A workspace and one of its RootTrees are written
  `workspace-name.roottreename`. Neither name may contain a `.`.
- Two workspaces may have the same name only when both have a file and the
  files differ. A RootTree name must be unique within its workspace.

ESC x commands:

- `workspace-save [FILE]` saves the current workspace, to FILE if given (an
  existing file is only overwritten after a y/n). Without FILE it saves to the
  file of the workspace; if none was chosen yet it asks for one.
- `workspace-rename [TARGET] [NEWNAME]` renames a workspace (`TARGET` is
  `workspace-name`) or a RootTree (`workspace-name.roottreename`). Without
  NEWNAME it asks for it, starting from the old name. Without TARGET it
  renames the current workspace. When several workspaces have the name, the
  current one is used.
- Files given on the command line are not part of the restored layout: the
  first one is opened in the active window.

### Cursor positions

For regular files, ge saves the cursor position when a buffer is closed and
restores it when the file is opened again. When a workspace is restored, its
saved cursor positions take precedence for files in its layout. A `+LINE` or
`+LINE:COLUMN` command-line position sets the starting position for the file
opened from that command-line argument.

### Extended commands

Use `ESC-x` to run an extended command. Type a command name and press Enter;
commands with completions show matching choices as you type.

| Command | Function |
|---------|----------|
| `language NAME` (aliases: `lang`, `set-language`) | Set the active buffer's language mode. Press Enter after `language` to browse available modes, or type a mode name. |
| `! COMMAND` | Run a shell command and insert its standard output at the cursor. |
| `| COMMAND` | Send the region between the mark and cursor to a shell command and replace the region with its standard output. |

For example, select a region by setting the mark with `C-space` and moving the
cursor, then run `ESC-x | sort -u`. A failed command or a successful command
with no output leaves the region unchanged.

---

## List of keybindings

### Basic things:
|  key                |  function                             |
|---------------------|---------------------------------------|
| C-g                 | Universal cancel button
| C-x C-c             | Quit from the ge
| C-x C-s             | Save file [prompt maybe]
| C-x C-w             | Save file as [prompt maybe]
| C-x C-f             | Open file
| C-x p               | Switch workspace / RootTree
| M-g (Alt+g)         | Go to line [prompt]
| C-/                 | Undo
| C-x /               | Enter redo mode; press / to repeat redo, C-g to exit

### View/buffer operations:
|  key                |  function                             |
|---------------------|---------------------------------------|
| C-x w               | View operations mode
| C-x 0               | Kill active view
| C-x 1               | Kill all views but active
| C-x 2               | Split active view vertically
| C-x 5               | Split active view horizontally
| C-x 9               | Toggle maximize active view
| C-x o               | Cycle through views
| C-x C-b             | Switch buffer in the active view [prompt]
| C-x k               | Kill buffer in the active view

### Workspace / RootTree switch menu:
|  key                |  function                             |
|---------------------|---------------------------------------|
| C-n, \<down>        | Move selection down
| C-p, \<up>          | Move selection up
| \<home>             | Select first entry
| \<end>              | Select last entry
| \<enter>            | Switch to selected workspace / RootTree
| \<insert>           | Create a RootTree in the selected workspace
| \<delete>           | Delete selected RootTree [confirmation]
| M-\<insert>         | Create workspace
| M-\<delete>         | Delete selected workspace [confirmation]

### View operations mode:
|  key                |  function                             |
|---------------------|---------------------------------------|
| v                   | Split active view vertically
| h                   | Split active view horizontally
| k                   | Kill active view
| t                   | Insert view to top
| r                   | Insert view to right
| b                   | Insert view to bottom
| l                   | Insert view to left
| s                   | Switch split direction
| C-f, \<right>       | Expand/shrink active view to the right
| C-b, \<left>        | Expand/shrink active view to the left
| C-n, \<down>        | Expand/shrink active view to the bottom
| C-p, \<up>          | Expand/shrink active view to the top
| 1, 2, 3, 4, ...     | Select view

### Cursor/view movement and text editing:
|  key                |  function                             |
|---------------------|---------------------------------------|
| C-f, \<right>       | Move cursor one character forward
| Shift-\<left>       | Move cursor one word backward
| C-b, \<left>        | Move cursor one character backward
| Shift-\<right>      | Move cursor one word forward
| C-e                 | Move cursor to the end of logical line
| \<end>              | Move cursor to the end of line
| C-a                 | Move cursor to the beginning of the logical line
| \<home>             | Move cursor to the beginning of the line
| C-v, \<PageDown>    | Move view forward (half of the screen)
| M-v, \<PageUp>      | Move view backward (half of the screen)
| ESC \>              | Move cursor to the end of file
| ESC \<              | Move cursor to the beginning of the file
| C-l                 | Center view on line containing cursor
| C-m, \<enter>       | Insert a newline character and autoindent
| C-j                 | Insert a newline character
| C-h, \<backspace>   | Delete one character backwards
| C-d, \<delete>      | Delete one character in-place
| ~~M-d~~             | ~~Kill word~~
| ~~M-\<backspace>~~  | ~~Kill word backwards~~
| C-k                 | Kill line
| C-u                 | Kill line backwards

### Search and replace operations:
|  key                |  function                             |
|---------------------|---------------------------------------|
| C-s                 | Open search prompt [interactive; searches as you type]
| C-s                 | Move to next matched word (while search prompt is active)
| C-r                 | Move to previous matched word (while search prompt is active)
| ~~C-a~~             | ~~Replace All~~
| C-y                 | Yank (paste) from kill buffer

### Mark and region operations:
|  key                |  function                             |
|---------------------|---------------------------------------|
| C-@, C-\<space>     | Set mark
| C-x C-x             | Swap cursor and mark locations
| M-u (Alt+u)         | Open the Mark list. Filter marks and press Enter to jump to the mark in the current editing context, or Alt+Enter to restore the mark's workspace and root tree when possible and open its file at the marked position.
| ~~C-x > (>...)~~    | ~~Indent region (lines between the cursor and the mark)~~
| ~~C-x \< (\<...)~~  | ~~Outdent region (lines between the cursor and the mark)~~
| ~~C-x C-r~~         | ~~Search & replace (within region) [prompt]~~
| ~~C-x C-u~~         | ~~Convert the region to upper case~~
| ~~C-x C-l~~         | ~~Convert the region to lower case~~
| C-w                 | Kill region (between the cursor and the mark)
| ESC-w, M-w          | Copy region (between the cursor and the mark)
| C-y                 | Yank (aka Paste) previously killed/copied text
| C-x i               | Yank (aka Paste) from clipboard text
| ~~M-q~~             | ~~Fill region (lines between the cursor and the mark) [prompt]~~

### Advanced:
|  key                |  function                             |
|---------------------|---------------------------------------|
| M-p                 | Command palette
| [F2]                | ~~Refactoring~~
| [F4]                | ~~case...~~
| ~~M-l~~             | ~~Convert the following word to lower case~~
| ~~M-c~~             | ~~Capitalize the following word~~
| ~~M-/~~             | ~~Local words autocompletion~~
| ~~C-x C-a~~         | ~~Invoke buffer specific autocompletion menu [menu]~~
| C-x =               | Info about character under the cursor
| C-x I               | Insert date
| C-z                 | Suspend
| ESC-x               | Execute extended command

### Keyboard Macro:
|  key                |  function                             |
|---------------------|---------------------------------------|
| C-x (               | Start keyboard macro recording
| C-x )               | Stop keyboard macro recording
| C-x e (e...)        | Stop keyboard macro recording and execute it

## Screenshot

<img src="./docs/screenshot.png" width="600" alt="Screenshot">

---

## License

This project is licensed under the MIT License.

---
