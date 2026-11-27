# Go port plan

## Goal

Replace the Python tool in `tool/` with a Go binary `cp2077` that does
everything the Python tool does, plus the features in `docs/ui-spec.md` (the
look and mod settings) and `docs/setup-spec.md` (the setup wizard). It should
be pleasant to use, a single binary, and ready for public release later.

The Python tool keeps working on `main` until the Go tool reaches parity
(part 2 below). At that point `~/.local/bin/cp2077` points at the Go binary,
and `tool/` is deleted in a separate commit.

## Sources of truth

- What the tool does: the current Python code in `tool/cp2077/*.py`, plus
  `docs/tool-spec.md`. Port the behaviour exactly, including state handling
  and its edge cases. The Python tests in `tool/tests/` list the cases to
  cover.
- Presentation and settings: `docs/ui-spec.md`. Its sections "Constraints >
  stdlib only" and "No curses" are Python-specific and don't apply here.
  The screens, wording, palette, plain mode and settings design all do.
- Setup: `docs/setup-spec.md`.

## Compatibility (hard requirement)

The Go tool reads and writes the same files in the same formats:
- `state/state.json`, `backups/final.redscripts.stock` and its `.sha256`,
  `config.local.json`, `config/settings.json`, and `logs/`;
- `reports/`, `mods/<name>/mod.json`, and the owned game paths.

A user can switch from the Python tool to the Go tool without rebuilding
or losing state. Write a test that loads a state.json written by the
Python tool (as a fixture).

## Layout

```
go.mod                    module github.com/espresso20/cp2077, go 1.26
cmd/cp2077/main.go
internal/config           paths, overrides (config.local.json, env), defaults
internal/state            state.json load/save (atomic)
internal/mods             discovery, mod.json, settings schema, settings values, codegen
internal/build            stock tracking, deploy sync, scc run, error attribution, skip logic
internal/game             version (plist), launch, reset, owned paths
internal/doctor           check, logs, crash (.ips parsing, log show), safe, bisect
internal/steam            localconfig.vdf reader, library folder detection
internal/archive          RDAR reader/writer, FNV1a64, CRC64 (port of tool/cp2077/archive.py)
internal/ui               lipgloss styles, palette, plain mode, shared components
internal/tui              Bubble Tea app: menu, screens
internal/setup            setup wizard steps (state functions + huh forms)
internal/cli              cobra commands
Makefile
.golangci.yml
.github/workflows/ci.yml
```

## Libraries

- `github.com/spf13/cobra` for the commands.
- `github.com/charmbracelet/bubbletea`, `bubbles`, `lipgloss` and `huh` for
  the TUI and forms.
- `howett.net/plist` or a minimal XML plist reader for the version.
- Use current stable releases. Don't use pre-release majors (for example,
  any v2 that is still beta).

## Tooling

- In `go.mod`, add `tool` directives (Go 1.24+) for `mvdan.cc/gofumpt` and
  `github.com/golangci/golangci-lint/v2/cmd/golangci-lint`, so `go tool ...`
  works with no global installs.
- Makefile targets:
  - `build`, which writes `bin/cp2077-go` until the switch-over;
  - `test`, which runs `go test ./...`;
  - `lint`, which runs `go tool golangci-lint run`;
  - `fmt`, which runs `go tool gofumpt -w .`;
  - `run`;
  - `check`, which runs fmt-check, lint and test.
- `.golangci.yml` uses v2 config and the default linters, plus `errcheck`,
  `govet`, `staticcheck`, `revive`, `gocritic` and `misspell`.
- CI (`.github/workflows/ci.yml`): `ubuntu-latest` running
  `make check`. Tests must not need macOS or the game. Use fakes for the
  game dir, `scc`, `log show`, `pgrep`, `xattr` and `open`, behind a small
  interface.
- Add `/bin/cp2077-go` and `/dist/` to `.gitignore`.

## Parts (one builder run each, in order)

1. **Scaffold, tooling, core.** Set up the layout, Makefile, lint, CI,
   config and state. Port mods (with the new settings schema, values and
   `zz_settings.reds` codegen), build, launch, reset and status. Convert
   the five mods to settings, as in ui-spec. Plain cobra output for now.
   Tests port every core case from `tool/tests`, plus settings and
   Python-state compatibility.
2. **Doctor, steam, archive.** Port all doctor commands, the vdf check and
   the archive package with its tests. At the end of this part the Go tool
   is at parity.
3. **The TUI.** Build every screen from ui-spec in Bubble Tea and Lip
   Gloss: banner, status bar, arrow menus, mod toggles, settings editor,
   build spinner, result panels, doctor views and bisect flow. Plain mode
   applies when stdout isn't a TTY, `NO_COLOR` is set or `--no-color` is
   given. Then switch `~/.local/bin/cp2077` to the Go binary and delete
   `tool/`.
4. **The setup wizard**, per setup-spec, using huh forms. It reports the
   `-skipStartScreen` Steam launch option and how to set it.
5. **Intro toggles.** Do this only if an archive override is shown to work
   on Mac. It has its own spec.

## Rules for every part

- Never run the real scc, `open steam://`, build, launch or reset against
  the real game, and never write into the game folder. Read-only commands
  (`status`, `mods list`, `doctor check`, `doctor crash`) may run against
  the real install.
- `make check` passes at every commit. Make small commits and push each
  one.
- Production strings are plain and clear. Themed labels are allowed only
  where ui-spec names them. No emoji and no commit attribution lines.
