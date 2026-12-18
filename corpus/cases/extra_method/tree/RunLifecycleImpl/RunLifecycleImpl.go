// Package RunLifecycleImpl
// Dafny module RunLifecycleImpl compiled into Go

package RunLifecycleImpl

import (
	os "os"

	m_RunLifecycleModel "example.com/formal/internal/verified/runlifecycle/RunLifecycleModel"
	m__System "github.com/dafny-lang/DafnyRuntimeGo/v4/System_"
	_dafny "github.com/dafny-lang/DafnyRuntimeGo/v4/dafny"
)

var _ = os.Args
var _ _dafny.Dummy__
var _ m__System.Dummy__
var _ m_RunLifecycleModel.Dummy__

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
	return "RunLifecycleImpl.Default__"
}
func (_this *Default__) ParentTraits_() []*_dafny.TraitID {
	return [](*_dafny.TraitID){}
}

var _ _dafny.TraitOffspring = &Default__{}

func (_static *CompanionStruct_Default___) Step(s m_RunLifecycleModel.State) m_RunLifecycleModel.State {
	var t m_RunLifecycleModel.State = m_RunLifecycleModel.Companion_State_.Default()
	_ = t
	t = m_RunLifecycleModel.Companion_State_.Create_Done_()
	return t
}
func (_static *CompanionStruct_Default___) UncontractedBypass(s m_RunLifecycleModel.State) m_RunLifecycleModel.State {
	var t m_RunLifecycleModel.State = m_RunLifecycleModel.Companion_State_.Default()
	_ = t
	t = m_RunLifecycleModel.Companion_State_.Create_Done_()
	return t
}
func (_static *CompanionStruct_Default___) StepPre(s m_RunLifecycleModel.State) bool {
	return (s).Is_Running()
}

// End of class Default__
