include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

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

  predicate MPre(s: State) {
    s.Running?
  }

  lemma MWitness()
    ensures MPre(Running)
  {
  }

  class {:foo} K {
    static method M(s: State) returns (t: State)
      requires MPre(s)
      ensures Next(s, t)
  }
}
