module Helper {
  lemma Twice()
    ensures 1 == 1
  {
    assume {:axiom} 2 == 2;
    assume {:axiom} 3 == 3;
  }
}
