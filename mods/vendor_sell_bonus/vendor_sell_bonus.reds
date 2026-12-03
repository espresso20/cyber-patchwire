// vendor_sell_bonus: vendors pay more for what you sell.
//
// Mechanism: one unsaved Additive modifier on gamedataStatType.VendorSellPriceDiscount,
// added in PlayerPuppet.OnGameAttached (carry_capacity pattern). The handle is kept in a
// field and removed before re-adding. Nothing is saved; turning the mod off needs no
// cleanup.
//
// Not verified in game: the sign and scale of the stat. Additive is a guess; a vendor's
// sell price shows whether it helps.

module PatchWire.VendorSellBonus

@addField(PlayerPuppet)
public let m_pwVendorSellBonusMod: ref<gameStatModifierData>;

@addMethod(PlayerPuppet)
public final func PwApplyVendorSellBonus() {
  let statsSystem = GameInstance.GetStatsSystem(this.GetGame());
  let ownerID = Cast<StatsObjectID>(this.GetEntityID());
  if IsDefined(this.m_pwVendorSellBonusMod) {
    statsSystem.RemoveModifier(ownerID, this.m_pwVendorSellBonusMod);
  }
  this.m_pwVendorSellBonusMod = RPGManager.CreateStatModifier(gamedataStatType.VendorSellPriceDiscount, gameStatModifierType.Additive, SettingBonus());
  statsSystem.AddModifier(ownerID, this.m_pwVendorSellBonusMod);
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  this.PwApplyVendorSellBonus();
  return result;
}
