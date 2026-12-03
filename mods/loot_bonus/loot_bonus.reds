// loot_bonus: more money and ammo from loot.
//
// Looting a container, a loot bag or a dead enemy removes the item from that object, which
// fires ItemBeingRemovedEvent on it. We wrap the three vanilla handlers (gameLootContainerBase,
// gameLootBag, ScriptedPuppet) and, after the vanilla code runs, give the player the extra
// share of any money or ammo that was removed. The extra is given straight to the player's
// inventory, so the loot window still shows the normal amount.
//
// Known limits:
//  - The event does not say who took the item, so we assume the player. Looting is the main
//    way these objects lose money and ammo.
//  - ScriptedPuppet also covers the player and living vendors, whose money and ammo change
//    when you shop. Only dead non-player puppets count, so buying and selling are unaffected.
//  - Single items lying on the ground (gameItemDropObject) are not covered.
//  - Items given by us are added with GiveItem and GiveMoney, which do not raise a removal
//    event on the player, so there is no feedback loop.
// Nothing is saved by us beyond the extra items; turning the mod off adds nothing more.
//
// Not verified in game: that difference is the removed quantity, and that the handlers fire
// once per loot action. We take its absolute value in case of sign.

module PatchWire.LootBonus

public func PwApplyLootBonus(game: GameInstance, evt: ItemBeingRemovedEvent) {
  let amount = evt.difference;
  if amount < 0 {
    amount = -amount;
  }
  if amount == 0 {
    return;
  }
  let player = GameInstance.GetPlayerSystem(game).GetLocalPlayerMainGameObject();
  if !IsDefined(player) {
    return;
  }
  let transSystem = GameInstance.GetTransactionSystem(game);
  if ItemID.GetTDBID(evt.itemID) == ItemID.GetTDBID(MarketSystem.Money()) {
    let extra = RoundF(Cast<Float>(amount) * (SettingMoneyMultiplier() - 1.0));
    if extra > 0 {
      transSystem.GiveMoney(player, extra, n"money");
    }
  } else if Equals(RPGManager.GetItemType(evt.itemID), gamedataItemType.Con_Ammo) {
    let extra = RoundF(Cast<Float>(amount) * (SettingAmmoMultiplier() - 1.0));
    if extra > 0 {
      transSystem.GiveItem(player, evt.itemID, extra);
    }
  }
}

@wrapMethod(gameLootContainerBase)
protected cb func OnItemRemoveddEvent(evt: ItemBeingRemovedEvent) -> Bool {
  let result = wrappedMethod(evt);
  PwApplyLootBonus(this.GetGame(), evt);
  return result;
}

@wrapMethod(gameLootBag)
protected cb func OnItemRemoveddEvent(evt: ItemBeingRemovedEvent) -> Bool {
  let result = wrappedMethod(evt);
  PwApplyLootBonus(this.GetGame(), evt);
  return result;
}

@wrapMethod(ScriptedPuppet)
protected cb func OnItemRemovedEvent(evt: ItemBeingRemovedEvent) -> Bool {
  let result = wrappedMethod(evt);
  if this.IsDead() && !IsDefined(this as PlayerPuppet) {
    PwApplyLootBonus(this.GetGame(), evt);
  }
  return result;
}
