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
- To test: add `-skipStartScreen` to the Steam launch options by hand, or have `cp2077 launch` pass it
  as an argument. Not done here.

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
