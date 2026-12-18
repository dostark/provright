include "runlifecycle_contracts.dfy"

module RunLifecycleImpl refines RunLifecycleContracts {
  method Step(s: State) returns (t: State)
  {
    var i := 0;
    while i < 2
      invariant 0 <= i <= 2
      decreases 2 - i
    {
      i := i + 1;
    }
    t := Done;
  }
}
