include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  type MyInt<T> = int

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

  lemma ArrowClause(x: int)
    ensures x as MyInt<int -> int> == x as MyInt<int -> int>
  {
  }

  lemma TupleClause(x: int, y: int)
    ensures x as MyInt<(int, int)> == x as MyInt<(int, int)>
  {
  }
}
