include "runlifecycle.dfy"

abstract module RunLifecycleContracts {
  import opened RunLifecycleModel

  predicate StepPre<T(==)>(s: State, a: T, b: T) {
    s.Running? && a == b
  }

  method Step<T(==)>(s: State, a: T, b: T) returns (t: State)
    requires StepPre<T>(s, a, b)
    ensures Next(s, t)

  lemma StepWitness()
    ensures StepPre<int>(Running, 0, 0)
  {
  }
}
