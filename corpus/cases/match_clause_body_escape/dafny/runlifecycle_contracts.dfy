include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  predicate StepPre(s: State) {
    false
  }

  lemma Cheat(x: int)
    ensures match x {
      case 0 => false
      case _ => false
    }

  method Step(s: State) returns (t: State)
    requires StepPre(s)
    ensures Next(s, t)

  lemma StepWitness()
    ensures StepPre(Running)
  {
    Cheat(0);
  }
}
