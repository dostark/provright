module Bag {
  method Compare() returns (b: bool) {
    var a: multiset<int> := multiset{};
    var c := a[0 := 18446744073709551616];
    assert c[0] != a[0];
    b := a == c;
  }
}
