// xp_level: scales all Level XP the player earns.
//
// Hooks:
//  - PlayerPuppet.OnExperienceGained(evt: ExperiencePointsEvent): every XP event
//    the game hands to the player is checked before vanilla handles it. Level
//    events are scaled by the multiplier setting. The scaled amount is rounded
//    and never drops below 1.
//
// Scope: every ExperiencePointsEvent that is not a debug event, has a positive
// amount, and has type Level. That covers kills, hacks, crafting and quests,
// because they all reach this callback. Gig XP toward Level is scaled here too,
// so it stacks with the gig_xp mod (which multiplies the same Level events).
// Skill and Street Cred events are left alone (see xp_skill and xp_street_cred).
// Not verified in game: that every XP source goes through OnExperienceGained,
// and that the amount field is not clamped or rewritten by a later listener.
// The three xp_* mods and gig_xp each wrap OnExperienceGained or GiveReward and
// chain through wrappedMethod, so they stack in whatever order the game loads them.

module PatchWire.XpLevel

@wrapMethod(PlayerPuppet)
protected cb func OnExperienceGained(evt: ExperiencePointsEvent) -> Bool {
  if !evt.isDebug && evt.amount > 0 && Equals(evt.type, gamedataProficiencyType.Level) {
    let scaled = RoundF(Cast<Float>(evt.amount) * SettingMultiplier());
    if scaled < 1 {
      scaled = 1;
    }
    evt.amount = scaled;
  }
  return wrappedMethod(evt);
}
