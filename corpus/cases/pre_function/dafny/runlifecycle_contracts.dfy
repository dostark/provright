include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  function StepPre(s: State): bool {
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
