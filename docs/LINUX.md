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
3. Run `patchwire setup install-redscript`. redscript publishes no Linux build, so this downloads one built from
   redscript's own source (release `redscript-v1.0.5` of this repo), checks its sha256, and puts `scc` and
   `libscc_lib.so` in the game's `engine/tools`. They sit beside the Windows `scc.exe`, if you have one, and do not
   replace it. To use your own build instead: `make redscript-linux` (needs Rust and libclang: `clang-devel` on
   Fedora, `libclang-dev` on Debian and Ubuntu), then
   `patchwire setup install-redscript --from dist/redscript-v1.0.5-linux-x86_64.zip`.
4. Every mod starts off. Turn on the ones you want (`patchwire mods enable <name>`) and run `patchwire build`, then `patchwire launch`, or start the game from Steam.

## The app in Game Mode

The desktop app runs on Linux with the system's GTK 3 and WebKitGTK 4.1, which SteamOS, Bazzite and most desktops
have. To build it you need their development files (`gtk3-devel webkit2gtk4.1-devel` on Fedora,
`libgtk-3-dev libwebkit2gtk-4.1-dev` on Debian and Ubuntu):

```sh
make install-linux STEAM_FLAGS=--close-steam   # builds both programs, copies them to ~/.local/bin, adds the app to Steam
```

`patchwire add-to-steam` adds the app to your Steam library as a non-Steam game, with its own library art, and to the
desktop's application menu. Steam must be closed while it writes the shortcut list (`--close-steam` closes it; in
Game Mode Steam then starts again on its own). Run it again after moving the app: it updates the entry.

Opened from Game Mode, the app shows its controller interface (`console.html`): every screen is a list on the left
and a panel on the right, and the focus is always on one row, so nothing can be skipped.

| Button | Does |
| --- | --- |
| D-pad, left stick | move through the rows |
| A, Right | open a row (its settings, actions or details), or do it |
| B, Left | back to the list |
| Left, Right on a slider or setting | change the value |
| X | turn the mod on or off |
| Y | build (on a setting: back to its default) |
| Menu (Start) | launch the game, after a confirmation |
| LB, RB | previous, next screen |
| Right stick | scroll the panel |
| Steam + X | on-screen keyboard |

Actions that change or delete files (reset, uninstall, restore, delete) ask you to hold A for a second. The app
reads the controller from Linux input devices itself, and ignores it while Cyberpunk 2077 runs. Touch works too: tap a
row to select it, tap it again to open it.

In Desktop Mode the app opens the desktop layout; pressing a controller button switches to the controller interface.
Settings, Desktop layout goes back. `PATCHWIRE_UI=console` or `PATCHWIRE_UI=desktop` picks one at start, and
`PATCHWIRE_UI_SCALE=2` doubles the window's scale on a desktop where it looks small.

The controller layout has these screens (LB/RB to switch): Mods, Add mods
(install archives from your downloads folder), Profiles, Setup, Doctor
(including Find the broken mod), Frameworks, Saves, Logs, Settings (including
your Nexus key) and Help. Setup steps and Doctor checks explain why they show
what they show.

Skip start screen is a switch in Mods (Game launch) rather than a Setup step:
PatchWire adds or removes `-skipStartScreen` in the game's Steam launch
options, keeping anything else there. Steam writes its settings back when it
closes, so with Steam running the change closes and restarts Steam (Game Mode
brings it back by itself). From a terminal:
`patchwire launch-options --skip-start-screen on --close-steam`.

Cyber Engine Tweaks and RED4ext need Proton to load the game's own
`version.dll` and `winmm.dll`. Installing them sets a native-first DLL
override in the game's Proton prefix (`user.reg`, backed up first), so no
`WINEDLLOVERRIDES` launch option is needed. `patchwire frameworks fix`, or
Fix on the Frameworks screen, does it for frameworks installed another way.

Every failure the app meets (builds, actions, script errors) is appended to
`~/.local/share/patchwire/logs/errors.log`, listed in Logs under Activity.

## Nexus Mods

With a Nexus personal API key stored (`patchwire nexus key set`), PatchWire finds and installs Nexus mods itself:

```sh
patchwire nexus search stash filter            # mods whose name holds every word
patchwire nexus search vehicle --sort endorsements
patchwire nexus browse                         # trending; also popular, latest, updated
patchwire nexus install 5298                   # or a nexusmods.com link
```

`install` picks the mod's main file (or the one `--file <id>` names), downloads it, and checks it against the size and
sha256 Nexus publishes before anything else reads it. It then installs it like `patchwire add`, along with any framework
the files or the mod's Nexus page say it needs. Other mods the page lists are named with the command that installs
them, not installed for you. Search and browse leave out adult-content mods unless you add `--adult`. Downloading
through the API needs a Premium account: on a free account, download from the mod's page and use `patchwire add`.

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
