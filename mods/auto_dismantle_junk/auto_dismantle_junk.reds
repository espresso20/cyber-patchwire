// auto_dismantle_junk: junk items are dismantled as you pick them up.
//
// Mechanism: one unsaved Additive modifier of 1.0 on
// gamedataStatType.CanAutomaticallyDisassembleJunk, added in PlayerPuppet.OnGameAttached
// (carry_capacity pattern). Vanilla's item-added handler checks that stat for Gen_Junk
// items and dismantles them. The handle is kept in a field and removed before re-adding.
// Nothing is saved; turning the mod off needs no cleanup.

module PatchWire.AutoDismantleJunk

@addField(PlayerPuppet)
public let m_pwAutoDismantleJunkMod: ref<gameStatModifierData>;

@addMethod(PlayerPuppet)
public final func PwApplyAutoDismantleJunk() {
  let statsSystem = GameInstance.GetStatsSystem(this.GetGame());
  let ownerID = Cast<StatsObjectID>(this.GetEntityID());
  if IsDefined(this.m_pwAutoDismantleJunkMod) {
    statsSystem.RemoveModifier(ownerID, this.m_pwAutoDismantleJunkMod);
  }
  this.m_pwAutoDismantleJunkMod = RPGManager.CreateStatModifier(gamedataStatType.CanAutomaticallyDisassembleJunk, gameStatModifierType.Additive, 1.0);
  statsSystem.AddModifier(ownerID, this.m_pwAutoDismantleJunkMod);
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  this.PwApplyAutoDismantleJunk();
  return result;
}
