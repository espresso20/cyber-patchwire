// xp_skill: scales all Skill XP the player earns (Headhunter, Netrunner,
// Shinobi, Solo, Engineer).
//
// Hooks:
//  - PlayerPuppet.OnExperienceGained(evt: ExperiencePointsEvent): every XP event
//    the game hands to the player is checked before vanilla handles it. Events
//    whose type is neither Level nor StreetCred are scaled by the multiplier
//    setting. The scaled amount is rounded and never drops below 1.
//
// Scope: every ExperiencePointsEvent that is not a debug event, has a positive
// amount, and has a type other than Level or StreetCred. That covers skill use
// across all proficiencies, because they all reach this callback. Level and
// Street Cred events are left alone (see xp_level and xp_street_cred).
// Not verified in game: that every XP source goes through OnExperienceGained,
// that no proficiency type other than Level, StreetCred and the skills reaches
// this callback, and that the amount field is not clamped or rewritten by a
// later listener.
// The three xp_* mods and gig_xp each wrap OnExperienceGained or GiveReward and
// chain through wrappedMethod, so they stack in whatever order the game loads them.

module PatchWire.XpSkill

@wrapMethod(PlayerPuppet)
protected cb func OnExperienceGained(evt: ExperiencePointsEvent) -> Bool {
  if !evt.isDebug && evt.amount > 0 && !Equals(evt.type, gamedataProficiencyType.Level) && !Equals(evt.type, gamedataProficiencyType.StreetCred) {
    let scaled = RoundF(Cast<Float>(evt.amount) * SettingMultiplier());
    if scaled < 1 {
      scaled = 1;
    }
    evt.amount = scaled;
  }
  return wrappedMethod(evt);
}
