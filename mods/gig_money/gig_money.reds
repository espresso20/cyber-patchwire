// gig_money: multiplies money paid by fixer gig rewards.
//
// Hook: RPGManager.GiveReward(gi, rewardID, amount, target, moneyMultiplier).
// Quest reward nodes send RewardEvent -> PlayerPuppet.OnRewardEvent ->
// RPGManager.GiveReward. We raise the vanilla `moneyMultiplier` argument, which
// GiveReward already applies to every currency entry of the reward record.
//
// Scope: reward records whose Name() starts with "sts_" (street stories, which
// are the fixer gigs; includes Phantom Liberty "sts_ep1" gigs). Name prefix
// matching is what vanilla uses for the same family in GiveReward.
// Also scales any other currency entry in those records. Does not touch
// looted cash, vendor sales, NCPD hustles ("ma_"), side quests or main quests.
// Not verified in game: that every gig reward record is named "sts_*".

module CP2077.GigMoney

public func GigMoneyMultiplier() -> Float {
  return 2.0;
}

public func IsGigReward(rewardID: TweakDBID) -> Bool {
  let record = TweakDBInterface.GetRewardBaseRecord(rewardID);
  if !IsDefined(record) {
    return false;
  }
  return StrBeginsWith(StrLower(record.Name()), "sts_");
}

@wrapMethod(RPGManager)
public final static func GiveReward(gi: GameInstance, rewardID: TweakDBID, amount: Int32, opt target: StatsObjectID, opt moneyMultiplier: Float) {
  let mult = moneyMultiplier;
  if IsGigReward(rewardID) {
    if mult <= 0.0 {
      mult = 1.0;
    }
    mult *= GigMoneyMultiplier();
  }
  wrappedMethod(gi, rewardID, amount, target, mult);
}
