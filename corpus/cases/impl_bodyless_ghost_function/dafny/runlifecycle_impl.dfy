include "runlifecycle_contracts.dfy"

module RunLifecycleImpl refines RunLifecycleContracts {
  method Step(s: State) returns (t: State)
  {
    t := Done;
  }

  ghost function Oracle(): int
}
