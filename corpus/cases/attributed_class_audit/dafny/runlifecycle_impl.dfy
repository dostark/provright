include "runlifecycle_contracts.dfy"

module RunLifecycleImpl refines RunLifecycleContracts {
  method Step(s: State) returns (t: State)
  {
    t := Done;
  }

  class {:foo} A {
    lemma {:axiom} M()
  }

  class {:foo} B {
    lemma {:axiom} M()
  }
}
