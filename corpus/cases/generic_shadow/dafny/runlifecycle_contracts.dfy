include "runlifecycle.dfy"
abstract module RunLifecycleContracts {
  import opened RunLifecycleModel
  type T = x: int | false witness *
  predicate StepPre<T>(s: State, e: T) { s.Running? }
  method Step(s: State, e: T) returns (t: State)
    requires StepPre<T>(s, e)
    ensures false
  lemma StepWitness()
    ensures StepPre<int>(Running, 0)
  {}
}
