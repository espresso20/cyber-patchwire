// stealth_visibility: enemies notice the player more slowly.
//
// Mechanism: one unsaved Multiplier modifier on gamedataStatType.Visibility, added in
// PlayerPuppet.OnGameAttached (same pattern as carry_capacity). Vanilla reads the stat
// in PlayerPuppet.UpdateVisibilityModifier and sends it to the detection system as a
// multiplier, so we call that after adding the modifier. The handle is kept in a field
// and removed before re-adding. Nothing is saved; turning the mod off needs no cleanup.
//
// Not verified in game: that a lower Visibility makes NPCs spot the player more slowly.

module PatchWire.StealthVisibility

@addField(PlayerPuppet)
public let m_pwStealthVisibilityMod: ref<gameStatModifierData>;

@addMethod(PlayerPuppet)
public final func PwApplyStealthVisibility() {
  let statsSystem = GameInstance.GetStatsSystem(this.GetGame());
  let ownerID = Cast<StatsObjectID>(this.GetEntityID());
  if IsDefined(this.m_pwStealthVisibilityMod) {
    statsSystem.RemoveModifier(ownerID, this.m_pwStealthVisibilityMod);
  }
  this.m_pwStealthVisibilityMod = RPGManager.CreateStatModifier(gamedataStatType.Visibility, gameStatModifierType.Multiplier, SettingVisibility());
  statsSystem.AddModifier(ownerID, this.m_pwStealthVisibilityMod);
  this.UpdateVisibilityModifier();
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  this.PwApplyStealthVisibility();
  return result;
}
