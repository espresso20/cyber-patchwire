// ram_regen: faster RAM regeneration.
//
// Mechanism: one unsaved Additive modifier on gamedataStatType.MemoryRegenRateMult, added
// in PlayerPuppet.OnGameAttached (carry_capacity pattern). Vanilla food adds to the same
// stat with an additive modifier. The handle is kept in a field and removed before
// re-adding. Nothing is saved; turning the mod off needs no cleanup.
//
// Not verified in game: that the stat is read as 1 + sum of additive bonuses.

module PatchWire.RamRegen

@addField(PlayerPuppet)
public let m_pwRamRegenMod: ref<gameStatModifierData>;

@addMethod(PlayerPuppet)
public final func PwApplyRamRegen() {
  let statsSystem = GameInstance.GetStatsSystem(this.GetGame());
  let ownerID = Cast<StatsObjectID>(this.GetEntityID());
  if IsDefined(this.m_pwRamRegenMod) {
    statsSystem.RemoveModifier(ownerID, this.m_pwRamRegenMod);
  }
  this.m_pwRamRegenMod = RPGManager.CreateStatModifier(gamedataStatType.MemoryRegenRateMult, gameStatModifierType.Additive, Cast<Float>(SettingBonusPercent()) / 100.0);
  statsSystem.AddModifier(ownerID, this.m_pwRamRegenMod);
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  this.PwApplyRamRegen();
  return result;
}
