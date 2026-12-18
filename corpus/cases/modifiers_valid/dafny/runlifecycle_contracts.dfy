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

  opaque function Hidden(): int {
    1
  }

  twostate lemma Two(x: int)
    ensures x == x
  {
  }

  least predicate Least() {
    true
  }

  greatest predicate Greatest() {
    true
  }
}
