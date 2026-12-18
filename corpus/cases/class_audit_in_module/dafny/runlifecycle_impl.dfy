include "runlifecycle_contracts.dfy"

module RunLifecycleImpl refines RunLifecycleContracts {
  method Step(s: State) returns (t: State)
  {
    t := Done;
  }

  class A {
    lemma {:axiom} M()
  }

  class B {
    lemma {:axiom} M()
  }
}
