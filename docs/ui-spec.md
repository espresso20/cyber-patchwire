# PatchWire UI overhaul spec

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
- `banner() -> str`: the PATCHWIRE splash, slanted ASCII art in bold yellow,
  then the line `MOD SYSTEM FOR CYBERPUNK 2077 // macOS` (cyan, between dim
  rules). Below 63x20 a single line; plain mode prints
  `PATCHWIRE - MOD SYSTEM FOR CYBERPUNK 2077`. (Superseded by the Go
  implementation in `internal/ui/splash.go`.)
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
    so `printf '5\n1\nb\nq\n' | patchwire` still works.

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
- `patchwire --no-color status` and `patchwire status | cat` print clean
  ASCII-safe text.
- `printf 'q\n' | patchwire` exits 0.
- The README "Using the tool" section mentions the arrow-key menu,
  `--no-color` and `NO_COLOR`.

## Mod settings (in scope for this pass)

Mods declare tunables, and the tool edits them. Users don't edit code to
change a number.

- **About text.** `mod.json` may have an optional `"about"` list of strings, one paragraph each, shown in full on the Mods detail box in place of `description` (the settings screen header shows only the first paragraph), which stays the one-line technical text. Absent or empty means no paragraphs.
- **Setting notes.** Each setting may take three optional fields, written after `help` in this order:
  - `"details"`: a list of strings, one paragraph each. Shown under the selected setting in the settings screen.
  - `"preview"`: a list of template strings, one line each, shown as `→ ` lines (`-> ` in plain mode) under the selected setting. Placeholders:
    - `{value}`: the current value as shown on the slider row.
    - `{pct}`: the value times 100, rounded to a whole number, then `%`. `2.0` gives `200%`.
    - `{x:N}`: N times the value, rounded half up, with comma thousands separators. `{x:5000}` at `2.5` gives `12,500`.
    - `{ceil:N}`: N times the value, rounded up, with comma separators. With N above 0 the result is at least 1.
    - N is a non-negative decimal such as `20`, `150` or `0.5`. Any other `{...}`, or a malformed N, makes the mod invalid.
  - `"ranges"`: a list of `{"up_to": <number>, "tone": "<tone>", "text": "<text>"}` objects. The first entry whose `up_to` is at or above the value applies. Only the last entry may omit `up_to`, and that entry covers everything above the previous `up_to`. `up_to` values strictly ascend, `text` is not empty, and no entry matching shows nothing. Tones are `reduced` (`HARDER`), `normal` (`NORMAL`), `mild` (`MILD`), `strong` (`STRONG`) and `extreme` (`EXTREME`). The tag is painted in its colour, and plain mode shows it in brackets, as `[STRONG]`.
  - `preview` and `ranges` are not allowed on a bool setting. `details` is.
  - When the terminal is shorter than the settings screen, details go first, then the header about paragraph. The preview and the range line are never dropped.
- **Declaring settings.** `mod.json` gains an optional `"settings"` object:
  `{"<key>": {"type": "float"|"int"|"bool", "default": <v>, "min": <v>, "max": <v>, "label": "<text>", "help": "<text>"}}`.
  - Keys match `^[a-z][a-z0-9_]*$`.
  - `min` and `max` are required for float and int, and not allowed for bool.
- **Storing values.** User values go in `config/settings.json` at the repo
  root, which is gitignored: `{"<mod>": {"<key>": <v>}}`. Mod folders are
  never written for settings. A missing value falls back to the default.
  Validate on load, then clamp to min/max and warn.
- **Code generation.** At deploy, the tool writes
  `owned_scripts/<mod>/zz_settings.reds` with `module PatchWire.<PascalName>`
  and one `public func Setting<PascalKey>() -> <Float|Int32|Bool> { return <literal>; }`
  per setting. Floats are always written with a decimal point.
  - The generated file is part of the mod's hash for skip-if-unchanged, so
    changing a value triggers a rebuild.
  - It is never written into `mods/`.
- **Converting the current mods.** Each mod that has a hard-coded tunable
  function now declares it as a setting, and its code calls the generated
  function. Delete the hard-coded function. The defaults stay the same:
  - `gig_money`: `multiplier`, float, 2.0, range 1.0 to 10.0
  - `gig_xp`: `multiplier`, int, 2, range 1 to 10. Keep the existing type
    (it is Int32 in the code).
  - `carry_capacity`: `multiplier`, float, 2.0, range 1.0 to 10.0
  - `cheap_crafting`: `cost_multiplier`, float, 0.5, range 0.05 to 1.0
  - `weightless_junk`: `junk_weight`, float, 0.0, range 0.0 to 1.0. If the
    mod's code has no weight constant, add one and use it.
  - `hello`: no settings.

  Read each mod's `.reds` file to find its constant function and every call
  site. Don't change any hook logic.
- **Mods screen actions:**
  - `s` opens a settings panel for the highlighted mod. Each row shows the
    label, value, default and range. Enter edits, `r` resets to default.
  - `e` opens the mod's main `.reds` in `$VISUAL`, then `$EDITOR`, falling
    back to `open -t`.
  - `d` shows the diff from the defaults.
- **Subcommands:** `patchwire mods settings <mod>` lists the settings, and
  `patchwire mods set <mod> <key> <value>` sets one (validating type and
  range). `patchwire mods edit <mod>` opens the mod in the editor.
- **Tests:** schema validation (good and bad), the generated file's exact
  text for each type, clamping, and that changing a value changes the build
  hash.
