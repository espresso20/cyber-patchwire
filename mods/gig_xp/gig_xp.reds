// gig_xp: multiplies Level XP and Street Cred from fixer gig rewards.
//
// Hooks:
//  - RPGManager.GiveReward(gi, rewardID, amount, target, moneyMultiplier):
//    for a gig reward record, marks the player as owing a multiplier on the
//    Level and/or Street Cred ExperiencePointsEvent that GiveReward queues.
//  - PlayerPuppet.OnExperienceGained(evt: ExperiencePointsEvent): the queued
//    event is handled later, so the mark is consumed there (once per type,
//    only within 1 game-second of being set) and evt.amount is multiplied.
//
// Scope: reward records whose Name() starts with "sts_" (street stories, which
// are the fixer gigs; includes Phantom Liberty "sts_ep1" gigs). Only the XP
// types Level and StreetCred are scaled. Combat, crafting, skill XP and NCPD
// hustles ("ma_") are untouched. The multiplier is applied after vanilla's
// per-gig XP budget (CalculateStreetStoryReward), so it bypasses that budget.
// Not verified in game: that every gig reward record is named "sts_*".

module CP2077.GigXp

public func GigXpMultiplier() -> Int32 {
  return 2;
}

public func IsGigReward(rewardID: TweakDBID) -> Bool {
  let record = TweakDBInterface.GetRewardBaseRecord(rewardID);
  if !IsDefined(record) {
    return false;
  }
  return StrBeginsWith(StrLower(record.Name()), "sts_");
}

@addField(PlayerPuppet)
public let m_cp2077GigXpStamp: Float;

@addField(PlayerPuppet)
public let m_cp2077GigLevelPending: Bool;

@addField(PlayerPuppet)
public let m_cp2077GigStreetCredPending: Bool;

@addMethod(PlayerPuppet)
public func CP2077ConsumeGigXp(type: gamedataProficiencyType) -> Bool {
  let age = GameInstance.GetTimeSystem(this.GetGame()).GetGameTimeStamp() - this.m_cp2077GigXpStamp;
  if age < 0.0 || age > 1.0 {
    this.m_cp2077GigLevelPending = false;
    this.m_cp2077GigStreetCredPending = false;
    return false;
  }
  if Equals(type, gamedataProficiencyType.Level) && this.m_cp2077GigLevelPending {
    this.m_cp2077GigLevelPending = false;
    return true;
  }
  if Equals(type, gamedataProficiencyType.StreetCred) && this.m_cp2077GigStreetCredPending {
    this.m_cp2077GigStreetCredPending = false;
    return true;
  }
  return false;
}

@wrapMethod(RPGManager)
public final static func GiveReward(gi: GameInstance, rewardID: TweakDBID, amount: Int32, opt target: StatsObjectID, opt moneyMultiplier: Float) {
  if IsGigReward(rewardID) {
    let player = GameInstance.GetPlayerSystem(gi).GetLocalPlayerControlledGameObject() as PlayerPuppet;
    if IsDefined(player) {
      let expArr: [wref<XPPoints_Record>];
      TweakDBInterface.GetRewardBaseRecord(rewardID).Experience(expArr);
      let i = 0;
      while i < ArraySize(expArr) {
        let expType = expArr[i].Type().Type();
        if Equals(expType, gamedataProficiencyType.Level) {
          player.m_cp2077GigLevelPending = true;
          player.m_cp2077GigXpStamp = GameInstance.GetTimeSystem(gi).GetGameTimeStamp();
        } else if Equals(expType, gamedataProficiencyType.StreetCred) {
          player.m_cp2077GigStreetCredPending = true;
          player.m_cp2077GigXpStamp = GameInstance.GetTimeSystem(gi).GetGameTimeStamp();
        }
        i += 1;
      }
    }
  }
  wrappedMethod(gi, rewardID, amount, target, moneyMultiplier);
}

@wrapMethod(PlayerPuppet)
protected cb func OnExperienceGained(evt: ExperiencePointsEvent) -> Bool {
  if !evt.isDebug && evt.amount > 0 && this.CP2077ConsumeGigXp(evt.type) {
    evt.amount *= GigXpMultiplier();
  }
  return wrappedMethod(evt);
}
