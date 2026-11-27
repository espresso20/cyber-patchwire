// cheap_crafting: crafting and upgrade component costs x0.5, rounded up, min 1.
//
// Vanilla routes every crafting-table cost through two CraftingSystem functions, so
// the displayed cost (IngredientData.quantity in the crafting/upgrade UI), the
// can-craft / can-upgrade checks (HasIngredients, GetMaxCraftingAmount) and the real
// deduction (CraftItem, UpgradeItem) all read the same arrays. Hooks:
//  - CraftingSystem.GetItemCraftingCost(record, craftingData): the bottom of the three
//    GetItemCraftingCost overloads; the itemData and itemRecord overloads call it.
//  - CraftingSystem.GetItemFinalUpgradeCost(itemData): crafting-table item upgrades.
//  - RPGManager.GetCyberwareUpgradeCost(itemRecord): ripperdoc cyberware upgrade
//    component count (shown, checked and deducted from the same costData).
// Our scaling runs after vanilla perk reductions (CraftingCostReduction,
// UpgradingCostReduction), so they stack multiplicatively with the x0.5.
//
// Not covered: RecipeData.ingredients built by CraftingSystem.GetRecipeData (recipe
// list entries; the selected-item ingredient panel uses GetItemCraftingCost, so the
// shown cost is correct). baseQuantity is left alone: it feeds the "base vs reduced"
// material tooltip and crafting XP, so XP gained is unchanged. A vanilla cost of 0
// stays 0. Disassembly output, vendor prices and crafting-spec (recipe) prices are untouched.
// Not verified: that wrapMethod resolves the GetItemCraftingCost overload by its
// signature (the one with the script_ref array parameter).

module CP2077.CheapCrafting

public func CraftingCostMultiplier() -> Float {
  return 0.5;
}

public func CheapCraftingScale(quantity: Int32) -> Int32 {
  if quantity <= 0 {
    return quantity;
  }
  return Max(1, CeilF(Cast<Float>(quantity) * CraftingCostMultiplier()));
}

@wrapMethod(CraftingSystem)
public const final func GetItemCraftingCost(record: wref<Item_Record>, const craftingData: script_ref<[wref<RecipeElement_Record>]>) -> [IngredientData] {
  let result = wrappedMethod(record, craftingData);
  let i = 0;
  while i < ArraySize(result) {
    result[i].quantity = CheapCraftingScale(result[i].quantity);
    i += 1;
  }
  return result;
}

@wrapMethod(CraftingSystem)
public const final func GetItemFinalUpgradeCost(itemData: wref<gameItemData>) -> [IngredientData] {
  let result = wrappedMethod(itemData);
  let i = 0;
  while i < ArraySize(result) {
    result[i].quantity = CheapCraftingScale(result[i].quantity);
    i += 1;
  }
  return result;
}

@wrapMethod(RPGManager)
public final static func GetCyberwareUpgradeCost(itemRecord: Item_Record) -> Int32 {
  return CheapCraftingScale(wrappedMethod(itemRecord));
}
