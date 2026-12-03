// cyberware_capacity: more cyberware capacity.
//
// Mechanism: one unsaved Additive modifier on gamedataStatType.Humanity (the stat behind
// cyberware capacity; Cyberware Capacity Shards add to it with saved modifiers), added in
// PlayerPuppet.OnGameAttached (carry_capacity pattern). The handle is kept in a field and
// removed before re-adding. Nothing is saved. Turning the mod off lowers the limit again;
// cyberware already installed stays installed, so a player may end up over capacity.
//
// Not verified in game: that the character screen and the cyberware menu show the new limit.

module PatchWire.CyberwareCapacity

@addField(PlayerPuppet)
public let m_pwCyberwareCapacityMod: ref<gameStatModifierData>;

@addMethod(PlayerPuppet)
public final func PwApplyCyberwareCapacity() {
  let statsSystem = GameInstance.GetStatsSystem(this.GetGame());
  let ownerID = Cast<StatsObjectID>(this.GetEntityID());
  if IsDefined(this.m_pwCyberwareCapacityMod) {
    statsSystem.RemoveModifier(ownerID, this.m_pwCyberwareCapacityMod);
  }
  this.m_pwCyberwareCapacityMod = RPGManager.CreateStatModifier(gamedataStatType.Humanity, gameStatModifierType.Additive, Cast<Float>(SettingBonus()));
  statsSystem.AddModifier(ownerID, this.m_pwCyberwareCapacityMod);
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  this.PwApplyCyberwareCapacity();
  return result;
}
