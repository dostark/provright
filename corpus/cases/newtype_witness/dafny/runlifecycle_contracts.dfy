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

  newtype N = x: int | x > 0 witness 1 {
    predicate MPre(x: int) {
      x == 0
    }

    method M(x: int) returns (y: int)
      requires MPre(x)
      ensures y == x

    lemma MWitness()
      ensures MPre(0)
    {
    }
  }
}
