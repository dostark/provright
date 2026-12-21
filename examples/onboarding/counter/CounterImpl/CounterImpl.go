// Package CounterImpl
// Dafny module CounterImpl compiled into Go

package CounterImpl

import (
	os "os"

	m_CounterModel "example.com/provright/examples/counter/CounterModel"
	m__System "github.com/dafny-lang/DafnyRuntimeGo/v4/System_"
	_dafny "github.com/dafny-lang/DafnyRuntimeGo/v4/dafny"
)

var _ = os.Args
var _ _dafny.Dummy__
var _ m__System.Dummy__
var _ m_CounterModel.Dummy__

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
	return "CounterImpl.Default__"
}
func (_this *Default__) ParentTraits_() []*_dafny.TraitID {
	return [](*_dafny.TraitID){}
}

var _ _dafny.TraitOffspring = &Default__{}

func (_static *CompanionStruct_Default___) Advance(s m_CounterModel.State) m_CounterModel.State {
	var t m_CounterModel.State = m_CounterModel.Companion_State_.Default()
	_ = t
	t = m_CounterModel.Companion_State_.Create_Counting_()
	return t
}
func (_static *CompanionStruct_Default___) AdvancePre(s m_CounterModel.State) bool {
	return (s).Is_Idle()
}

// End of class Default__
