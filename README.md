# cp2077

Private, local mod manager for Cyberpunk 2077 on macOS (native Steam build).
Replaces Nexus/Vortex/MO2 for my own use.

## Known layout (Steam, native Mac)

- Game root: `~/Library/Application Support/Steam/steamapps/common/Cyberpunk 2077`
- Base archives: `archive/Mac/content`, `archive/Mac/ep1`
- Scripts/config: `r6/` (`cache`, `config`)
- `.app` bundle: `Cyberpunk2077.app`

## Constraints

The Mac build is not the Windows build. Anything that injects a DLL
(Cyber Engine Tweaks, RED4ext, and mods that depend on them, such as
ArchiveXL/TweakXL/Codeware) will not load.

Researched 2026-11-27 (game v2.5.0, Steam):

- **redscript: works with caveats.** Only the wiki's
  [Modding on macOS](https://wiki.redmodding.org/cyberpunk-2077-modding/for-mod-users/users-modding-cyberpunk-2077/modding-on-macos)
  page and the redscript README document it. Releases v0.5.29 and later
  ship a macOS zip; the latest is v1.0.2 (2026-11-23). The wiki steps
  predate 1.0 and have not been checked against it.
  - The game never compiles scripts itself. `engine/tools/scc -compile r6/scripts`
    has to run before every launch, and it rebuilds `r6/cache/final.redscripts`
    (currently 19.3 MB, stock).
  - `.reds` files go in `r6/scripts/`, which doesn't exist yet.
  - The wiki's Steam method renames the binary inside the signed `.app`
    and drops in a shell wrapper. We won't do that. `cp2077` will own the
    launch: compile, then start the game.
  - The wiki also runs `inputloader.pl`
    (risner/cyberpunk2077-input-loader-mac). Nobody has read what it does
    yet. Read it before using it.
- **REDmod: probably not supported.** Nothing claims it works, and no
  `redmod` tooling ships in the install.
- **Archive mods:** there is no `archive/Mac/mod/` folder. It's the likely
  path, by analogy with `archive/pc/mod`, but nothing documents it. Test
  with one real mod.

Scope: private redscript (`.reds`) mods written in this repo. No downloaded mods, no `.archive` mods. Anything that needs Codeware/ArchiveXL/TweakXL/CET/RED4ext is out.

## Status

Core tool and doctor implemented. Verified on game 2.5.0 with redscript 1.0.2.

## Using the tool (Go)

Build the binary, then run it from the repo:

```
make build            # writes bin/cp2077-go (until the switch-over)
./bin/cp2077-go       # in a terminal: opens the app
./bin/cp2077-go --help
```

With no arguments in a terminal, `cp2077` opens the app. The main menu has
Status, Mods, Build, Launch (jack in), Doctor and Reset to stock, plus Quit.
Use the arrow keys or `j`/`k` and Enter, or press the number. `esc` or `q`
goes back. The mods screen toggles with `space`, opens the settings with `s`,
edits the mod in `$VISUAL`, `$EDITOR` or `open -t` with `e`, creates a mod with
`n`, and shows the diff from defaults with `d`. The help line at the bottom
lists the keys for each screen.

Without a terminal (piped or redirected), `cp2077` prints the help text and
exits 0.

Every menu item is also a subcommand:

```
./bin/cp2077-go status                       # read-only: game version, cache, mods, last build
./bin/cp2077-go mods list
./bin/cp2077-go mods new <name> --description "..."
./bin/cp2077-go mods enable|disable|show|edit <name>
./bin/cp2077-go mods settings <mod>          # list a mod's settings
./bin/cp2077-go mods set <mod> <key> <value> # validated against type and range
./bin/cp2077-go build [--force] [--adopt-stock]
./bin/cp2077-go launch                       # build (if changed), then open the game through Steam
./bin/cp2077-go reset                        # restore stock, remove cp2077 files (asks first)
./bin/cp2077-go doctor check|logs|crash|safe|bisect [--abort]
```

Output is plain (no colour, ASCII borders) when stdout is not a terminal, when
`NO_COLOR` is set to any value, or with `--no-color`. For example,
`./bin/cp2077-go --no-color status` or `./bin/cp2077-go status | cat`.

- Mods live in `mods/<name>/` as `.reds` files plus an optional `mod.json`.
  Enabled mods are copied into `r6/scripts/cp2077/` on build.
- Mod settings go in `config/settings.json`, which is gitignored. Mod folders
  are never changed for settings.
- The stock cache is backed up to `backups/final.redscripts.stock` on first use.
  Build restores it before each compile, and restores it again after a failed compile.
- Paths can be overridden with `config.local.json` (keys `game_dir`, `scc`) or the
  environment variables `CP2077_GAME_DIR` and `CP2077_SCC`. Environment wins.
- Logs: `logs/cp2077.log` (one line per action) and `logs/build-<timestamp>.log`
  (scc output). Build state is in `state/state.json`.

## Python tool (legacy)

Legacy, removed after switch-over. The Python tool in `tool/` still works until
`~/.local/bin/cp2077` points at the Go binary. Usage, for reference:

```
bin/cp2077 --help
bin/cp2077 status                  # read-only: game version, cache state, mods, last build
bin/cp2077 mods list
bin/cp2077 mods new <name> --description "..."
bin/cp2077 mods enable|disable|show <name>
bin/cp2077 build [--force]         # restore stock cache, deploy enabled mods, run scc
bin/cp2077 launch                  # build (if changed), then open the game through Steam
bin/cp2077 reset                   # restore stock, remove cp2077 files (asks first)
bin/cp2077 doctor check|logs|crash|safe|bisect [--abort]
```

- Mods live in `mods/<name>/` as `.reds` files plus an optional `mod.json`.
  Enabled mods are copied into `r6/scripts/cp2077/` on build.
- The stock cache is backed up to `backups/final.redscripts.stock` on first use.
  Build restores it before each compile, and restores it again after a failed compile.
- Paths can be overridden with `config.local.json` (keys `game_dir`, `scc`) or the
  environment variables `CP2077_GAME_DIR` and `CP2077_SCC`. Environment wins.
- Logs: `logs/cp2077.log` (one line per action) and `logs/build-<timestamp>.log`
  (scc output). Build state is in `state/state.json`.
