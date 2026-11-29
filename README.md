# PatchWire

Mod system for Cyberpunk 2077 on macOS. Not affiliated with CD PROJEKT RED.

Chrome for your game: a private, local mod manager for Cyberpunk 2077 on macOS
(native Steam build). No fixer, no corpo middleman. Replaces Nexus/Vortex/MO2
for my own use.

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
    and drops in a shell wrapper. We won't do that. `patchwire` will own the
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

Build is preem. Core tool and doctor implemented. Verified on game 2.5.0 with redscript 1.0.2.

## Using the tool

Build the binary, then link it onto your PATH once with
`ln -s "$PWD/bin/patchwire" ~/.local/bin/patchwire`:

```
make build            # writes bin/patchwire
patchwire                # in a terminal: opens the app (~/.local/bin/patchwire links to bin/patchwire)
patchwire --help
```

With no arguments in a terminal, `patchwire` opens the app. The main menu has
Status, Mods (chrome), Build, Launch (jack in), Doctor (ripperdoc) and Reset to
stock, plus Quit (delta).
Use the arrow keys or `j`/`k` and Enter, or press the number. `esc` or `q`
goes back. The mods screen toggles with `space`, opens the settings with `s`,
edits the mod in `$VISUAL`, `$EDITOR` or `open -t` with `e`, creates a mod with
`n`, and shows the diff from defaults with `d`. The help line at the bottom
lists the keys for each screen.

Without a terminal (piped or redirected), `patchwire` prints the help text and
exits 0.

Every menu item is also a subcommand:

```
patchwire status                       # read-only: game version, cache, mods, last build
patchwire mods list
patchwire mods new <name> --description "..."
patchwire mods enable|disable|show|edit <name>
patchwire mods settings <mod>          # list a mod's settings
patchwire mods set <mod> <key> <value> # validated against type and range
patchwire build [--force] [--adopt-stock]
patchwire launch                       # build (if changed), then open the game through Steam
patchwire reset                        # restore stock, remove patchwire files (asks first)
patchwire doctor check|logs|crash|safe|bisect [--abort]
```

Output is plain (no colour, ASCII borders) when stdout is not a terminal, when
`NO_COLOR` is set to any value, or with `--no-color`. For example,
`patchwire --no-color status` or `patchwire status | cat`.

- Mods live in `mods/<name>/` as `.reds` files plus an optional `mod.json`.
  Enabled mods are copied into `r6/scripts/patchwire/` on build.
- Mod settings go in `config/settings.json`, which is gitignored. Mod folders
  are never changed for settings.
- The stock cache is backed up to `backups/final.redscripts.stock` on first use.
  Build restores it before each compile, and restores it again after a failed compile.
- Paths can be overridden with `config.local.json` (keys `game_dir`, `scc`) or the
  environment variables `PATCHWIRE_GAME_DIR` and `PATCHWIRE_SCC`. Environment wins. The old `CP2077_GAME_DIR`, `CP2077_SCC` and `CP2077_REPO` names still work when the new name is unset.
- `PATCHWIRE_SPLASH` (`image`, `pixels`, `pixels256`, `ascii`, `off`) forces the startup splash tier; size limits still apply and `off` hides it.
- Logs: `logs/patchwire.log` (one line per action) and `logs/build-<timestamp>.log`
  (scc output). Build state is in `state/state.json`.

## Desktop app

`PatchWire.app` is a window over the same code as the terminal app, so both read
and write the same `config/settings.json` and `state/`. Mods, the status strip,
Build and Launch work. Setup can find the game folder and install redscript,
and Doctor can reset to stock or uninstall. The window needs no network: its
fonts ship inside it (SIL OFL, see `cmd/patchwire-app/frontend/dist/fonts/OFL.txt`).
Installing redscript still downloads it from GitHub, as in the terminal app.

Install the Wails CLI once, then build:

```
go install github.com/wailsapp/wails/v2/cmd/wails@latest
make app              # writes cmd/patchwire-app/build/bin/PatchWire.app
open cmd/patchwire-app/build/bin/PatchWire.app
make app-dev          # wails dev: the window with live reload of the page
```

The repo path is compiled into the app, so it still finds its folder when copied
to `/Applications`. `PATCHWIRE_REPO` overrides it. The app is built for this
Mac's architecture and is not notarised, so macOS may ask you to approve it the
first time (right-click, Open).

## Licence

PatchWire is free software under the GNU General Public License v3.0. See [LICENSE](LICENSE).
The bundled fonts are under the SIL Open Font License (`cmd/patchwire-app/frontend/dist/fonts/OFL.txt`).
