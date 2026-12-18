include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  predicate StepPre<T>(s: State, x: T) {
    s.Running?
  }

  method Step<T(==)>(s: State, x: T) returns (t: State)
    requires StepPre<T>(s, x)
    ensures Next(s, t)

  lemma StepWitness()
    ensures StepPre<int>(Running, 0)
  {
  }
}
