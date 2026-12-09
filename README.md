<p align="center"><img src="docs/images/banner.png" alt="PatchWire" width="100%"></p>

<p align="center">
  <a href="https://github.com/espresso20/cyber-patchwire/actions/workflows/ci.yml"><img src="https://github.com/espresso20/cyber-patchwire/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/espresso20/cyber-patchwire" alt="Licence"></a>
  <a href="https://github.com/espresso20/cyber-patchwire/releases"><img src="https://img.shields.io/github/v/release/espresso20/cyber-patchwire?display_name=tag&sort=semver" alt="Latest release"></a>
  <a href="#install"><img src="https://img.shields.io/badge/macOS-Apple%20silicon-black?logo=apple" alt="macOS, Apple silicon"></a>
  <a href="#install"><img src="https://img.shields.io/badge/Cyberpunk%202077-2.5-FCEE0A?labelColor=0B0B12" alt="Cyberpunk 2077 2.5"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/espresso20/cyber-patchwire" alt="Go version"></a>
</p>

PatchWire installs, configures and removes mods for the Mac version of Cyberpunk 2077. It works with the game as Steam
ships it: no patched binary, no re-signing, nothing injected. Script mods are compiled with redscript and archive mods go
in the game's mod folder, and PatchWire can put every file back the way it found it.

It is a fan project and is not affiliated with or endorsed by CD PROJEKT RED. Cyberpunk 2077 is a trademark of
CD PROJEKT S.A.

## Screenshots

<p align="center"><img src="docs/images/mods.png" alt="PatchWire Mods screen with Deep pockets selected and its settings shown" width="100%"></p>

<table>
  <tr>
    <td width="50%"><img src="docs/images/add-mods.png" alt="PatchWire Add mods panel showing mods in your downloads folder" width="100%"></td>
    <td width="50%"><img src="docs/images/saves.png" alt="PatchWire Saves screen with a grid of save cards" width="100%"></td>
  </tr>
</table>

<table>
  <tr>
    <td width="50%"><img src="docs/images/doctor.png" alt="PatchWire Doctor screen" width="100%"></td>
    <td width="50%"><img src="docs/images/build.png" alt="PatchWire Mods screen after a build, with the build result card showing What changed" width="100%"></td>
  </tr>
</table>

## What it does

- Built-in mods, each with settings you can tune before a build: carry weight, crafting cost, XP and street cred
  gain, gig pay and more.
- Adds mods you download from Nexus. Point PatchWire at your downloads folder and it reads zip, 7z and rar files, tells
  you what each one contains, and refuses mods that need Cyber Engine Tweaks, RED4ext or other Windows-only frameworks.
- Warns when two script mods change the same function or two archive mods replace the same file.
- Shows which Nexus mods players have tested on Mac, in the Works on Mac list.
- Backs up your saves before every build. You can browse saves as cards and restore a single one.
- Profiles save a set of mods and settings. You can export one and share it.
- Doctor checks the game, the script cache and your mods, finds which mod breaks a build, and can reset the game to stock.
- Logs from builds, the game and PatchWire in one place.
- Tools for writing your own script mods: a template, a CHANGED tag when you edit, and compile errors that open at the
  right line.
- Optional: with a Nexus personal API key, checks your downloaded mods for new versions. The key stays in your Keychain.

## Install

You need an Apple silicon Mac and the Steam version of Cyberpunk 2077 2.5.

Download `PatchWire-vX.Y.Z-macos-arm64.zip` from [Releases](https://github.com/espresso20/cyber-patchwire/releases),
unzip it and move PatchWire.app to Applications. Releases are signed and notarised. Open it, and the Setup screen finds
your game and installs redscript.

To build it from source, see [docs/DEVELOPING.md](docs/DEVELOPING.md).

### Linux (Steam Deck, Bazzite, desktop Linux)

PatchWire also runs on Linux for the Windows game played through Steam's Proton: the command line and the terminal
app, over SSH too. On Linux it can also install mods that need Cyber Engine Tweaks, RED4ext and the other frameworks,
and the frameworks themselves. See [docs/LINUX.md](docs/LINUX.md).

## What works on Mac

The Mac game can't load DLLs, so anything that needs Cyber Engine Tweaks, RED4ext, ArchiveXL, TweakXL or Codeware won't
work. That rules out many popular Nexus mods. Mods that are only redscript, only `.archive` files, or both, usually do.
The [Works on Mac list](compat/README.md) has player reports, and the Help screen in the app explains how to check a mod
yourself.

## Help

The app has a Help screen with a page for each task. The same pages are in `cmd/patchwire-app/frontend/dist/help.js`.

## Building and contributing

See [docs/DEVELOPING.md](docs/DEVELOPING.md). Mac results for Nexus mods are welcome: use the Report buttons in the app or the [compat report form](https://github.com/espresso20/cyber-patchwire/issues/new?template=compat-report.yml).

## Licence

PatchWire is free software under the GNU General Public License v3.0. See [LICENSE](LICENSE).
The bundled fonts are under the SIL Open Font License (`cmd/patchwire-app/frontend/dist/fonts/OFL.txt`).
