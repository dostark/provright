// Package RunLifecycleModel
// Dafny module RunLifecycleModel compiled into Go

package RunLifecycleModel

import (
	os "os"

	m__System "github.com/dafny-lang/DafnyRuntimeGo/v4/System_"
	_dafny "github.com/dafny-lang/DafnyRuntimeGo/v4/dafny"
)

var _ = os.Args
var _ _dafny.Dummy__
var _ m__System.Dummy__

type Dummy__ struct{}

// Definition of class Default__
type Default__ struct {
	dummy byte
}

func New_Default___() *Default__ {
	_this := Default__{}

	return &_this
}

type CompanionStruct_Default___ struct {
}

var Companion_Default___ = CompanionStruct_Default___{}

func (_this *Default__) Equals(other *Default__) bool {
	return _this == other
}

func (_this *Default__) EqualsGeneric(x interface{}) bool {
	other, ok := x.(*Default__)
	return ok && _this.Equals(other)
}

func (*Default__) String() string {
	return "RunLifecycleModel.Default__"
}
func (_this *Default__) ParentTraits_() []*_dafny.TraitID {
	return [](*_dafny.TraitID){}
}

var _ _dafny.TraitOffspring = &Default__{}

func (_static *CompanionStruct_Default___) Init(s State) bool {
	return (s).Is_Pending()
}
func (_static *CompanionStruct_Default___) Next(s State, t State) bool {
	var _source0 State = s
	_ = _source0
	{
		if _source0.Is_Pending() {
			return (t).Is_Running()
		}
	}
	{
		if _source0.Is_Running() {
			return ((t).Is_Done()) || ((t).Is_Cancelled())
		}
	}
	{
		if _source0.Is_Cancelled() {
			return (t).Is_Cancelled()
		}
	}
	{
		return false
	}
}
func (_static *CompanionStruct_Default___) CancelledNeverDone(s State, t State) bool {
	return !((s).Is_Cancelled()) || (!((t).Is_Done()))
}
func (_static *CompanionStruct_Default___) Label() _dafny.Sequence {
	return _dafny.UnicodeSeqOfUtf8Bytes("run lifecycle")
}

// End of class Default__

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

type State_Pending struct {
}

func (State_Pending) isState() {}

func (CompanionStruct_State_) Create_Pending_() State {
	return State{State_Pending{}}
}

func (_this State) Is_Pending() bool {
	_, ok := _this.Get_().(State_Pending)
	return ok
}

type State_Running struct {
}

func (State_Running) isState() {}

func (CompanionStruct_State_) Create_Running_() State {
	return State{State_Running{}}
}

func (_this State) Is_Running() bool {
	_, ok := _this.Get_().(State_Running)
	return ok
}

type State_Cancelled struct {
}

func (State_Cancelled) isState() {}

func (CompanionStruct_State_) Create_Cancelled_() State {
	return State{State_Cancelled{}}
}

func (_this State) Is_Cancelled() bool {
	_, ok := _this.Get_().(State_Cancelled)
	return ok
}

type State_Done struct {
}

func (State_Done) isState() {}

func (CompanionStruct_State_) Create_Done_() State {
	return State{State_Done{}}
}

func (_this State) Is_Done() bool {
	_, ok := _this.Get_().(State_Done)
	return ok
}

func (CompanionStruct_State_) Default() State {
	return Companion_State_.Create_Pending_()
}

func (_ CompanionStruct_State_) AllSingletonConstructors() _dafny.Iterator {
	i := -1
	return func() (interface{}, bool) {
		i++
		switch i {
		case 0:
			return Companion_State_.Create_Pending_(), true
		case 1:
			return Companion_State_.Create_Running_(), true
		case 2:
			return Companion_State_.Create_Cancelled_(), true
		case 3:
			return Companion_State_.Create_Done_(), true
		default:
			return State{}, false
		}
	}
}

func (_this State) String() string {
	switch _this.Get_().(type) {
	case nil:
		return "null"
	case State_Pending:
		{
			return "RunLifecycleModel.State.Pending"
		}
	case State_Running:
		{
			return "RunLifecycleModel.State.Running"
		}
	case State_Cancelled:
		{
			return "RunLifecycleModel.State.Cancelled"
		}
	case State_Done:
		{
			return "RunLifecycleModel.State.Done"
		}
	default:
		{
			return "<unexpected>"
		}
	}
}

func (_this State) Equals(other State) bool {
	switch _this.Get_().(type) {
	case State_Pending:
		{
			_, ok := other.Get_().(State_Pending)
			return ok
		}
	case State_Running:
		{
			_, ok := other.Get_().(State_Running)
			return ok
		}
	case State_Cancelled:
		{
			_, ok := other.Get_().(State_Cancelled)
			return ok
		}
	case State_Done:
		{
			_, ok := other.Get_().(State_Done)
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
	return "RunLifecycleModel.State"
}
func (_this State) ParentTraits_() []*_dafny.TraitID {
	return [](*_dafny.TraitID){}
}

var _ _dafny.TraitOffspring = State{}

// End of datatype State
