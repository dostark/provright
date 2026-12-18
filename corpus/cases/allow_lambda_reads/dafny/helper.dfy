module Helper {
  method F() {
    var g := (a: int) reads {} => a;
    assert g(1) == 1;
  }
}
