// xp_street_cred: scales all Street Cred the player earns.
//
// Hooks:
//  - PlayerPuppet.OnExperienceGained(evt: ExperiencePointsEvent): every XP event
//    the game hands to the player is checked before vanilla handles it. Street
//    Cred events are scaled by the multiplier setting. The scaled amount is
//    rounded and never drops below 1.
//
// Scope: every ExperiencePointsEvent that is not a debug event, has a positive
// amount, and has type StreetCred. That covers Street Cred from every source,
// because they all reach this callback. Gig Street Cred is scaled here too, so
// it stacks with the gig_xp mod (which multiplies the same Street Cred events).
// Level and skill events are left alone (see xp_level and xp_skill).
// Not verified in game: that every XP source goes through OnExperienceGained,
// and that the amount field is not clamped or rewritten by a later listener.
// The three xp_* mods and gig_xp each wrap OnExperienceGained or GiveReward and
// chain through wrappedMethod, so they stack in whatever order the game loads them.

module PatchWire.XpStreetCred

@wrapMethod(PlayerPuppet)
protected cb func OnExperienceGained(evt: ExperiencePointsEvent) -> Bool {
  if !evt.isDebug && evt.amount > 0 && Equals(evt.type, gamedataProficiencyType.StreetCred) {
    let scaled = RoundF(Cast<Float>(evt.amount) * SettingMultiplier());
    if scaled < 1 {
      scaled = 1;
    }
    evt.amount = scaled;
  }
  return wrappedMethod(evt);
}
