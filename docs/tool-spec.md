# PatchWire tool spec (v1)

## Goal

`patchwire` is a single command for macOS that builds the private redscript mods
in this repo into Cyberpunk 2077, launches the game, puts the install back to
stock, and collects troubleshooting logs that the maintainer (Claude) can read
after a crash. It has an interactive menu, and every menu item is also a
subcommand.

## Constraints

- Python 3.11+ standard library only. No third-party packages. Target the
  system `python3` (3.14 on this machine).
- Layout: `tool/cp2077/` is the package and `bin/cp2077` is the entry
  script, a bash shim running `python3 -m cp2077` with `PYTHONPATH` set to
  `tool/`. Tests go in `tool/tests/` and use `unittest`.
- The tool must never touch the game folder except at the paths listed under
  "Owned paths", and it must never modify anything inside `Cyberpunk2077.app`.
- It must never run `scc` or launch the game in tests. Tests use a temporary
  fake game directory and a stub `scc` script (bash, written by the test,
  which writes a fake `final.redscripts` and exits 0 or 1).
- Production strings are plain and factual: no jokes, no emoji.

## Paths

`tool/cp2077/config.py` holds the defaults, which can be overridden by
`config.local.json` at the repo root (gitignored) and by environment variables
`PATCHWIRE_GAME_DIR` and `PATCHWIRE_SCC`.

| Name | Default |
|---|---|
| game_dir | `~/Library/Application Support/Steam/steamapps/common/Cyberpunk 2077` |
| scc | `<game_dir>/engine/tools/scc` |
| scripts_root | `<game_dir>/r6/scripts` |
| owned_scripts | `<game_dir>/r6/scripts/patchwire` |
| script_cache | `<game_dir>/r6/cache/final.redscripts` |
| info_plist | `<game_dir>/Cyberpunk2077.app/Contents/Info.plist` |
| user_data | `~/Library/Application Support/CD Projekt Red/Cyberpunk 2077` |
| crash_reports | `~/Library/Logs/DiagnosticReports` |
| repo | parent of `tool/` |
| mods_dir | `<repo>/mods` |
| backups_dir | `<repo>/backups` (gitignored) |
| state_file | `<repo>/state/state.json` (gitignored) |
| reports_dir | `<repo>/reports` (gitignored) |
| tool_log | `<repo>/logs/patchwire.log` (gitignored) |
| steam_launch_url | `steam://rungameid/1091500` |

Add `/state/`, `/reports/`, `/logs/` and `config.local.json` to `.gitignore`.

Owned paths in the game folder: `owned_scripts` (the tool may create, replace
and delete it), `script_cache` (it may restore this file from backup only), and
`engine/tools/scc` plus `libscc_lib.dylib` (it may delete these only in "Reset",
and only after confirmation).

Addendum (scc 1.0.2 behaviour, observed on the real install): before compiling,
scc copies an existing `script_cache` it did not write to
`<game_dir>/r6/cache/final.redscripts.bk`. That `.bk` file is also an owned
path: "Reset" deletes it after restoring the stock cache, and `status` reports
whether it exists. The `.bk` file is never a restore source. Restores always come
from `backups_dir/final.redscripts.stock`.

## Mods

- A mod is a folder `mods/<name>/` that contains one or more `.reds` files,
  in subfolders too, plus an optional `mod.json`:
  `{"description": "...", "enabled": true}`. A missing `mod.json` means
  enabled with an empty description.
- Mod names must match `^[a-z0-9][a-z0-9_-]*$`. Other folders are listed as
  invalid and skipped.
- Deploying copies each enabled mod to `owned_scripts/<name>/`, keeping
  relative paths. Anything in `owned_scripts` that is not part of the current
  enabled set is deleted.
- "New mod" asks for a name and description, then creates `mods/<name>/mod.json`
  and `mods/<name>/<name>.reds` from a template that has a header comment, a
  `module PatchWire.<PascalName>` line, and a commented-out `@wrapMethod` example.

## State (`state/state.json`)

Record: `stock_sha256`, `stock_game_version`, `last_build` (time, result
ok/failed, enabled mods with a sha256 of each mod's files, sha256 of the built
cache, scc exit code, log path), and `last_launch` (time, build sha). Write it
atomically: write a temp file, then `os.replace`.

## Build (`patchwire build`)

1. Run the preflight: `scc` exists and is executable, and `game_dir` exists.
   On failure, print what is missing and how to fix it, and stop.
2. Stock tracking. Hash `script_cache`.
   - If `backups/final.redscripts.stock` is missing, copy the current cache
     there (only if the current hash is not equal to any `last_build` cache
     hash), and record `stock_sha256` and the game version
     (`CFBundleShortVersionString` from the plist, read with `plistlib`).
   - If the current hash matches neither the stock hash nor the last built
     hash, the game has been updated or repaired. Move the old backup to
     `final.redscripts.stock.<old_version>`, back up the current file as the
     new stock, and print a notice.
