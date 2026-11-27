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
ArchiveXL/TweakXL/Codeware) will not load. Plain `.archive` mods are the
realistic target. redscript and REDmod support on Mac are unverified.

## Status

Scaffold only. Nothing is designed yet.
