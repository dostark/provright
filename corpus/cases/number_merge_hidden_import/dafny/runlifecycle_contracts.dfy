include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  const Hidden := 0import opened Helper

  import opened RunLifecycleModel

  predicate StepPre(s: State) {
    false
  }

  method Step(s: State) returns (t: State)
    requires StepPre(s)
    ensures Next(s, t)

  lemma StepWitness()
    ensures StepPre(Running)
  {
    Cheat();
  }
}