3. Restore the stock cache to `script_cache` before compiling, so that each
   build starts clean.
4. Deploy the enabled mods (see Mods).
5. Run `scc -compile <scripts_root>` with a 180 s timeout. Capture stdout and
   stderr to `logs/build-<timestamp>.log`. Also copy any files in
   `<game_dir>/r6/logs/` that were modified during the build into that log
   folder, if the folder exists.
6. On a non-zero exit, set the result to failed. Parse the output for
   `owned_scripts/<name>/` paths and print which mod or mods the errors point
   to, with the matching error lines (at most 20). Then restore the stock
   cache so that the game is never left with a half-built cache.
7. Save the state and print a one-screen summary.
8. Skip the build when nothing changed: the same enabled set and file hashes,
   the last build ok, and the current cache hash equal to the last built hash.
   `--force` overrides this.

With zero enabled mods, "build" restores the stock cache, empties
`owned_scripts`, and does not run scc.

## Launch (`patchwire launch`)

Build (skipping if unchanged), stop if the build failed, record
`last_launch`, then `open steam://rungameid/1091500`. Print the launch time
and a hint: "If the game crashes, run: patchwire doctor crash".

## Doctor

- `doctor check`: a health check with one line per item and PASS/WARN/FAIL.
  It covers: game dir exists; game version (with a WARN if it differs from
  `stock_game_version`); scc present and executable; dylib present; the
  `com.apple.quarantine` xattr on scc (FAIL if present, using `xattr -p`, and
  print the command to clear it but don't run it); the stock backup exists and
  its hash matches `stock_sha256`; the current cache state (stock / last
  build / unknown); files in `scripts_root` outside `owned_scripts` (WARN,
  and list them: foreign mods); owned_scripts in sync with enabled mods;
  invalid mod folders; free disk space under 2 GB (WARN); and Steam running
  (`pgrep -x steam_osx`, WARN if not).
- `doctor logs`: show the last build log (tail 80 lines) and its path.
- `doctor crash`: write a report bundle to `reports/<timestamp>/`:
  - Every `Cyberpunk2077*.ips` and `.crash` file in `crash_reports`
    modified since `last_launch` (or in the last 24 h if there's no launch
    record), copied in.
  - For each `.ips` (the first line is a JSON header, and the rest is a JSON
    body): extract `exception.type`, `exception.signal`, `termination`,
    `faultingThread`, and the top 15 frames of the faulting thread, with
    image names resolved from `usedImages`. Write that to `summary.md`.
  - `log show --style compact --predicate 'process == "Cyberpunk2077"'
    --start "<last_launch>"` with a 60 s timeout, saved to `unified.log`.
    The last 2000 lines are enough. Skip it with a note if it fails.
  - The last build log, `state.json`, the `doctor check` output, the list of
    enabled mods with their hashes, and the game version.
  - Any `*.log` under `<game_dir>/r6/logs` and `user_data` modified since the
    launch.
  - Print the bundle path and a one-paragraph summary: crashed or not, the
    exception, and the top frame.
- `doctor safe`: build with zero mods (stock cache) without changing any
  `mod.json`. `build` returns to normal.
- `doctor bisect`: a guided session. It saves the enabled set, enables half
  of it, builds, and asks the user to launch and report good or bad. It
  narrows the set until one mod is left, prints it, and restores the
  original set. Progress lives in `state.json`, so the session survives
  quitting the tool. Add `doctor bisect --abort`.

## Reset (`patchwire reset`)

Confirm first, then: restore the stock cache (verifying the hash), delete
`owned_scripts`, and ask separately whether to also remove scc and the dylib
from `engine/tools`. Mods in the repo are left alone.

## Menu (`patchwire` with no arguments)

A numbered menu that redraws after each action, with a header line showing
the game version, number of enabled mods, last build result, and cache state.

```
1  Status
2  Mods          > list, enable/disable, new, show files
3  Build
4  Launch
5  Doctor        > check, last build log, crash report, safe mode, bisect
6  Reset to stock
q  Quit
```

Submenus use the same style, with `b` for back. Destructive actions ask
`[y/N]`. Ctrl-C returns to the menu, or exits from the top level.
`patchwire status` prints the same data as menu item 1.

## Logging

Every action appends to `logs/patchwire.log`: an ISO timestamp, the action,
the result, and the paths touched.

## Done means

- `bin/patchwire --help` lists the subcommands. `bin/patchwire` opens the menu.
- `python3 -m unittest discover tool/tests` passes. Tests cover: stock backup
  and update detection, deploy sync (adds, removes, deletes stale files),
  build failure restoring the stock cache, skip-if-unchanged, mod error
  attribution, the `.ips` parser on a fixture file you write, and bisect
  narrowing logic (pure function).
- README gets a short "Using the tool" section.
