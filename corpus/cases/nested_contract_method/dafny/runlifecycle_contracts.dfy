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

  module Hidden {
    import opened RunLifecycleModel

    method Skip(s: State) returns (t: State)
      requires s.Running?
      ensures Next(s, t)
    {
      t := Done;
    }
  }
}
