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

  const Numbers: set<int> := {1, 2}

  ghost function Pick(x: int): int {
    match x
      case 0 => 1
      case _ => 2
  }

  lemma Braces(x: int)
    ensures Pick(x) == Pick(x)
  {
    var s: set<int> := {1, 2};
    var m: map<int, int> := map[1 := 2];
    var f := (y: int) => y + 1;
    assert f(0) == 1;
    match x
      case 0 =>
      case _ =>
  }
}
