include "runlifecycle.dfy"

module RunLifecycleImpl {
  import opened RunLifecycleModel

  method Step(s: State) returns (t: State) {
    t := Done;
  }
}
