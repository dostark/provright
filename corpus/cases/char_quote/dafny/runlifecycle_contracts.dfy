include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  const Quote := '\''

  predicate StepPre(s: State) {
    s.Running?
  }

  method Step(s: State) returns (t: State)
    requires StepPre(s)
    ensures Next(s, t)

  lemma StepWitness()
    ensures StepPre(Running)
  {
  }
}
