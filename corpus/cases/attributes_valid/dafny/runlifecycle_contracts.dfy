include "runlifecycle.dfy"

abstract module {:order} RunLifecycleContracts {
  import opened RunLifecycleModel

  type {:alias} Alias = int

  predicate StepPre(s: State) {
    s.Running?
  }

  method Step(s: State) returns (t: State)
    requires {:pre} StepPre(s)
    ensures {:post} Next(s, t)

  lemma StepWitness()
    ensures {:wit} StepPre(Running)
  {
  }

  class K {
    lemma {:member} Extra()
      ensures true
    {
    }
  }
}
