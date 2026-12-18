include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  method Step(s: State) returns (t: State)
    requires true
    ensures Next(s, t)
}
