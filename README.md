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

## Using the tool

`bin/cp2077` with no arguments opens a numbered menu. Every menu item is also a
subcommand:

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
