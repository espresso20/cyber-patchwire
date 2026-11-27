// carry_capacity: player carrying capacity x2.
//
// Mechanism: one unsaved Multiplier stat modifier on gamedataStatType.CarryCapacity,
// added to the player in PlayerPuppet.OnGameAttached. Every vanilla reader goes
// through StatsSystem.GetStatValue(CarryCapacity), which is native, so it cannot be
// wrapped; changing the stat itself covers all of them:
//  - PlayerPuppet.EvaluateEncumbrance (overburden warning + BaseStatusEffect.Encumbered)
//  - inventory / hub weight bar (HandlePlayerWeightUpdated, OnPlayerMaxWeightUpdated)
//  - the character screen "Carry Capacity" stat (PopulateStats) and perk-bought refresh
// Multiplier modifiers are multiplied into the final value, so the vanilla base,
// attribute/perk bonuses and Carrying Capacity shards (saved additive +2) are all doubled.
//
// Double application: the modifier is added with AddModifier, not AddSavedModifier, so
// it is never written to the save and is re-added once per load. The handle is kept in
// a field and removed before re-adding, in case OnGameAttached runs again in a session.
// Disabling the mod needs no cleanup: nothing persistent is left in the save.
//
// Not verified in game: that the Multiplier type is a plain product (vanilla uses it
// with 1.0 as identity, e.g. recoil stats) and that RemoveModifier matches by handle.
// The weight bar may show the old maximum until the first inventory event if the UI
// blackboard is not refreshed; we also set it here as vanilla does on perk purchase.

module CP2077.CarryCapacity

public func CarryCapacityMultiplier() -> Float {
  return 2.0;
}

@addField(PlayerPuppet)
public let m_carryCapacityMod: ref<gameStatModifierData>;

@addMethod(PlayerPuppet)
public final func ApplyCarryCapacityMultiplier() -> Void {
  let game = this.GetGame();
  let statsSystem = GameInstance.GetStatsSystem(game);
  let ownerID = Cast<StatsObjectID>(this.GetEntityID());
  if IsDefined(this.m_carryCapacityMod) {
    statsSystem.RemoveModifier(ownerID, this.m_carryCapacityMod);
  }
  this.m_carryCapacityMod = RPGManager.CreateStatModifier(gamedataStatType.CarryCapacity, gameStatModifierType.Multiplier, CarryCapacityMultiplier());
  statsSystem.AddModifier(ownerID, this.m_carryCapacityMod);
  GameInstance
    .GetBlackboardSystem(game)
    .Get(GetAllBlackboardDefs().UI_PlayerStats)
    .SetInt(
      GetAllBlackboardDefs().UI_PlayerStats.weightMax,
      Cast<Int32>(statsSystem.GetStatValue(ownerID, gamedataStatType.CarryCapacity)),
      true
    );
  this.EvaluateEncumbrance();
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  this.ApplyCarryCapacityMultiplier();
  return result;
}
