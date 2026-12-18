module RunLifecycleModel {
  datatype State = Pending | Running | Cancelled | Done

  const Label: string := "run lifecycle"

  ghost predicate Init(s: State) {
    s.Pending?
  }

  ghost predicate Next(s: State, t: State) {
    match s
    case Pending => t.Running?
    case Running => t.Done? || t.Cancelled?
    case Cancelled => t.Cancelled?
    case Done => false
  }

  ghost predicate CancelledNeverDone(s: State, t: State) {
    s.Cancelled? ==> t.Cancelled?
  }

  lemma NextKeepsCancelledNeverDone(s: State, t: State)
    requires Next(s, t)
    ensures CancelledNeverDone(s, t)
  {
  }

  lemma CriterionWitness()
    ensures exists s: State, t: State :: Next(s, t) && CancelledNeverDone(s, t)
  {
    assert Next(Cancelled, Cancelled);
  }
}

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
}
