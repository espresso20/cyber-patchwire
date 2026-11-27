# Setup wizard spec (draft, release-readiness pass)

## Goal

A first-run "Setup" menu item, also available as `patchwire setup`, that takes a
new Mac user from a stock game to a modded game ready to play. The wizard can
be re-run at any point. It skips steps that are already done, and it can
undo itself through Reset.

## Steps (each shows status, then asks before changing anything)

1. **Find the game.** Look for Steam (any library folder in
   `libraryfolders.vdf`), GOG, and Mac App Store installs. If there is more
   than one, the user picks. If there is none, ask for a path. Save the result
   to `config.local.json`.
2. **Check the game.** Read the version from the plist. Check that Steam is
   running, for Steam installs. Warn if the version hasn't been tested with
   the mod pack.
3. **Install redscript.** Download a pinned release from GitHub, with the
   version and sha256 pinned in the tool. Verify the checksum, then unpack
   `scc` and the dylib into `engine/tools/`. If the files carry the
   quarantine xattr, explain why and ask before clearing it. Run a no-mods
   compile check through `build`.
4. **Back up the stock cache** and record its hash and the game version.
5. **Choose mods.** Show a checklist of the bundled mods with their
   descriptions, then offer to adjust each enabled mod's settings.
6. **Skip intros (optional).** Shown only if the override experiment
   succeeds. It builds the override archive locally from the user's own
   game files and installs it in a folder the tool owns.
7. **Test build**, then show the summary from `doctor check`.
8. **Offer to launch.**

## Also

- `patchwire setup --check`: report each step's state without changing anything.
- Each step is a pure-ish function that returns its state
  (done/needed/blocked) with a reason, so the wizard and `--check` share the
  logic, and so it can be tested with a fake game directory.
- Reset gains an option to "uninstall everything": stock cache, owned
  scripts, redscript files, the override archive, and `config.local.json`.
