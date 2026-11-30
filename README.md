# PatchWire

Mod system for Cyberpunk 2077 on macOS.

Fan-made tool. Not affiliated with or endorsed by CD PROJEKT RED. Cyberpunk 2077 is a trademark of CD PROJEKT S.A.

Chrome for your game: a private, local mod manager for Cyberpunk 2077 on macOS
(native Steam build). No fixer, no corpo middleman. Replaces Nexus/Vortex/MO2
for my own use.

## Install

Download `PatchWire.app` (or the `patchwire` binary) and run it, or build it
yourself (see Develop). It needs no checkout. The bundled mods are inside the
program, and your data lives in `~/Library/Application Support/PatchWire/`:
`config.local.json`, `settings.json`, `state/`, `logs/`, `backups/`, `reports/`
and `staging/` (the redscript download). The bundled mods are copied to `mods/`
there on each start; your own enabled/disabled choices are kept. Set
`PATCHWIRE_HOME` to use another data folder. `patchwire doctor check` and the
Doctor screen show the mode and the data folder on their first line.

The app is not notarised, so macOS may ask you to approve it the first time
(right-click, Open).

When a newer release is published on GitHub, the app shows an UPDATE AVAILABLE
pill and offers **Update now** in Settings, About. It downloads the zip, checks
the signature, the Team ID, the notarisation and the version, and swaps itself
in. `patchwire version --check` prints the latest version and never installs it.
Builds made from a checkout never offer updates. Settings has a switch for the
once-a-day check, which sends one request to api.github.com.

The app shows results that players reported for Nexus mods on the Mac game, as
badges on cards and rows, from `compat/mods.json` (see `compat/README.md`).
Settings has a switch for downloading a newer copy of that list, which sends one
request to raw.githubusercontent.com. `patchwire compat` prints the list.

## Develop

Clone the repo and build from it. When PatchWire finds the checkout (through
`PATCHWIRE_REPO`, by walking up from the executable, or from the working
directory), it runs in dev mode: mods are read from `mods/` in the repo, so
editing a mod needs no rebuild, and settings, state, logs and backups stay in
the repo (`config/settings.json`, `state/`, `logs/`, `backups/`). `mods/` is
also embedded into the binary (`mods/embed.go`) for installed mode; a test
checks the two match.

```
make build         # bin/patchwire
make check         # format, lint, tests
make app           # PatchWire.app (needs the Wails CLI, see below)
```

## Releasing

Release builds are signed with Developer ID and notarised by Apple, so they open
on any Apple-silicon Mac without a Gatekeeper warning. The signing identity and
notary profile are personal, so they live in a local file that git ignores.

1. Copy `release.local.mk.example` to `release.local.mk` and fill it in:
   `SIGN_IDENTITY` is your "Developer ID Application" identity, and
   `NOTARY_PROFILE` is the name of a notarytool keychain profile.
2. If you do not have a notarytool profile, create one. It prompts for an
   app-specific password from appleid.apple.com:
   ```
   xcrun notarytool store-credentials <name> --apple-id <apple id> --team-id <team id>
   ```
3. Set `productVersion` in `cmd/patchwire-app/wails.json` to the new version
   (`1.2.3`), commit, and tag that commit `v1.2.3`. `make release` stops with a
   plain message unless HEAD is exactly on a `vX.Y.Z` tag with no changes since,
   and `productVersion` matches the tag. It does not edit `wails.json` for you.
4. Run `make release`. It builds the app and CLI, signs both, notarises and
   staples the app, notarises the CLI, and checks the app with `spctl` and
   `stapler`.
5. The outputs are in `dist/`:
   - `PatchWire-<version>-macos-arm64.zip`: the app, stapled. The in-app updater
     looks for exactly this name.
   - `patchwire-cli-<version>-macos-arm64.zip`: the CLI. A bare binary cannot be
     stapled, so Gatekeeper checks it online.
6. Push the tag, write the release notes in `RELEASE_NOTES.md` (git ignores it),
   and run `make publish`. It checks that the tree is clean, the tag is on HEAD,
   both zips are in `dist/` and the notes exist, prints the `gh release create`
   command, and runs it only after you answer `y`.

### How the version gets into the app

`make app`, `make build` and `make release` set `internal/version.Version` from
`git describe --tags --always --dirty`. A clean `vX.Y.Z` tag becomes `X.Y.Z`.
Anything else (an untagged commit, a dirty tree) keeps the describe text, and
the program treats it as a development build that never offers updates.
`make release` also sets `internal/version.TeamID` from the Team ID in the last
parentheses of `SIGN_IDENTITY`. The app compares it with the Team ID of an
update before it installs one, so an app built any other way cannot install
updates and only downloads them.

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
- **Archive mods: work.** Tested in game 2026-11-29 on 2.5.0: a `.archive` in
  `archive/Mac/mod/` loads. A stock install has no such folder, so the build
  creates it. PatchWire records each archive it places in `state/archives.json`
  and only ever deletes those files; anything else in the folder is yours.

