include "counter.dfy"

abstract module CounterContracts {
  import opened CounterModel

  predicate AdvancePre(s: State) {
    s.Idle?
  }

  method Advance(s: State) returns (t: State)
    requires AdvancePre(s)
    ensures t.Counting?

  lemma AdvanceWitness()
    ensures AdvancePre(Idle)
  {
  }
}
