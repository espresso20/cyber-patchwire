// level_points: extra perk and attribute points on every character level-up.
//
// Mechanism: PlayerDevelopmentData.ModifyDevPoints runs once per level gained in a
// proficiency (called from ModifyProficiencyLevel unless it is a debug level change).
// After vanilla hands out its points we add the configured number of Primary (perk) and
// Attribute points, but only when the proficiency is Level (character level, not a skill).
// The points are added to the save's development data like any other points, so they stay
// after the mod is turned off. Only level-ups that happen while the mod is on count.

module PatchWire.LevelPoints

@wrapMethod(PlayerDevelopmentData)
public const final func ModifyDevPoints(type: gamedataProficiencyType, level: Int32) {
  wrappedMethod(type, level);
  if Equals(type, gamedataProficiencyType.Level) {
    let perks = SettingExtraPerkPoints();
    if perks > 0 {
      this.AddDevelopmentPoints(perks, gamedataDevelopmentPointType.Primary);
    }
    let attributes = SettingExtraAttributePoints();
    if attributes > 0 {
      this.AddDevelopmentPoints(attributes, gamedataDevelopmentPointType.Attribute);
    }
  }
}