Scope: redscript (`.reds`) mods written in this repo, and downloaded redscript and `.archive` mods. Anything that needs Codeware/ArchiveXL/TweakXL/CET/RED4ext is out.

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
patchwire mods remove <slug> [--yes]   # downloaded mods only (asks first)
patchwire add <file> [--yes]           # install a mod you downloaded (.zip, .7z, .rar)
patchwire add --scan [folder]          # list the mod downloads in a folder (default ~/Downloads)
patchwire mods conflicts               # enabled mods that change the same script code
patchwire mods overlaps                # archive mods that change the same game files (the winner is a prediction)
patchwire mods settings <mod>          # list a mod's settings
patchwire mods set <mod> <key> <value> # validated against type and range
patchwire build [--force] [--adopt-stock]
patchwire launch                       # build (if changed), then open the game through Steam
patchwire reset                        # restore stock, remove patchwire files (asks first)
patchwire doctor check|logs|crash|safe|bisect [--abort]   # bisect shares its progress with Doctor in the app
patchwire logs [activity|builds|redscript|crashes] [--lines N] [--file NAME]
```

Output is plain (no colour, ASCII borders) when stdout is not a terminal, when
`NO_COLOR` is set to any value, or with `--no-color`. For example,
`patchwire --no-color status` or `patchwire status | cat`.

- Before each build PatchWire reads the enabled mods' `.reds` files for two
  mods that replace the same method (a warning: only one change takes effect)
  or define the same method, field or class (the build stops before scc runs).
  Compiler errors that name a mod are printed as one sentence each, with the
  raw scc line after it. `patchwire mods conflicts` runs the same scan.
- Mods live in `mods/<name>/` as `.reds` files plus an optional `mod.json`.
  Enabled mods are copied into `r6/scripts/patchwire/` on build.
- Mods you download by hand (Nexus zips in `~/Downloads`) are added with
  `patchwire add`. PatchWire opens the archive without running anything, and
  installs it only when it can run on the unmodified Mac game: redscript mods
  (`.reds` under `r6/scripts/`) that don't need Codeware or Mod Settings.
  Everything else is refused with the reason (Cyber Engine Tweaks, RED4ext,
  ArchiveXL, TweakXL, REDmod, executables, unrecognised layouts), and `.archive`
  mods are refused for now. Archives are checked first: no `..` or absolute
  paths, no links, at most 200 MB and 5,000 files. Installed mods are kept in
  `downloaded/<slug>/` (dev mode: in the repo; installed mode: in the data
  folder) with a `patchwire.json` that lists every file. They show up under
  "Downloaded" in the Mods list and deploy through the same build as the
  bundled mods, so Reset and Uninstall remove them from the game. Installing,
  switching on or off and removing change nothing in the game until the next
  build.
- Mod settings go in `config/settings.json` (dev mode) or `settings.json` in the
  data folder (installed mode). Mod folders are never changed for settings.
- The stock cache is backed up to `backups/final.redscripts.stock` on first use.
  Build restores it before each compile, and restores it again after a failed compile.
- Paths can be overridden with `config.local.json` (keys `game_dir`, `scc`) or the
  environment variables `PATCHWIRE_GAME_DIR` and `PATCHWIRE_SCC`. Environment wins. The old `CP2077_GAME_DIR`, `CP2077_SCC` and `CP2077_REPO` names still work when the new name is unset.
- `PATCHWIRE_SPLASH` (`image`, `pixels`, `pixels256`, `ascii`, `off`) forces the startup splash tier; size limits still apply and `off` hides it.
- Logs: `logs/patchwire.log` (one line per action) and `logs/build-<timestamp>.log`
  (scc output). Build state is in `state/state.json`. `patchwire logs` lists them
  with the game's redscript log (`r6/logs`) and its crash reports; the app's Logs
  screen shows the same four sources.
- Nexus update checks are optional and off until you store a personal API key.
  `patchwire nexus key set` reads the key from standard input (hidden in a
  terminal), checks it with Nexus Mods and stores it in the macOS Keychain
  (service `PatchWire`, account `nexus-api-key`). The key is never written to a
  file, a log or `state/`. `patchwire mods updates --check` asks
  `api.nexusmods.com` for the version of each downloaded mod that has a Nexus id,
  one request at a time, and caches the answers in `state/nexus-updates.json`
  (no key in it). The app does the same once a day at start when
  `nexus_check_updates` is on (default). `patchwire storage` prints the disk use.
  Nothing else is sent anywhere.

## Desktop app

`PatchWire.app` is a window over the same code as the terminal app, so both read
and write the same settings and `state/`. Mods, the status strip,
Build and Launch work. Setup can find the game folder and install redscript,
and Doctor can reset to stock or uninstall. The window itself needs no network: its
fonts ship inside it (SIL OFL, see `cmd/patchwire-app/frontend/dist/fonts/OFL.txt`).
Installing redscript still downloads it from GitHub, as in the terminal app. With a Nexus key stored, it also asks Nexus Mods about mod updates.

Install the Wails CLI once, then build:

```
go install github.com/wailsapp/wails/v2/cmd/wails@latest
make app              # writes cmd/patchwire-app/build/bin/PatchWire.app
open cmd/patchwire-app/build/bin/PatchWire.app
make app-dev          # wails dev: the window with live reload of the page
```

Run from `cmd/patchwire-app/build/bin/` inside a checkout, the app is in dev mode
and uses the repo's folders. A copy in `/Applications` finds no repo and runs in
installed mode (see Install). `PATCHWIRE_REPO` forces dev mode. The app is built
for this Mac's architecture and is not notarised, so macOS may ask you to
approve it the first time (right-click, Open).

## Licence

PatchWire is free software under the GNU General Public License v3.0. See [LICENSE](LICENSE).
The bundled fonts are under the SIL Open Font License (`cmd/patchwire-app/frontend/dist/fonts/OFL.txt`).
