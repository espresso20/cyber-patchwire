// soft_landing: survive longer falls.
//
// Mechanism: LocomotionAirEvents.OnEnter stores the falling speeds that count as a hard,
// very hard and deadly landing as permanent float parameters on the state context
// (negative numbers; a landing is judged by "vertical speed <= threshold"). After vanilla
// has stored them we scale their size by sqrt(height multiplier). Falling speed grows
// with the square root of fall height, so this makes each landing type need the chosen
// multiple of the original height. With no_fall_damage they are set far below any
// reachable speed, so no landing is hard. Regular and safe landings are untouched.
// Nothing is saved; turning the mod off needs no cleanup.

module PatchWire.SoftLanding

@wrapMethod(LocomotionAirEvents)
public func OnEnter(stateContext: StateContext, scriptInterface: StateGameScriptInterface) {
  wrappedMethod(stateContext, scriptInterface);
  let hard: Float;
  let veryHard: Float;
  let death: Float;
  if SettingNoFallDamage() {
    hard = -100000.0;
    veryHard = -100000.0;
    death = -100000.0;
  } else {
    let scale = SqrtF(SettingHeightMultiplier());
    hard = stateContext.GetFloatParameter(n"HardLandingFallingSpeed", true) * scale;
    veryHard = stateContext.GetFloatParameter(n"VeryHardLandingFallingSpeed", true) * scale;
    death = stateContext.GetFloatParameter(n"DeathLandingFallingSpeed", true) * scale;
  }
  stateContext.SetPermanentFloatParameter(n"HardLandingFallingSpeed", hard, true);
  stateContext.SetPermanentFloatParameter(n"VeryHardLandingFallingSpeed", veryHard, true);
  stateContext.SetPermanentFloatParameter(n"DeathLandingFallingSpeed", death, true);
}
