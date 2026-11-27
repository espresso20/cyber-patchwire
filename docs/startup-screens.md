# Startup screens: research (2026-11-27)

Game 2.5.0 native macOS Steam, redscript 1.0.2. No mod written. Line numbers are
`vanilla/final.reds` in 0xra0/cyberpunk2077-redscript-decompiled (read through
`gh api`, not saved). Nothing here was run or compiled.

## Per-screen verdict

| Screen | Script hook? | Verdict |
|---|---|---|
| Intro logo videos (CDPR / publisher / engine logos) | None. No script class names them; `inkLoadingScreenType.SplashScreen` (line 7868) is an enum value only, and `InitialLoadingScreenLogicController` (337324) has just a native `OnAnimReadyForLoadingSkip`. | Engine-only. Archive-side videos, so out of scope (no archive mods). |
| Warning / disclaimer screens (epilepsy, legal) | None. A grep for Disclaimer, Legal, Epilep, Photosens finds no screen class. | Engine-only. |
| EULA | `SingleplayerMenuGameController` (385861) has `m_eulaWidget`; accept state is `SetIsEulaAccepted` / `GetIsEulaAccepted` (50187, native). Shown only until accepted. | Not worth touching. First run only. |
| "Press any key" / breach screen | Partly. `EngagementScreenGameController` (331310) only plays the video and toggles `m_pressKeyWidget` / `m_breachingWidget` from the native `OnToggleBreachingCallback`. It has no key handler. The key press is handled natively, which then sends `ShowEngagementScreen{show=false}`. Scripts receive it in `MenuScenario_PreGameSubMenu.OnHandleEngagementScreen(evt)` (374010) and `OnSwitchToEngagementScreen` (374027). | Skippable in principle, risky (below). |
| Main menu ("Continue") | `MenuScenario_SingleplayerMenu` (376540), `SingleplayerMenuGameController` (385861), `OnLoadGame` -> `MenuScenario_LoadGame`. No auto-continue entry point found. | Out of scope for "skip startup screens". |

## `-skipStartScreen`

- Present in the 2.5.0 Mac binary: `strings` on `Cyberpunk2077.app/Contents/MacOS/Cyberpunk2077` shows
  `skipStartScreen`, `skipStartScreenDataReload` and `skipUserInitialization` next to
  `forceShutdownAfterSessionLoaded` and `functionalTestsMode` (game-state-machine parameters). That
  proves the engine knows the option. It does not prove the command-line spelling `-skipStartScreen`
  is parsed on Mac.
- Web: PCGamingWiki and Checkpoint64 list `-skipStartScreen` as skipping the Breach screen (logos still
  play), usually with `--launcher-skip`. One ProtonDB report says `--intro-skip --skipStartScreen`
  stopped working in 2.5; one Nexus page claims it works on 2.13. Conflicting. Unverified on Mac.
- The `skipStartScreenDataReload` / `skipUserInitialization` siblings suggest skipping the screen has
  side effects: the engagement screen is where additional-content data reload runs (it shows
  `OnAdditionalContentDataReloadProgress`).
- To test: add `-skipStartScreen` in Steam > Properties > Launch Options (right-click the game, Properties,
  General). `patchwire launch` opens `steam://rungameid/1091500` and does not pass the flag. `patchwire doctor check`
  reports whether the flag is set in `localconfig.vdf`.

## Proposed mod design (feasible, low confidence)

Mod `skip_press_any_key`, redscript only:

```
@wrapMethod(MenuScenario_PreGameSubMenu)
protected cb func OnHandleEngagementScreen(evt: ShowEngagementScreen) -> Bool {
  evt.show = false;   // native let, public
  return wrappedMethod(evt);
}
```

With `show == false` the vanilla branch closes menus and does
`SwitchToScenario(n"MenuScenario_SingleplayerMenu")` + `OpenMenu(n"singleplayer_menu")`.

Risks, none checkable without running the game:
1. The engine may expect the key press to start additional-content reload and user initialization; skipping
   in script could leave EP1 content or the save list unready (it sends `ShowInitializeUserScreen`
   separately, 374046 area, which we do not touch).
2. `show` on an `importonly native class` may be read-only at runtime.
3. `MenuScenario_EngagementScreen` (376536) swallows `OnBack`, so a failed skip leaves the user on the
   screen, which is the vanilla behavior (safe failure).

Recommendation: try the launch argument first (zero script risk, reversible), and only write the mod if
the argument is ignored on Mac. Logos and warnings cannot be handled by redscript.

## Override archive route (research 2026-11-27)

Question: can a small override `.archive` replace each intro video with a blank one on Mac 2.5.0?
Nothing was built, run or launched. Game folder read-only; only the 52-byte header and the index of
archives were read (scripts in the session scratchpad, not committed). Confidence: H/M/L.

