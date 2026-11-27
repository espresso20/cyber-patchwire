// weightless_junk: junk items weigh 0.
//
// Junk = gameItemData.GetItemType() == Gen_Junk, or tag "Junk".
//
// Hooks:
//  - RPGManager.GetItemWeight(itemData): feeds the encumbrance total
//    (PlayerPuppet.CalculateEncumbrance, OnItemChangedEvent, item removal) and
//    GetItemStackWeight.
//  - UIInventoryItem.GetWeight(): inventory list/sort weight.
//  - MinimalItemTooltipData.FromInventoryTooltipData(...): weight line in the
//    item tooltip.
//
// Not covered (they read the native Weight stat directly): the weight shown in
// the quantity picker (drop/sell), the radial/menu hub drop-queue weight, and
// UIInventoryItem values cached before this hook (m_data.Weight with the
// fetched flag set). The carry-capacity total itself is covered. Existing
// saves: the total is recomputed on load, so junk already carried stops
// counting after the next load.
// Also catches any non-junk item that carries the "Junk" tag.

module CP2077.WeightlessJunk

public func JunkWeight() -> Float {
  return 0.0;
}

public func IsJunkItem(itemData: wref<gameItemData>) -> Bool {
  if !IsDefined(itemData) {
    return false;
  }
  return Equals(itemData.GetItemType(), gamedataItemType.Gen_Junk) || itemData.HasTag(n"Junk");
}

@wrapMethod(RPGManager)
public final static func GetItemWeight(itemData: gameItemData) -> Float {
  if IsJunkItem(itemData) {
    return JunkWeight();
  }
  return wrappedMethod(itemData);
}

@wrapMethod(UIInventoryItem)
public final func GetWeight() -> Float {
  if IsJunkItem(this.m_itemData) {
    return JunkWeight();
  }
  return wrappedMethod();
}

@wrapMethod(MinimalItemTooltipData)
public final static func FromInventoryTooltipData(tooltipData: InventoryTooltipData) -> MinimalItemTooltipData {
  let result = wrappedMethod(tooltipData);
  if IsDefined(result) && IsJunkItem(result.itemData) {
    result.weight = JunkWeight();
  }
  return result;
}
