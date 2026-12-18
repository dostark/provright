include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  type Empty = x: int | false witness *

  predicate StepPre(s: State) {
    s.Running?
  }

  method Step(s: State, e: Empty) returns (t: State)
    requires StepPre(s)
    ensures false

  lemma StepWitness()
    ensures StepPre(Running)
  {
  }
}
