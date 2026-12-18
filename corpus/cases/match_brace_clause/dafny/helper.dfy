module Helper {
  lemma Match(x: int)
    ensures match x {
      case 0 => true
      case _ => true
    }
  {
  }
}
