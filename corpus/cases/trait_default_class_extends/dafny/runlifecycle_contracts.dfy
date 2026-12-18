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

  trait T {
    predicate CarryPre(s: State) {
      s.Running?
    }

    method Carry(s: State) returns (t: State)
      requires CarryPre(s)
      ensures s == s
    {
      t := s;
    }

    lemma CarryWitness()
      ensures CarryPre(Running)
    {
    }
  }

  class C extends T {
    static predicate MPre(s: State) {
      s.Running?
    }

    static method M(s: State) returns (t: State)
      requires MPre(s)
      ensures Next(s, t)

    static lemma MWitness()
      ensures MPre(Running)
    {
    }

    lemma L()
      ensures true
    {
    }
  }
}
