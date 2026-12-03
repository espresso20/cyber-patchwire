// health_regen: health slowly refills out of combat.
//
// Mechanism: a DelayCallback that runs once a second. PlayerPuppet.OnGameAttached starts
// it; the DelayID is kept in a field and the previous one is cancelled first, so a second
// attach in one session never leaves two timers running. Each tick, if the player is
// alive, out of combat and below full health, we add a percentage of max health through
// StatPoolsSystem.RequestChangingStatPoolValue (the same call vanilla healing uses), then
// reschedule. The callback holds only a weak reference to the player. When the player is
// gone the callback stops and does not reschedule; the next OnGameAttached starts a new
// one.
// Nothing is saved by us; turning the mod off needs no cleanup.

module PatchWire.HealthRegen

public class PwHealthRegenCallback extends DelayCallback {
  public let m_player: wref<PlayerPuppet>;

  public func Call() {
    let player = this.m_player;
    if !IsDefined(player) {
      return;
    }
    let game = player.GetGame();
    let ownerID = Cast<StatsObjectID>(player.GetEntityID());
    let pools = GameInstance.GetStatPoolsSystem(game);
    let percent = pools.GetStatPoolValue(ownerID, gamedataStatPoolType.Health, true);
    if !player.IsInCombat() && percent > 0.0 && percent < 100.0 {
      pools.RequestChangingStatPoolValue(ownerID, gamedataStatPoolType.Health, SettingPercentPerSecond(), null, false, true);
    }
    player.ScheduleHealthRegen();
  }
}

@addField(PlayerPuppet)
public let m_pwHealthRegenDelay: DelayID;

@addMethod(PlayerPuppet)
public final func ScheduleHealthRegen() {
  let delaySystem = GameInstance.GetDelaySystem(this.GetGame());
  if this.m_pwHealthRegenDelay != GetInvalidDelayID() {
    delaySystem.CancelCallback(this.m_pwHealthRegenDelay);
  }
  let callback = new PwHealthRegenCallback();
  callback.m_player = this;
  this.m_pwHealthRegenDelay = delaySystem.DelayCallback(callback, 1.0);
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  this.ScheduleHealthRegen();
  return result;
}
