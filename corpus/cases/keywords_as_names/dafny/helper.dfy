module Helper {
  function least(): int
  {
    1
  }

  const Value: int := least()

  function Check(): int
    ensures least() == 1
  {
    1
  }

  datatype greatest = least | other
}
