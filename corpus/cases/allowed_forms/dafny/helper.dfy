module Helper {
  ghost const G: int := 1
  type Alias<T> = set<T>
  type NonEmpty = s: set<int> | |s| > 0 witness {1}
  datatype Box<T> = Box({:trigger} x: T)

  function {:trigger} F<T>(x: T): int
    ensures F(x) == 0
    decreases 0
  {
    0
  }

  predicate {:trigger} P(x: int)
    decreases 0
  {
    x in {1, 2}
  }

  function Pick(x: int): int
  {
    match x
      case 0 => 1
      case _ => 2
  }

  lemma MatchClause(x: int)
    ensures match x
      case 0 => true
      case _ => true
  {
  }

  lemma Lam(x: int)
    ensures ((z: int) => z + 1)(x) == x + 1
  {
    var f := (z: int) => z + 1;
    var s: set<int> := {1, 2};
    var m: map<int, int> := map[1 := 2];
    assert f(0) == 1;
    assert 1 in s;
    assert m[1] == 2;
  }

  method {:trigger} M({:trigger} x: int) returns ({:trigger} y: int)
    requires P(x)
    ensures y == x || 1 in {1, 2}
    ensures map[1 := 2][1] == 2
    decreases 0
  {
    y := x;
  }
}
