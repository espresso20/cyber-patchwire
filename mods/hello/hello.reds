// Smoke test: shows an on-screen message 5 seconds after a save loads.
// If you see it in game, redscript compiled and the game loaded it.

module CP2077.Hello

public class CP2077HelloCallback extends DelayCallback {
  public let game: GameInstance;

  public func Call() -> Void {
    let msg: SimpleScreenMessage;
    msg.isShown = true;
    msg.duration = 8.0;
    msg.message = "cp2077: hello mod loaded";
    let bb = GameInstance.GetBlackboardSystem(this.game).Get(GetAllBlackboardDefs().UI_Notifications);
    bb.SetVariant(GetAllBlackboardDefs().UI_Notifications.OnscreenMessage, ToVariant(msg), true);
  }
}

@wrapMethod(PlayerPuppet)
protected cb func OnGameAttached() -> Bool {
  let result = wrappedMethod();
  let cb = new CP2077HelloCallback();
  cb.game = this.GetGame();
  GameInstance.GetDelaySystem(this.GetGame()).DelayCallback(cb, 5.0, false);
  return result;
}
