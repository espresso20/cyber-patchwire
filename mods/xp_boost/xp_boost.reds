// xp_boost: scales all Level XP, Skill XP and Street Cred the player earns.
//
// Hooks:
//  - PlayerPuppet.OnExperienceGained(evt: ExperiencePointsEvent): every XP event
//    the game hands to the player is scaled before vanilla handles it. Level
//    uses the level setting, Street Cred the street_cred setting, and every
//    other proficiency type (skills) the skill setting. The scaled amount is
//    rounded and never drops below 1.
//
// Scope: every ExperiencePointsEvent that is not a debug event and has a
// positive amount. That covers kills, hacks, crafting, quests and skill use,
// because they all reach this callback. Gig XP is scaled here too, so it stacks
// with the gig_xp mod (which multiplies the same Level and Street Cred events).
// Not verified in game: that every XP source goes through OnExperienceGained,
// and that the amount field is not clamped or rewritten by a later listener.

module PatchWire.XpBoost

@wrapMethod(PlayerPuppet)
protected cb func OnExperienceGained(evt: ExperiencePointsEvent) -> Bool {
  if !evt.isDebug && evt.amount > 0 {
    let mult: Float;
    if Equals(evt.type, gamedataProficiencyType.Level) {
      mult = SettingLevel();
    } else if Equals(evt.type, gamedataProficiencyType.StreetCred) {
      mult = SettingStreetCred();
    } else {
      mult = SettingSkill();
    }
    let scaled = RoundF(Cast<Float>(evt.amount) * mult);
    if scaled < 1 {
      scaled = 1;
    }
    evt.amount = scaled;
  }
  return wrappedMethod(evt);
}
