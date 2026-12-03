// dismantle_yield: more components from dismantling.
//
// Mechanism: CraftingSystem.GetDisassemblyResultItems builds the list of components a
// dismantle gives, and the dismantle itself (DisassembleItem) and the UI preview both
// read it, so the shown and the received amounts agree. After vanilla fills the list we
// scale each quantity, rounded to the nearest whole number and never below 1 for an
// entry that gave anything. Entries of 0 stay 0. Nothing is saved; turning the mod off
// needs no cleanup.

module PatchWire.DismantleYield

@wrapMethod(CraftingSystem)
public const final func GetDisassemblyResultItems(target: wref<GameObject>, itemID: ItemID, amount: Int32, restoredAttachments: script_ref<[ItemAttachments]>, opt calledFromUI: Bool) -> [IngredientData] {
  let result = wrappedMethod(target, itemID, amount, restoredAttachments, calledFromUI);
  let i = 0;
  while i < ArraySize(result) {
    let q = result[i].quantity;
    if q > 0 {
      result[i].quantity = Max(1, RoundF(Cast<Float>(q) * SettingMultiplier()));
    }
    i += 1;
  }
  return result;
}
