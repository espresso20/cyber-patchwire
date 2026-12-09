/* explain.js: plain-language explanations for Setup steps and Doctor checks, shown in the controller interface. */
window.PW_EXPLAIN = {
  steps: {
    "game_update": {
      what: "Cyberpunk 2077 was updated since PatchWire last built your mods. Builds and modded launches wait until PatchWire is sure the new game's own scripts are backed up.",
      blocked: "Choose Refresh the stock backup in this panel, then press Y to build. If mods break on the new version, choose Launch without mods and wait for the mod authors to update. Your saves are backed up first when possible."
    },
    "game": {
      what: "PatchWire needs to know where Cyberpunk 2077 is installed. Every other step works inside that folder.",
      done: "PatchWire found the game folder shown here.",
      blocked: "PatchWire cannot see the game folder. Choose Find the game in this panel. It looks in every Steam library, including an SD card. Pick the folder it finds."
    },
    "version": {
      what: "The mods were tested on certain game versions. This step reads your game's version and compares it with that list.",
      done: "Your game version is one the mods were tested on.",
      needed: "Your game version has not been tested with these mods. They may still work. Try a build and play. If the game crashes, turn mods off in Mods one at a time to find the cause.",
      unknown: "PatchWire could not read the game version. On Linux it reads the game's .exe file; on macOS, the app's Info.plist. Make sure the game is fully installed, then check again."
    },
    "redscript": {
      what: "redscript (the tool that compiles script mods) turns script mods into one file the game loads. Without it PatchWire cannot build.",
      done: "redscript is in the game folder and ready.",
      needed: "redscript is missing or cannot run. Choose Install redscript in this panel. It shows what it will download and asks first. On Linux it sits beside the game's Windows files and replaces nothing."
    },
    "stock": {
      what: "Before changing anything, PatchWire keeps a copy of the game's original compiled scripts (the stock backup). That copy lets you undo everything later.",
      done: "The game's original scripts are backed up.",
      needed: "No backup has been made yet. Choose Build now in this panel, or press Y. The first build copies the original scripts before it changes anything."
    },
    "steam_launch_option": {
      what: "Optional. The -skipStartScreen launch option skips the 'press any key' screen, so the game goes straight to the main menu. PatchWire never changes Steam settings, so you type it yourself.",
      done: "-skipStartScreen is set in Steam.",
      needed: "In Steam, open the game's page, then the gear, Properties, Launch Options. Type -skipStartScreen at the end, after a space if text is already there. If this still shows Needed, restart Steam so it saves the setting.",
      unknown: "PatchWire could not find Steam's settings file to check. Set the option by hand: the game's page > gear > Properties > Launch Options, then type -skipStartScreen."
    },
    "mods": {
      what: "This lists the mods you have switched on. It is always Done, because having no mods on is fine too.",
      done: "To change which mods are on, open the Mods screen and press X on a mod. Then build with Y."
    },
    "build": {
      what: "A build puts your chosen mods into the game. It compiles the script mods and copies the archive mods into place.",
      done: "The game has your current mods. Nothing is waiting.",
      needed: "You have changes that are not in the game yet, or the last build failed. Choose Build now or press Y. If it failed, open Logs to see why, then check Doctor.",
      unknown: "PatchWire could not read its own record of past builds. Press Y to build again; a good build writes a fresh record."
    }
  },
  checks: {
    "Mode": {
      what: "Shows how PatchWire is running and where it keeps your mods, settings and backups.",
      info: "This is for reference only. Nothing to do."
    },
    "game folder": {
      what: "Checks that the Cyberpunk 2077 folder PatchWire uses still exists.",
      ok: "The game folder is there.",
      fail: "The game folder is gone or moved, for example after a reinstall or an SD card was removed. Open Setup and choose Find the game."
    },
    "game version": {
      what: "Compares the game's version now with the version when PatchWire backed up its original scripts.",
      ok: "The game has not changed since the backup.",
      warn: "PatchWire could not read the version, or the backup has no version recorded yet. A build usually records it. If the version differs, the game was updated: open Setup and follow its steps.",
      fail: "The game was updated. Builds are paused so an old backup does not overwrite new game files. Open Setup and work through the Game update step."
    },
    "scc": {
      what: "Checks that redscript (the tool that compiles script mods) is in the game folder and can run.",
      ok: "redscript is ready.",
      fail: "redscript is missing or cannot run, so builds will fail. Open Setup and choose Install redscript on the redscript compiler step."
    },
    "dylib": {
      what: "Checks for redscript's helper library, a file the compiler needs beside it. On Linux it is libscc_lib.so; on macOS, libscc_lib.dylib.",
      ok: "The library is in place.",
      fail: "The library file is missing, so redscript cannot run. Open Setup and choose Install redscript to put it back."
    },
    "quarantine": {
      what: "macOS only. macOS marks downloaded programs as quarantined and can block them. This checks that redscript is not blocked.",
      ok: "redscript is not blocked.",
      warn: "This was not checked because redscript is missing. Fix the scc check first.",
      fail: "macOS has blocked redscript. Open Terminal and run the xattr command shown in the details. PatchWire does not run it for you."
    },
    "stock backup": {
      what: "Checks the copy of the game's original compiled scripts, and that it has not changed since it was made. Reset and Uninstall rely on it.",
      ok: "The backup is there and unchanged.",
      warn: "The backup is there but not recorded yet. Your next build records it. Press Y.",
      fail: "The backup is missing or has changed, so it may not be the game's original. Verify the game files in Steam (game's page > gear > Properties > Installed Files), then build."
    },
    "script cache": {
      what: "Checks the compiled scripts file the game loads (final.redscripts). It should match either the original game or PatchWire's last build.",
      ok: "The file matches what PatchWire expects.",
      warn: "Something other than PatchWire changed this file, such as another mod tool or a manual install. Press Y to build again, or use Reset to stock below.",
      fail: "The file is missing, so the game may not start. Press Y to build, or use Reset to stock below. If that fails, verify the game files in Steam."
    },
    "Files PatchWire did not place": {
      what: "Lists script and archive mod files in the game folder that PatchWire did not put there, usually mods you installed by hand.",
      ok: "Nothing unexpected in the game's mod folders.",
      warn: "PatchWire leaves these files alone. They still load in the game and can clash with your PatchWire mods. If you have problems, remove them by hand or add them to PatchWire with Add mods."
    },
    "old scripts folder": {
      what: "An older version of PatchWire kept mod scripts in a folder named cp2077.",
      warn: "That old folder is still there. Your next build removes it. Press Y to build."
    },
    "owned scripts": {
      what: "Checks that the scripts PatchWire copied into the game match the mods you have switched on.",
      ok: "The game has the scripts of every mod you switched on.",
      warn: "Your mod choices or mod files changed since the last build, so the game does not match yet. Press Y to build."
    },
    "script conflicts": {
      what: "Looks for script mods that change the same part of the game. Two mods changing the same thing can break a build or cancel each other out.",
      ok: "No clash among your script mods. Any notes listed are only for information.",
      warn: "Some of your mods change the same thing. The details say whether the build will fail or only lose some changes. Open Mods and turn one of each pair off with X, then press Y."
    },
    "archive overlaps": {
      what: "Looks for archive mods (packed game files) that replace the same game files. Often that is on purpose, for example a patch for another mod.",
      ok: "No archive mods replace the same files.",
      warn: "PatchWire could not read the archive mods to compare them. A mod file may be damaged. Try adding that mod again.",
      info: "Two mods replace the same game file, so only one version shows in game. If something looks wrong, turn one off in Mods and press Y."
    },
    "mod folders": {
      what: "Checks that each mod in PatchWire's library is complete and readable.",
      ok: "Every mod is readable.",
      warn: "Some mods could not be read and are skipped. The details give the reason for each. Remove them in Mods, or add them again with Add mods."
    },
    "free disk space": {
      what: "Checks the free space on the drive that holds the game. Builds, backups and the game itself need room.",
      ok: "There is enough space.",
      warn: "Less than 2 GB is free. Builds or saves can fail. Free up space, for example in Settings, Delete old build logs, or by removing other games."
    },
    "Save backups": {
      what: "Counts PatchWire's backups of your saved games, so a bad mod cannot cost you progress.",
      warn: "You have saves but no backups yet, or PatchWire could not read the backups. Open Saves and choose Back up now.",
      info: "Shows how many backups you have and how old the newest is. Manage them in Saves."
    },
    "Steam": {
      what: "Checks that Steam is running. The game starts through Steam.",
      ok: "Steam is running.",
      warn: "Steam is not running. Start Steam before you launch the game with Menu. In Game Mode on a handheld, Steam is always running."
    },
    "steam launch options": {
      what: "Checks the game's Steam launch options for -skipStartScreen, which skips the 'press any key' screen. It is optional.",
      ok: "-skipStartScreen is set, so the game skips the start screen.",
      warn: "The option is not set. In Steam: the game's page > gear > Properties > Launch Options. Add -skipStartScreen at the end. If it still warns, restart Steam so it saves the setting.",
      info: "Nothing is wrong: this is optional. To skip the start screen, open Mods and turn on Skip start screen under Game launch. PatchWire sets it in Steam for you."
    },
    "frameworks": {
      what: "Linux only. Checks that frameworks (helper tools some mods need, such as Cyber Engine Tweaks or RED4ext) are installed and can start under Proton.",
      ok: "The frameworks listed are installed and set to start.",
      warn: "A mod needs a framework that is missing, or Proton blocks one. Install missing ones in Frameworks. If one 'will not start', open Frameworks and press Fix with the game closed: it tells Proton to load the game's own DLLs.",
      info: "No frameworks are installed, and none of your mods need one."
    }
  },
  // Titles built at run time: [regex source string, key into checks].
  // Every Doctor title is a fixed string today, so there are none.
  patterns: []
};
