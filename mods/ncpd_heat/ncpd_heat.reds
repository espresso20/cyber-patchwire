// ncpd_heat: NCPD heat builds more slowly and can be capped.
//
//  1. PreventionSystem.UpdateTotalCrimeScore adds crime score for each hit, kill or
//     hack. We run the vanilla method, then scale only the positive change in
//     m_totalCrimeScore. m_crimeScoreMultiplierByQuest is left alone, so quest scripts
//     that change it still work.
//  2. PreventionSystem.ChangeHeatStage is wrapped to cap the star level. The cap only
//     applies while m_defaultHeatLevels is set, so quest-forced heat levels (which use
//     their own min and max) are not touched.
// Nothing is saved by us; turning the mod off needs no cleanup.

module PatchWire.NcpdHeat

@wrapMethod(PreventionSystem)
private final func UpdateTotalCrimeScore(request: PreventionDamageRequest) {
  let before = this.m_totalCrimeScore;
  wrappedMethod(request);
  let delta = this.m_totalCrimeScore - before;
  if delta > 0.0 {
    this.m_totalCrimeScore = before + delta * SettingGainMultiplier();
  }
}

@wrapMethod(PreventionSystem)
private final func ChangeHeatStage(newHeatStage: EPreventionHeatStage, heatChangeReason: String) {
  if this.m_defaultHeatLevels && EnumInt(newHeatStage) > SettingMaxStars() {
    newHeatStage = IntToEPreventionHeatStage(SettingMaxStars());
  }
  wrappedMethod(newHeatStage, heatChangeReason);
}
