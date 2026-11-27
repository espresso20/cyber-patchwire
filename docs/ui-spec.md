# cp2077 UI overhaul spec

## Goal

Make the interactive menu and the command output look like they belong to a
cyberpunk game, and keep them easy to use. Standard library only, so it runs
on a stock macOS `python3` with nothing to install.

## Constraints

- No new dependencies. Use ANSI escapes, `termios`/`tty` for raw keys, and
  `shutil.get_terminal_size`. Don't use `curses`.
- Colour and styling turn off when stdout is not a TTY, when `NO_COLOR` is set
  (any value), or when the global flag `--no-color` is given. Plain mode
  prints ASCII-safe text that tests can assert against.
- Every existing subcommand keeps its arguments, exit codes and data. Only the
  presentation changes. Every existing test passes, updated only where it
  asserts exact formatting.
- UI text stays clear. Themed labels are fine ("Jack in" next to "Launch"),
  but errors, warnings and paths say exactly what happened. No emoji. Box
  drawing and block characters are fine.
- Works in an 80-column terminal. Wider terminals may stretch panels up to
  100 columns.

## New module: `tool/cp2077/ui.py`

Everything that styles output goes through this module, so other modules have
no raw escapes.

- `Palette`: yellow `\x1b[38;5;226m` (primary), cyan `38;5;51` (accent),
  red `38;5;197` (error), green `38;5;48` (ok), amber `38;5;214` (warn),
  dim `38;5;244`, bold, reverse, reset. In plain mode every value is the
  empty string.
- `banner() -> str`: a hand-drawn ASCII logotype reading CP2077, at most 6
  lines and 60 columns, in yellow. Under it, the dim line
  `MOD SYSTEM // macOS`. In plain mode, a single line `CP2077 MOD SYSTEM`.
- `status_bar(info) -> str`: a single row inside a box:
  `GAME 2.5.0 │ REDSCRIPT 1.0.2 │ MODS 6/6 │ BUILD OK 11:12 │ CACHE built`.
  Each value is coloured by state (ok green, warn amber, fail red).
  - The redscript version is parsed from the newest build log line
    `Running REDscript X.Y.Z`, or shown as `unknown`.
- `panel(title, lines, style)`: a box-drawn panel (`╭─╮│╰╯`) with the title
  in the top border. `style` sets the border colour.
- `badge(level)`: `[ OK ]` green, `[WARN]` amber, `[FAIL]` red,
  `[INFO]` cyan.
- `table(headers, rows)`: aligned columns that truncate with `…` to fit
  the terminal width.
- `spinner(label)`: a context manager that shows a braille spinner on a
  background thread while it is active, then clears its line. It does
  nothing in plain mode.
- `confirm(prompt) -> bool`: `[y/N]`, styled.
- `select(title, items, hotkeys) -> key | None`: an arrow-key menu.
  - Up/down and `k`/`j` move, Enter selects, and number or letter hotkeys
    select directly. `q`, Esc and `b` return None.
  - The current row shows `▶` and a reverse-video highlight.
  - The terminal is restored on exit, on exception and on Ctrl-C
    (try/finally).
  - When stdin is not a TTY, it falls back to the current numbered prompt,
    so `printf '5\n1\nb\nq\n' | cp2077` still works.

## Screens

- **Main menu:** clear the screen, then the banner, the status bar, and a
  menu with these entries and hotkeys:
  `1 Status`, `2 Mods`, `3 Build`, `4 Launch (jack in)`, `5 Doctor`,
  `6 Reset to stock`, `q Quit`.
- **Status:** a panel with all the fields `status` prints now, and a
  coloured badge per field.
- **Mods:** a table of name, state as `[■]` (enabled, green) or `[ ]` (dim),
  and description.
  - Space toggles the highlighted mod and writes `mod.json`. `n` starts a
    new mod, Enter shows its files, `b` goes back.
  - After any toggle, show the footer `changes take effect on next build`.
- **Build:** a spinner reading `Compiling scripts` while scc runs, then a
  result panel.
  - On success: a green border, `N mods compiled, W warnings`, and the
    duration.
  - On failure: a red border, the mods the errors point to, the matching
    error lines in red, and the log path.
  - When skipped as unchanged: a cyan `Up to date` panel.
- **Launch:** show the build result as above. Then a single line
  `Jacking in…` with the Steam URL dim beneath it, and the crash hint.
- **Doctor:**
  - Check: a table of badge, item, detail.
  - Crash: a panel with the summary and the bundle path.
  - Bisect: show each round as `Round k: testing N mods` with the list, and
    ask `Did the problem happen? [g]ood / [b]ad / [q]uit`.
- **Reset:** a red-bordered panel listing exactly what will be restored or
  deleted before it asks for confirmation.

## Subcommands

Non-interactive commands (`status`, `mods list`, `build`, `doctor check`, …)
use the same panels, tables and badges, without clearing the screen. Add the
global `--no-color` flag.

## Tests

- `tool/tests/test_ui.py`: in plain mode, check that `badge`, `table`
  (including truncation) and `panel` output exactly the expected strings,
  that `NO_COLOR` turns colour off, that the redscript version is parsed
  from a sample log, and that `select` falls back to the numbered prompt
  when stdin isn't a TTY (use a fake stdin).
- The whole suite passes with `python3 -m unittest discover tool/tests`.

## Done means

- The tests pass.
- `cp2077 --no-color status` and `cp2077 status | cat` print clean
  ASCII-safe text.
- `printf 'q\n' | cp2077` exits 0.
- The README "Using the tool" section mentions the arrow-key menu,
  `--no-color` and `NO_COLOR`.
