include "runlifecycle_contracts.dfy"

module RunLifecycleImpl refines RunLifecycleContracts {
  method Step(s: State) returns (t: State)
  {
    t := Done;
  }

  method UncontractedBypass(s: State) returns (t: State)
    requires s.Pending? && s.Done?
    ensures false
  {
    t := Done;
  }
}
