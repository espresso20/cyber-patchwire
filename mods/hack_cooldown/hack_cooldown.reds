// hack_cooldown: shorter quickhack cooldowns.
//
// Two layers, both needed:
//  1. BaseScriptableAction.GetCooldownDuration is scaled. The script side cooldown
//     package (which decides when the action may be used again) reads it.
//  2. The cooldown shown on the quickhack icon comes from a PlayerCooldown status effect
//     that the action's StartEffects apply with a fixed duration. After StartAction runs
//     for the player we shorten the remaining time of effects of that type that were just
//     applied (remaining time still equal to total time, so older cooldowns are never
//     scaled twice).
// Nothing is saved by us; turning the mod off needs no cleanup.
//
// Not verified in game: that PlayerCooldown effects carry the quickhack cooldown, and that
// the freshly applied effect is still at full duration when StartAction returns.

module PatchWire.HackCooldown

@wrapMethod(BaseScriptableAction)
public final func GetCooldownDuration() -> Float {
  return wrappedMethod() * SettingMultiplier();
}

@wrapMethod(BaseScriptableAction)
public func StartAction(gameInstance: GameInstance) {
  wrappedMethod(gameInstance);
  let player = this.GetExecutor() as PlayerPuppet;
  if !IsDefined(player) {
    return;
  }
  let system = GameInstance.GetStatusEffectSystem(gameInstance);
  let effects: [ref<StatusEffect>];
  system.GetAppliedEffectsOfType(player.GetEntityID(), gamedataStatusEffectType.PlayerCooldown, effects);
  let i = 0;
  while i < ArraySize(effects) {
    let remaining = effects[i].GetRemainingDuration();
    if remaining > 0.0 && remaining >= effects[i].GetTotalDuration() - 0.05 {
      system.SetStatusEffectRemainingDuration(player.GetEntityID(), effects[i].GetRecord().GetID(), remaining * SettingMultiplier());
    }
    i += 1;
  }
}
