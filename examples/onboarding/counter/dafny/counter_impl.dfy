include "counter_contracts.dfy"

module CounterImpl refines CounterContracts {
  method Advance(s: State) returns (t: State) {
    t := Counting;
  }
}
