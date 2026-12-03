// ncpd_search: the NCPD gives up the search sooner.
//
// PreventionSystem starts three timers with a fixed length: the buffer before the stars
// start searching, the search itself (grey stars) and the wait before crime score resets.
// Each Start...TimerRequest only queues a delayed request when its DelayID is invalid, and
// stores the new ID. We run the vanilla method, and if the ID went from invalid to valid we
// read the remaining time, cancel that delay and queue the same request type again with the
// remaining time scaled. The new ID goes into the same field, so the vanilla Cancel and
// Update methods keep working.
// Nothing is saved by us; turning the mod off needs no cleanup.

module PatchWire.NcpdSearch

@wrapMethod(PreventionSystem)
private final func StartStateBufferTimerRequest() {
  let wasIdle = this.m_starStateBufferTimerDelayID == GetInvalidDelayID();
  wrappedMethod();
  if wasIdle && this.m_starStateBufferTimerDelayID != GetInvalidDelayID() {
    let delaySystem = GameInstance.GetDelaySystem(this.GetGameInstance());
    let remaining = delaySystem.GetRemainingDelayTime(this.m_starStateBufferTimerDelayID);
    delaySystem.CancelDelay(this.m_starStateBufferTimerDelayID);
    let request = new PreventionStarStateBufferTimerRequest();
    this.m_starStateBufferTimerDelayID = delaySystem.DelayScriptableSystemRequest(n"PreventionSystem", request, remaining * SettingSearchTime());
  }
}

@wrapMethod(PreventionSystem)
private final func StartSearchingTimerRequest() {
  let wasIdle = this.m_searchingStatusDelayID == GetInvalidDelayID();
  wrappedMethod();
  if wasIdle && this.m_searchingStatusDelayID != GetInvalidDelayID() {
    let delaySystem = GameInstance.GetDelaySystem(this.GetGameInstance());
    let remaining = delaySystem.GetRemainingDelayTime(this.m_searchingStatusDelayID);
    delaySystem.CancelDelay(this.m_searchingStatusDelayID);
    let request = new PreventionSearchingStatusRequest();
    this.m_searchingStatusDelayID = delaySystem.DelayScriptableSystemRequest(n"PreventionSystem", request, remaining * SettingSearchTime());
  }
}

@wrapMethod(PreventionSystem)
private final func StartCrimescoreDropTimerRequest() {
  let wasIdle = this.m_crimescoreTimerDelayID == GetInvalidDelayID();
  wrappedMethod();
  if wasIdle && this.m_crimescoreTimerDelayID != GetInvalidDelayID() {
    let delaySystem = GameInstance.GetDelaySystem(this.GetGameInstance());
    let remaining = delaySystem.GetRemainingDelayTime(this.m_crimescoreTimerDelayID);
    delaySystem.CancelDelay(this.m_crimescoreTimerDelayID);
    let request = new PreventionCrimeScoreZeroRequest();
    this.m_crimescoreTimerDelayID = delaySystem.DelayScriptableSystemRequest(n"PreventionSystem", request, remaining * SettingSearchTime());
  }
}
