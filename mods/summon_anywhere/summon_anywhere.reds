// summon_anywhere: summon your vehicle without a road nearby.
//
// QuickSlotsManager.SummonVehicle passes spawnOnlyOnValidRoad to the vehicle system, which
// by default looks for a road position near you. We wrap the method and always pass false,
// so the vehicle can arrive where roads are scarce. Everything else (cooldown, force flag)
// stays as vanilla.
// Nothing is saved by us; turning the mod off needs no cleanup.
//
// Not verified in game: that the vehicle system then places the car sensibly, for example
// on open ground, and not inside a building or rock.

module PatchWire.SummonAnywhere

@wrapMethod(QuickSlotsManager)
public final func SummonVehicle(force: Bool, type: gamedataVehicleType, vehicle: TweakDBID, spawnOnlyOnValidRoad: Bool) {
  wrappedMethod(force, type, vehicle, false);
}
