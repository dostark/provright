include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  type NoState = s: State | false witness *

  predicate StepPre(s: State) {
    s.Running?
  }

  method Step(s: NoState) returns (t: State)
    requires StepPre(s)
    ensures false

  lemma StepWitness()
    ensures StepPre(Running)
  {
  }
}
