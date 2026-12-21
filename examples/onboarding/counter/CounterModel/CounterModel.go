// Package CounterModel
// Dafny module CounterModel compiled into Go

package CounterModel

import (
	os "os"

	m__System "github.com/dafny-lang/DafnyRuntimeGo/v4/System_"
	_dafny "github.com/dafny-lang/DafnyRuntimeGo/v4/dafny"
)

var _ = os.Args
var _ _dafny.Dummy__
var _ m__System.Dummy__

type Dummy__ struct{}

// Definition of datatype State
type State struct {
	Data_State_
}

func (_this State) Get_() Data_State_ {
	return _this.Data_State_
}

type Data_State_ interface {
	isState()
}

type CompanionStruct_State_ struct {
}

var Companion_State_ = CompanionStruct_State_{}

type State_Idle struct {
}

func (State_Idle) isState() {}

func (CompanionStruct_State_) Create_Idle_() State {
	return State{State_Idle{}}
}

func (_this State) Is_Idle() bool {
	_, ok := _this.Get_().(State_Idle)
	return ok
}

type State_Counting struct {
}

func (State_Counting) isState() {}

func (CompanionStruct_State_) Create_Counting_() State {
	return State{State_Counting{}}
}

func (_this State) Is_Counting() bool {
	_, ok := _this.Get_().(State_Counting)
	return ok
}

func (CompanionStruct_State_) Default() State {
	return Companion_State_.Create_Idle_()
}

func (_ CompanionStruct_State_) AllSingletonConstructors() _dafny.Iterator {
	i := -1
	return func() (interface{}, bool) {
		i++
		switch i {
		case 0:
			return Companion_State_.Create_Idle_(), true
		case 1:
			return Companion_State_.Create_Counting_(), true
		default:
			return State{}, false
		}
	}
}

func (_this State) String() string {
	switch _this.Get_().(type) {
	case nil:
		return "null"
	case State_Idle:
		{
			return "CounterModel.State.Idle"
		}
	case State_Counting:
		{
			return "CounterModel.State.Counting"
		}
	default:
		{
			return "<unexpected>"
		}
	}
}

func (_this State) Equals(other State) bool {
	switch _this.Get_().(type) {
	case State_Idle:
		{
			_, ok := other.Get_().(State_Idle)
			return ok
		}
	case State_Counting:
		{
			_, ok := other.Get_().(State_Counting)
			return ok
		}
	default:
		{
			return false // unexpected
		}
	}
}

func (_this State) EqualsGeneric(other interface{}) bool {
	typed, ok := other.(State)
	return ok && _this.Equals(typed)
}

func Type_State_() _dafny.TypeDescriptor {
	return type_State_{}
}

type type_State_ struct {
}

func (_this type_State_) Default() interface{} {
	return Companion_State_.Default()
}

func (_this type_State_) String() string {
	return "CounterModel.State"
}
func (_this State) ParentTraits_() []*_dafny.TraitID {
	return [](*_dafny.TraitID){}
}

var _ _dafny.TraitOffspring = State{}

// End of datatype State
