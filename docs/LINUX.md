# PatchWire on Linux

PatchWire runs on Linux for the Windows version of Cyberpunk 2077 played through Steam's Proton: Steam Deck, Bazzite,
SteamOS and any desktop Linux. The command line (`patchwire <command>`) and the full-screen terminal app
(`patchwire` with no command) both work, over SSH too. The desktop app is macOS only for now.

Everything the Mac version does works the same way: the built-in mods and their settings, downloaded script and
archive mods, builds, conflict checks, profiles, save backups, the Nexus update check, Doctor and Reset. Linux adds
mods that need a framework, which the Mac game cannot run (see Frameworks).

## Install

1. Build PatchWire, or download `patchwire-cli-<version>-linux-amd64.tar.gz` from a release, and put `patchwire`
   on your PATH (for example `~/.local/bin`).
2. Run `patchwire setup`. It finds the game in every Steam library, including an SD card or a second drive, and
   lists what is left to do.
3. Install the redscript compiler. redscript publishes no Linux build, so PatchWire uses one built from redscript's
   own source:
   - `make redscript-linux` in a checkout builds `dist/redscript-v1.0.5-linux-x86_64.zip`. It needs Rust and
     libclang (`clang-devel` on Fedora, `libclang-dev` on Debian and Ubuntu).
   - `patchwire setup install-redscript --from dist/redscript-v1.0.5-linux-x86_64.zip` puts `scc` and
     `libscc_lib.so` in the game's `engine/tools`. They sit beside the Windows `scc.exe`, if you have one, and do
     not replace it.
   - Once this repo publishes the `redscript-v1.0.5` release, `patchwire setup install-redscript` with no `--from`
     downloads it and checks its sha256.
4. Pick your mods and run `patchwire build`, then `patchwire launch`, or start the game from Steam.

## Where things are

| What | Where |
|---|---|
| PatchWire's data | `~/.local/share/patchwire` (`$XDG_DATA_HOME/patchwire`), or `PATCHWIRE_HOME` |
| Nexus API key | `~/.config/patchwire/nexus-api-key`, readable only by you |
| Game | `<Steam library>/steamapps/common/Cyberpunk 2077`, or `game_dir` / `PATCHWIRE_GAME_DIR` |
| Archive mods | `archive/pc/mod` in the game folder |
| Saves | `steamapps/compatdata/1091500/pfx/drive_c/users/steamuser/Saved Games/CD Projekt Red/Cyberpunk 2077` |
| Game settings | `.../steamuser/AppData/Local/CD Projekt Red/Cyberpunk 2077` |

The game version comes from `bin/x64/Cyberpunk2077.exe`.

## Frameworks

On Linux PatchWire installs mods that need Cyber Engine Tweaks, RED4ext, ArchiveXL, TweakXL, Codeware or Mod Settings.
Their files go to the folders the frameworks read (`bin/x64/plugins/cyber_engine_tweaks/mods/<mod>/`,
`red4ext/plugins/<mod>/`, `r6/tweaks/`, and `.xl` files beside the archives). PatchWire records every file it
places. It never touches a file it did not place, and it keeps a file that changed after it was placed, such as a CET
mod's own settings. REDmod packages and loose executables are still refused.

`patchwire frameworks` manages the frameworks themselves:

```
patchwire frameworks                    # what is installed, and by whom
patchwire frameworks install            # what your mods need
patchwire frameworks install codeware   # one framework, plus what it needs
patchwire frameworks update             # everything PatchWire installed, to the latest release
patchwire frameworks remove cet         # the files PatchWire installed for it
patchwire frameworks check              # can they start under Proton? do your mods have theirs?
```

Each framework comes from its project's latest GitHub release. PatchWire installs a release only when GitHub
publishes a sha256 for it and the download matches.

Cyber Engine Tweaks and RED4ext load through `version.dll` and `winmm.dll`, and Wine uses its own copies unless told
otherwise. `frameworks check` and Doctor say when that is the case. The fix is this Steam launch option for the game:

```
WINEDLLOVERRIDES="winmm,version=n,b" %command%
```

Cyber Engine Tweaks also needs the Visual C++ runtime in the prefix: `protontricks 1091500 vcrun2022`.

A game update can break a framework until its authors release a new version. When the game starts but a framework
does not, check its project page, then run `patchwire frameworks update` once a fix is out.

## Notes

- Over SSH, opening a file in an editor uses `$VISUAL` or `$EDITOR`, then `nano` or `vi`. With a desktop session it
  uses `xdg-open`.
- `patchwire launch` hands `steam://rungameid/1091500` to the running Steam client.
- PatchWire updates itself on macOS only. On Linux, `patchwire version --check` tells you when a new version exists.
- The works-on-Mac list (`patchwire compat`) is about the Mac game. Most mods that work there work on Linux too.
