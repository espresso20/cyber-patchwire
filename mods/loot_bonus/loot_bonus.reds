// loot_bonus: more money, ammo, consumables and crafting parts from loot.
//
// Looting a container, a loot bag or a dead enemy removes the item from that object, which
// fires ItemBeingRemovedEvent on it. We wrap the three vanilla handlers (gameLootContainerBase,
// gameLootBag, ScriptedPuppet) and, after the vanilla code runs, give the player the extra
// share of any money, ammo, consumable, grenade or crafting part that was removed. The extra is
// given straight to the player's inventory, so the loot window still shows the normal amount.
//
// Covered: money and ammo use money_multiplier and ammo_multiplier. Consumables and grenades
// (Con_Edible, Con_Inhaler, Con_Injector, Con_LongLasting, Gad_Grenade) use item_multiplier.
// Crafting parts (Gen_CraftingMaterial) use component_multiplier. Everything else (weapons,
// clothing, cyberware, junk, shards, quest items) is never copied. Items tagged Quest are skipped.
//
// Fraction rule: for a multiplier m, each item removed gives (m - 1) extra. The whole part is
// given for certain, and the fraction is a chance. At 1.5, one item gives one extra half the time.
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
  } else {
    PwGiveExtraItem(game, player, evt.itemID, amount);
  }
}

public func PwGiveExtraItem(game: GameInstance, player: GameObject, itemID: ItemID, amount: Int32) {
  let itemType = RPGManager.GetItemType(itemID);
  let mult = 1.0;
  if Equals(itemType, gamedataItemType.Con_Edible)
    || Equals(itemType, gamedataItemType.Con_Inhaler)
    || Equals(itemType, gamedataItemType.Con_Injector)
    || Equals(itemType, gamedataItemType.Con_LongLasting)
    || Equals(itemType, gamedataItemType.Gad_Grenade) {
    mult = SettingItemMultiplier();
  } else if Equals(itemType, gamedataItemType.Gen_CraftingMaterial) {
    mult = SettingComponentMultiplier();
  } else {
    return;
  }
  if mult <= 1.0 {
    return;
  }
  let transSystem = GameInstance.GetTransactionSystem(game);
  let itemData = transSystem.GetItemData(player, itemID);
  if IsDefined(itemData) && itemData.HasTag(n"Quest") {
    return;
  }
  let want = Cast<Float>(amount) * (mult - 1.0);
  let extra = FloorF(want);
  if RandF() < want - Cast<Float>(extra) {
    extra += 1;
  }
  if extra > 0 {
    transSystem.GiveItem(player, itemID, extra);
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
