// stamina_cost: stamina costs scaled by a multiplier.
//
// Mechanism: wraps PlayerStaminaHelpers.ModifyStamina, the one function vanilla scripts
// use to change the player's stamina pool (sprinting, sliding, jumping, dodging, melee
// swings, blocking, aiming and so on). Negative deltas (costs) are scaled; positive
// deltas (regeneration and refunds) pass through. Percentage deltas (perc = true) are
// left alone. Stamina drain that vanilla applies through other paths is not covered.
// Nothing is saved; turning the mod off needs no cleanup.

module PatchWire.StaminaCost

@wrapMethod(PlayerStaminaHelpers)
public final static func ModifyStamina(player: PlayerPuppet, delta: Float, opt perc: Bool) {
  if delta < 0.0 && !perc {
    wrappedMethod(player, delta * SettingMultiplier(), perc);
  } else {
    wrappedMethod(player, delta, perc);
  }
}