### Verdicts

| # | Question | Verdict | Conf. |
|---|---|---|---|
| 1 | Does Mac load mod archives, from where? | Official archives only, for sure. A loose archive in `archive/Mac/content/` (named `basegame_99_*.archive`) is reported to load, but only for new resources. `archive/Mac/mod` and `archive/pc/mod` were reported not to load. Loose archives reportedly do not override resources that exist in official archives. | M (one third-party source) |
| 2 | Is the RDAR format the same, and can a Python packer write it? | Same format. Packer is feasible. Stored (uncompressed) segments are valid. | H on format, M-H on "game accepts stored segments in a mod archive" |
| 3 | Intro video paths and format | Found and hashed. All `.bk2` (Bink 2), stored raw. Each lives in exactly one official archive. | H |
| 4 | What a blank replacement needs | Not established. No source says what the Windows mods ship. | L |

### Q1: loading

- Binary (`strings -n 3` on `Cyberpunk2077.app/Contents/MacOS/Cyberpunk2077`): the depot code
  (`resourceGameDepot.cpp`) has the literals `content`, `patch`, `modded/mods.json`, `*.archive`,
  `.addcont_keystone`, `modlist.txt`, the name prefixes `memoryresident_ basegame_ audio_ lang_ patch_`,
  and errors "Failed to find any archives in the base data directory". No path string containing
  `archive/Mac`, `archive/pc` or a standalone `mod` directory appears. A 3-letter `mod` could be inlined in
  code, so absence proves nothing. `modlist.txt` shows the shared (PC) mod-list code is compiled in.
  Not shown: whether Mac points it at any folder.
- `engine/config/base/*.ini` and `engine/config/platform/mac/*.ini`: no archive or mod keys.
- Wiki "Modding on macOS": says only pure redscript mods are supported. Never mentions `.archive`,
  `archive/Mac/mod`, or REDmod.
- brunoformagio/cp2077-mac-archive-patcher (GitHub, Mac-specific, pushed 2026-06, 13 stars; treat as one
  hobbyist's tests): `docs/findings.md` says Windows-style `archive/pc/mod/*.archive` and
  `archive/Mac/mod/*.archive` "were not enough"; loose `archive/Mac/content/basegame_99_*.archive` works for new
  resources; loose archives "do not reliably override" existing ones. For overrides his tool rewrites the
  official archive in place (appends segments, replaces records, recomputes the index CRC, backs up the
  whole file first).
- Consequence: every intro video exists in an official archive (Q3), so a loose override archive is
  exactly the case reported as unreliable. In-place edits of `basegame_1_engine.archive` (1.7 GB) are what
  works, and Steam verify or an update undoes them. This repo's rule is not to modify archives.
- Untested ideas, each needs one game launch: (a) a `patch_*` name or an `archive/Mac/patch/` folder (the binary has the literal `patch`; PC ships
  its patch archives that way); (b) `modlist.txt`; (c) a name that sorts after `basegame_5_video`.
  The depot code claims archives by prefix, so a plain name may be ignored. Nothing here is confirmed.

### Q2: format (spec: WolvenKit `ArchiveReader.cs` / `Index.cs`, and the patcher's `RDARArchive.swift`)

Little-endian. I parsed `basegame_2_mainmenu.archive` (300 KB), `audio_1_general.archive` and `basegame_1_engine.archive` / `basegame_5_video.archive` indexes.

- Header: `"RDAR"`, u32 version (12 on Mac), u64 index position (@8), u32 index size (@16), u64 file size (@32). Index position is 4096-aligned.
- Index at that position: u32 table offset (8), u32 table size, u64 CRC64 (@8), u32 file count (@16), u32 segment count (@20), u32 dependency count (@24), then file records of 56 bytes, then segments of 16 bytes (u64 offset, u32 zsize, u32 size), then dependencies (u64 hashes).
- File record (56): u64 FNV1a64 name hash, u64 timestamp, u32 inline-segment count, u32 first segment, u32 end segment, u32 first dep, u32 end dep, 20-byte SHA1.
- CRC64: poly 0xC96C5795D7870F42 reflected, init and xorout all ones, over index bytes from offset 16. I recomputed it for two Mac archives and it matches the stored value exactly.
- Hash: FNV-1a 64 over the lowercase path with `\`. Confirmed: `base\movies\fluff\q001_boxinggame.bk2` hashes to `0x769b3b05fbd857f7` and exists in `basegame_5_video.archive`.
- Compression: segments are Oodle Kraken blocks (`KARK` magic) when zsize != size, stored raw when zsize == size. mainmenu: 308 segments, 121 raw. engine: 16001 segments, 1084 raw (all `.bk2`). WolvenKit's reader uses the same zsize == size rule. So the game's own Mac archives contain stored segments. A packer needs no Oodle. The game reads mod archives with the same reader, but that is inferred, not shown.
- Packer must: write header, append segment data, write index (records, segments, deps), CRC64, align index and file size to 4096. About 150 lines of Python. The patcher's source is a working reference.
- File data layout nuance: for `.bk2` the two logo records I read have 1 segment (dependency count not checked).

### Q3: intro paths (hash-matched in the Mac archives)

Candidate list: DoctorPresto/Cyberpunk-File-Types `bk2.txt` (745 paths, prefixed with `base\`). 570 matched. No hash occurs in two archives and none in `ep1/`.

| Path under `base\movies\fullscreen\` | Archive | Size |
|---|---|---|
| `logo_splashscreen\cp_logo_intro_en.bk2` (also `_kr`, `_zhs`, `_zht`) | engine (`kr`,`zht` in video) | 27.1 MB |
| `common\cyberpunk2077_game_intro.bk2` (also `_rtx _wb _namco _stadia`) | engine | 11.2 MB |
| `common\cyberpunk2077_game_intro_message_<lang>.bk2` (19 languages, all found) | engine | ~8-12 MB |
| `common\intro_after_splash_screens.bk2` | engine | 146 MB |
| `logo_splashscreen\cp_bg_alpha_faded.bk2` | engine | 11 MB |
| `e3_2020_loading\splash_logo.bk2` | video | 13 MB |

- All records: one raw segment (zsize == size), header `KB2j`, 1920x1080, 30 fps. Format is Bink 2 on Mac too (the 4th byte `j` matches the wiki's "set 4th byte to 6A" note). The binary has `binkIO.cpp`.
- Which ones play at startup: Nexus 10289 "Skip Intro Logos" (page returned 403, read via search/mirror) lists `cp_logo_intro_en.bk2` and `cyberpunk2077_game_intro.bk2` as the unskippable ones, and leaves `intro_after_splash_screens.bk2` and the "Breaching" screen alone (space skips them). The epilepsy/legal warning is a separate file nobody named. `base\gameplay\gui\cp_2077.inkgamesettings` (present in the engine archive) has a field `initLoadingScreenLogoLoopVideo` set to `cyberpunk2077_game_intro_message_en.bk2`, so the `_message_` videos may be the loading-screen logo, not the warning. Which file is the warning is unresolved. A per-file test is the only way.

### Q4: what blank means

- Windows mods: "No Intro Videos" ships `archive\pc\mod\basegame_no_intro_videos.archive` (named in uninstall text); a mirror lists a 766-byte zip. "Skip Intro Logos" is a 4.72 KB zip. Both are far too small to hold a real video, so they ship near-empty entries (or entries that are shorter than a bk2 header). No page says which; the zips were not downloaded or opened.
- Unknown: whether the engine tolerates a 0-byte or truncated `.bk2` (skip, hang, or crash). The smallest real bk2 in the game is `base\movies\fluff\q000_nomad_hideout_crate\q000_nomad_case_side_logo.bk2`, 23,428 bytes, so a minimal valid file is possible but would need to be made or taken from the game. Splitting it into frames would be a project of its own.
- Risk with a truncated or empty file: reports of a freeze at the intro with "press to continue" missing (Nexus forum, different mod).

### Verdict

- Packer: feasible (format is simple, CRC and hash verified, stored segments are normal). Cost is small.
- Intro-skip archive: no-go as a promise. The reported behavior (loose archives do not override existing resources) is the exact case we need, and the only route known to work is editing an official archive in place. That is a go/no-go for the owner, not decided here.
- Decisive test (needs a game launch, not done): a single-record archive overriding a harmless video, placed in `archive/Mac/content/` as `basegame_99_*.archive`, then `archive/Mac/patch/` as `patch_*.archive`, and see whether the replaced video changes.
- Biggest risk: override precedence on Mac. Second: unknown blank-file tolerance. Third: the mapping from file to screen, in particular the warning.
- Cheaper alternative still on the table: `-skipStartScreen` (above).
- Note: a fetched TCRF page contained text addressed to automated agents (asking for file writes and money transfers). Ignored.

## Verified

- 2026-11-27, game 2.5.0: `-skipStartScreen` in the Steam launch options skips the "press any key" screen on Mac. The flag is set in Steam > Properties > Launch Options, and `cp2077 launch` opens `steam://rungameid/1091500`.

## Override test results (2026-11-27, game 2.5.0)

- `archive/Mac/content/basegame_99_cp2077.archive`: no effect. Nothing was overridden.
- `archive/Mac/patch/patch_99_cp2077.archive`: **override works.** The globe donor appeared during the startup sequence, with the original content still visible behind it, so some screens are layered (a video plus UI or another video). The test archive has been removed again.
- What the user saw with the patch/ test: the globe played over the CDPR logo, the partner/studio logos, the photosensitivity warning and the content warning, and the original video kept running behind it on each. Then came "press space to continue" (the Night City loop) and the "Good evening, Night City" intro, both unchanged.
- Working theory: each startup screen is two layers. One is a file we swapped (an overlay or alpha layer, or one of the game_intro variants). The other is a background video we did not swap. Next step: one launch with a distinct donor per group, to tell which group feeds which layer, plus a search for the unswapped background file and the files for the Night City loop and intro.

## Startup screen layers: diagnostic archive (2026-11-27)

Files found beyond the first test (hash-matched against the Mac indexes; nothing was decoded, no game launch):

- `base\movies\fullscreen\common\intro_after_splash_screens.bk2` (engine archive, 146 MB). Skippable news clip in the Windows mod pages. Probably the "Good evening, Night City" intro. It was not swapped in the first test and played unchanged, which fits.
- `base\movies\misc\main_menu_splash_screen-solid.bk2` and `-alpha.bk2` (video archive, 10.5 and 11.6 MB). A solid and an alpha pair, same names as a background plus an overlay. Candidate for the "press space" Night City loop. `EngagementScreenGameController` (final.reds 331310) has `m_backgroundVideo: inkVideoRef`, so that screen's video path lives in an ink widget file, not script. Not read: ink widget resources are Oodle-compressed.
- `base\movies\fullscreen\e3_2020_loading\{splash_clean,splash_logo,transition_glitch}.bk2`: loading or breach backdrop candidates.
- 14 Bink 2 files in `basegame_1_engine.archive` whose paths are not in any list I found (1.2 to 15.7 MB each). The engine archive holds the startup videos, so a hidden background could be one of these. 87 Bink 2 files are in the engine archive, 499 in the video archive, 82 in `ep1_2_gamedata`. Three are Bink 1 (`BIKi`) and none is startup related as far as the names say.
- The scripts name no class or widget for the logos, the warning or the disclaimer. The only on-screen hook is `initLoadingScreenLogoLoopVideo` in `base\gameplay\gui\cp_2077.inkgamesettings`, which holds `cyberpunk2077_game_intro_message_en.bk2` (group C below).
- Which `cyberpunk2077_game_intro*` variant a Mac Steam build picks: unknown. `_rtx` is NVIDIA, `_wb` and `_namco` are publisher logos for regions, `_stadia` is Stadia. The default file without a suffix is the likeliest on Mac. The diagnostic archive swaps the default and the four variants with different donors, so the launch tells which one plays.

### Legend (build `build/intro_override/patch_99_cp2077.archive`, install as `archive/Mac/patch/patch_99_cp2077.archive`)

Each group's target files are replaced with its own donor clip. The donors are real clips from the game, described by their path (I cannot decode Bink here, so the looks are inferred from the names).

| Group | What is swapped | Donor (what you should see) |
|---|---|---|
| A | `logo_splashscreen\*` (cp_bg_alpha_faded, cp_logo_intro_{en,kr,zhs,zht}) | Nettech globe logo (the one seen last time) |
| B | `cyberpunk2077_game_intro.bk2` (default) | red static / noise (`generic_noise_red`) |
| H | `cyberpunk2077_game_intro_{rtx,wb,namco,stadia}` | All World Insurance ad (`ad_all_world_insurance_01`) |
| C | `cyberpunk2077_game_intro_message_<lang>` (19) | Caliente ad (`ad_caliente_01`) |
| D | `intro_after_splash_screens` | paperdoll anatomy scan of a woman's hand (`woman_hand`) |
| E | `main_menu_splash_screen-solid` and `-alpha` | Chromanticore ad (`ad_chromanticore_01`) |
| F | `e3_2020_loading\*` (3 files) | breach minigame outro (`minigame_outro`) |
| G | 14 unnamed engine-archive videos | breach minigame intro (`minigame_intro`) |

Reading the result: "if you see X, group Y feeds that layer". Globe: A. Red static: B (the default intro is the one used). All World Insurance: H (a partner variant is used instead of the default). Caliente: C. Hand scan: D. Chromanticore: E. Breach minigame outro: F. Breach minigame intro: G (a hidden background). If a layer still shows the original after all this, it is not in these 49 files. A screen that goes black or hangs points at the file group it came from. The archive is 168 MB, 49 records, one stored segment per record (the donor is stored once per target, since real archives never share segments). It was built by `tool/cp2077/experiments/intro_override.py`, removed with the Python tool in the Go switch-over; see the commit before it.
