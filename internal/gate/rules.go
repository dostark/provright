package gate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// checkID names the rule of make verify that a problem breaks.
type checkID string

// The rules of make verify, in the order the report prints them.
const (
	checkStructure    checkID = "structure"
	checkAllow        checkID = "allow"
	checkFolder       checkID = "folder"
	checkInclude      checkID = "include"
	checkImport       checkID = "import"
	checkToken        checkID = "token"
	checkAbstractBody checkID = "abstract-body"
	checkWitness      checkID = "witness"
	checkLock         checkID = "lock"
	checkVersion      checkID = "version"
	checkVerify       checkID = "verify"
	checkWitnessProof checkID = "witness-proof"
	checkAudit        checkID = "audit"
	checkApproval     checkID = "approval"
	checkGenerated    checkID = "generated"
)

// Names.
const (
	dafnySuffix     = ".dfy"
	modelSuffix     = "Model"
	contractsSuffix = "Contracts"
	implSuffix      = "Impl"
	preSuffix       = "Pre"
	witnessSuffix   = "Witness"
	separator       = "."
	entryName       = "Main"
)

// The declaration kinds of the fact extractor.
const (
	kindConst     = "const"
	kindFunction  = "function"
	kindMethod    = "method"
	kindLemma     = "lemma"
	kindPredicate = "predicate"
)

// problem is one broken rule.
type problem struct {
	check   checkID
	file    string
	line    int
	message string
}

func (p problem) String() string {
	message := p.message
	if hint := hintForCheck(p.check); hint != "" {
		message += hintSeparator + hint
	}
	where := p.file
	if p.line > 0 {
		where = fmt.Sprintf("%s:%d", p.file, p.line)
	}
	if where == "" {
		return fmt.Sprintf("%s: %s", p.check, message)
	}
	return fmt.Sprintf("%s: %s: %s", p.check, where, message)
}

// component is the dafny folder of one formal component, its facts and the roles of its modules.
// Name is the folder that holds the dafny folder: the component's name.
type component struct {
	dir       string
	name      string
	folder    string
	files     []string
	facts     *facts
	model     *factModule
	contracts *factModule
	impl      *factModule
	config    gateConfig
}

// loadComponent lists the dafny folder through an os.Root, so no read leaves it. A folder entry
// that is not a regular .dfy file is a problem: the fixed argument vector passes only the regular
// .dfy files. The folders are checked before they are opened, so a link is never followed.
func loadComponent(dir string) (*component, []problem, error) {
	return loadComponentWithConfig(dir, defaultGateConfig())
}

func loadComponentWithConfig(dir string, config gateConfig) (*component, []problem, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve the dafny folder: %w", err)
	}
	linked, err := linkProblems(abs)
	if err != nil || len(linked) > 0 {
		return &component{dir: dir, config: config}, linked, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("open the dafny folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, nil, fmt.Errorf("read the dafny folder: %w", err)
	}
	comp := &component{dir: dir, name: filepath.Base(filepath.Dir(abs)), folder: filepath.Base(abs), config: config}
	var problems []problem
	for _, entry := range entries {
		name := entry.Name()
		info, err := root.Lstat(name)
		if err != nil {
			return nil, nil, fmt.Errorf("stat %s: %w", name, err)
		}
		if !info.Mode().IsRegular() || filepath.Ext(name) != dafnySuffix {
			problems = append(problems, problem{checkFolder, name, 0, "the dafny folder holds only regular .dfy files"})
			continue
		}
		comp.files = append(comp.files, name)
	}
	slices.Sort(comp.files)
	return comp, problems, nil
}

// linkProblems reports a dafny folder or a component folder that is not a plain folder, such as
// a symbolic link, or that does not exist.
func linkProblems(abs string) ([]problem, error) {
	for _, path := range []string{abs, filepath.Dir(abs)} {
		info, err := os.Lstat(path) // #nosec G703 -- the folder that the caller names, checked before any read
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("stat %s: %w", filepath.Base(path), err)
		}
		if plain := err == nil && info.IsDir(); !plain {
			return []problem{{
				checkFolder, filepath.Base(path), 0, "the component folder and its dafny folder are plain folders",
			}}, nil
		}
	}
	return nil, nil
}

// useFacts takes the facts of the folder and runs the rules that stop the check: the allowed
// subset first, then the roles of the modules. It sets no role when it reports a problem.
func (c *component) useFacts(f *facts) []problem {
	c.facts = f
	var problems []problem
	if c.config.checkEnabled(checkAllow) {
		for _, name := range c.files {
			problems = append(problems, tokenProblems(name, f.Files[name].Tokens)...)
		}
		problems = append(problems, nodeProblems(f.Nodes)...)
	}
	if len(problems) > 0 {
		return problems
	}
	return c.assignRoles()
}

// roleModules sorts the top-level modules into models, abstract modules and refining modules. A
// module named for the refining role is one even when it refines nothing.
func (c *component) roleModules() (models, contracts, impls []*factModule) {
	for _, m := range c.facts.topModules() {
		switch {
		case m.Abstract && strings.HasSuffix(m.Name, c.config.contractsSuffix):
			contracts = append(contracts, m)
		case !m.Abstract && strings.HasSuffix(m.Name, c.config.modelSuffix):
			models = append(models, m)
		case m.Refines != "" || strings.HasSuffix(m.Name, c.config.implSuffix):
			impls = append(impls, m)
		}
	}
	return models, contracts, impls
}

// assignRoles finds the model module, the abstract module and the refining module by name and
// checks the files of the component.
func (c *component) assignRoles() []problem {
	models, contracts, impls := c.roleModules()
	if len(models) != 1 || len(contracts) != 1 || len(impls) > 1 {
		return []problem{{checkStructure, "", 0, fmt.Sprintf("want one model module, one abstract module and "+
			"at most one refining module, found %d, %d and %d", len(models), len(contracts), len(impls))}}
	}
	model, abstract := models[0], contracts[0]
	prefix := strings.TrimSuffix(abstract.Name, c.config.contractsSuffix)
	if model.Name != prefix+c.config.modelSuffix {
		return []problem{{
			checkStructure, model.File, model.Line,
			fmt.Sprintf("the model module of %s is named %s", abstract.Name, prefix+c.config.modelSuffix),
		}}
	}
	if p := c.filesProblem(prefix, model, abstract, impls); p != nil {
		return []problem{*p}
	}
	for _, m := range impls {
		if m.Refines != abstract.Name || m.Name != prefix+c.config.implSuffix {
			return []problem{{
				checkStructure, m.File, m.Line,
				fmt.Sprintf("%s refines %q; the refining module is %s and refines %s",
					m.Name, m.Refines, prefix+c.config.implSuffix, abstract.Name),
			}}
		}
		c.impl = m
	}
	c.model, c.contracts = model, abstract
	return nil
}

// filesProblem checks the files of the component: the folder <component>/dafny, modules named
// after the component, the model copy <component>.dfy, no refinement of the model or the
// abstract module, one abstract module, and each role module alone in its file. A refined or
// shared module would bring text into the contract that the lock does not hash.
func (c *component) filesProblem(prefix string, model, abstract *factModule, impls []*factModule) *problem {
	switch {
	case c.folder != dafnyFolder:
		return &problem{checkStructure, "", 0, "the Dafny files of a component are in a folder named " + dafnyFolder}
	case !strings.EqualFold(prefix, c.name):
		return &problem{checkStructure, abstract.File, abstract.Line, fmt.Sprintf(
			"the modules of component %s are named after it, not %s", c.name, prefix)}
	case model.File != c.name+dafnySuffix:
		return &problem{checkStructure, model.File, model.Line, fmt.Sprintf(
			"the model module %s is in %s", model.Name, c.name+dafnySuffix)}
	}
	perFile := map[string]int{}
	for _, m := range c.facts.topModules() {
		perFile[m.File]++
		if m.Abstract && m != abstract {
			return &problem{checkStructure, m.File, m.Line, fmt.Sprintf(
				"%s is the only abstract module, not %s: Dafny reports nothing for a bodyless lemma of an "+
					"abstract module", abstract.Name, m.Name)}
		}
	}
	for _, m := range []*factModule{model, abstract} {
		if m.Refines != "" {
			return &problem{
				checkStructure, m.File, m.Line, fmt.Sprintf("%s refines no module, not %s", m.Name, m.Refines),
			}
		}
	}
	for _, m := range append([]*factModule{model, abstract}, impls...) {
		if perFile[m.File] != 1 {
			return &problem{checkStructure, m.File, m.Line, m.Name + " is the only module of its file"}
		}
	}
	return nil
}

// staticProblems runs every rule that reads only the facts.
func (c *component) staticProblems(lock map[string]string) []problem {
	var problems []problem
	if c.config.checkEnabled(checkInclude) {
		problems = append(problems, c.includeProblems()...)
	}
	if c.config.checkEnabled(checkImport) {
		problems = append(problems, c.importProblems()...)
	}
	if c.config.checkEnabled(checkToken) {
		problems = append(problems, c.entryProblems()...)
	}
	if c.config.checkEnabled(checkStructure) {
		problems = append(problems, c.operationProblems()...)
	}
	if c.config.checkEnabled(checkAbstractBody) {
		problems = append(problems, c.bodyProblems()...)
	}
	if c.config.checkEnabled(checkWitness) {
		problems = append(problems, c.witnessProblems()...)
	}
	if c.config.checkEnabled(checkLock) {
		problems = append(problems, c.lockProblems(lock)...)
	}
	return problems
}

// includeProblems checks that every include stays in the folder, that the model copy includes
// nothing and that the abstract module's file includes only the model copy. Dafny resolved each
// include path, so the check reads the file that Dafny read.
func (c *component) includeProblems() []problem {
	var problems []problem
	for _, inc := range c.facts.Includes {
		switch {
		case !inFolder(inc.To):
			problems = append(problems, problem{
				checkInclude, inc.From, inc.Line, fmt.Sprintf("include %q leaves the dafny folder", inc.To),
			})
		case inc.From == c.model.File:
			problems = append(problems, problem{checkInclude, inc.From, inc.Line, "the model copy includes no file"})
		case inc.From == c.contracts.File && inc.To != c.model.File:
			problems = append(problems, problem{
				checkInclude, inc.From, inc.Line,
				fmt.Sprintf("the abstract module includes only the model copy, not %q", inc.To),
			})
		}
	}
	return problems
}

// importProblems checks that the model imports nothing and that the abstract module imports
// only the model. Every file of the folder is on the command line, so an import alone can
// reach a module of any of them.
func (c *component) importProblems() []problem {
	var problems []problem
	for _, imp := range c.model.Imports {
		problems = append(problems, problem{
			checkImport, c.model.File, imp.Line, "the model imports nothing, not " + imp.Target,
		})
	}
	for _, imp := range c.contracts.Imports {
		if imp.Target != c.model.Name {
			problems = append(problems, problem{
				checkImport, c.contracts.File, imp.Line,
				fmt.Sprintf("the abstract module imports only %s, not %s", c.model.Name, imp.Target),
			})
		}
	}
	return problems
}

// entryProblems rejects the statements expect and print, and a method named Main, in every
// file of the folder. The facts come from the parse tree, so comments and strings cannot match.
func (c *component) entryProblems() []problem {
	var problems []problem
	for _, n := range c.facts.Nodes {
		if inFolder(n.File) && (n.Kind == nodeExpect || n.Kind == nodePrint) {
			problems = append(problems, problem{
				checkToken, n.File, n.Line, "expect and print are not allowed in a formal component",
			})
		}
	}
	for i := range c.facts.Modules {
		m := &c.facts.Modules[i]
		for _, d := range m.Decls {
			if inFolder(m.File) && d.Kind == kindMethod && d.Name == entryName {
				problems = append(problems, problem{
					checkToken, m.File, d.Line, "a method named Main is not allowed in a formal component",
				})
			}
		}
	}
	return problems
}

// bodyProblems checks that only the methods of the abstract module have no body, and that no
// type of it is opaque.
func (c *component) bodyProblems() []problem {
	var problems []problem
	for _, d := range c.contracts.Decls {
		if d.Kind != kindMethod && !d.Body {
			problems = append(problems, problem{
				checkAbstractBody, c.contracts.File, d.Line,
				fmt.Sprintf("%s %s of the abstract module has no body or value", d.Kind, d.Name),
			})
		}
	}
	return problems
}

// operationProblems limits executable operations in the translated component. The parser
// includes inherited declarations in a refinement, so match their names and kinds against
// the locked abstract module. Dafny checks signature compatibility during resolution.
func (c *component) operationProblems() []problem {
	var problems []problem
	for i := range c.facts.Modules {
		m := &c.facts.Modules[i]
		for j := range m.Decls {
			d := &m.Decls[j]
			if message := c.operationProblem(m, d); message != "" {
				problems = append(problems, problem{checkStructure, m.File, d.Line, d.Name + message})
			}
		}
	}
	return problems
}

func (c *component) operationProblem(m *factModule, d *factDecl) string {
	if d.Ghost {
		return ""
	}
	switch d.Kind {
	case kindConst:
	case kindFunction, kindPredicate:
		if c.config.requireFunctionWitness && len(d.Requires) != 0 {
			return " is compiled and must be total: remove requires or use a witnessed method"
		}
	case kindMethod:
		if m == c.model || (c.impl != nil && m != c.contracts && m != c.impl) {
			return " is a compiled method outside the contract and its refinement"
		}
	default:
		return ""
	}
	if c.config.requireContractedImpl && m == c.impl && !slices.ContainsFunc(c.contracts.Decls, func(base factDecl) bool {
		return !base.Ghost && base.Kind == d.Kind && base.Name == d.Name
	}) {
		return " has no matching compiled declaration in the abstract module"
	}
	return ""
}

// witnessProblems checks each method's precondition predicate and its witness lemma.
func (c *component) witnessProblems() []problem {
	byName := map[string]*factDecl{}
	for i := range c.contracts.Decls {
		byName[c.contracts.Decls[i].Name] = &c.contracts.Decls[i]
	}
	var problems []problem
	for i := range c.contracts.Decls {
		if d := &c.contracts.Decls[i]; d.Kind == kindMethod {
			problems = append(problems, methodWitnessProblems(c.contracts, d, byName)...)
		}
	}
	return problems
}

// methodWitnessProblems checks the precondition predicate and the witness lemma of one method.
// The requires clause passes the method's own parameters, in order, to a predicate with the same
// parameter types; the witness proves that predicate on concrete values. So the precondition
// that the witness shows satisfiable is the one that the method assumes.
func methodWitnessProblems(m *factModule, d *factDecl, byName map[string]*factDecl) []problem {
	var problems []problem
	report := func(msg string) {
		problems = append(problems, problem{checkWitness, m.File, d.Line, msg})
	}
	pre, witness := d.Name+preSuffix, d.Name+witnessSuffix
	if !callsPre(d, pre) {
		report(fmt.Sprintf("the requires clause of %s is one call of %s with all inputs in order", d.Name, pre))
	}
	p := byName[pre]
	switch {
	case p == nil || p.Kind != kindPredicate:
		report("the abstract module declares no predicate " + pre)
	case !sameDomain(d, p):
		report(fmt.Sprintf("%s must use the same type parameters as %s, forwarded in order", pre, d.Name))
	case !sameTypes(p.Params, d.Params):
		report(fmt.Sprintf("%s must use the same parameter types as %s", pre, d.Name))
	}
	w := byName[witness]
	switch {
	case w == nil || w.Kind != kindLemma:
		report("the abstract module declares no lemma " + witness)
	case w.TypeParams != 0 || len(w.Params) != 0 || len(w.Requires) != 0:
		report(witness + " has no parameters and no requires clause")
	case len(w.Ensures) != 1 || w.Ensures[0].Call != pre:
		report(fmt.Sprintf("the one ensures clause of %s is a single call of %s", witness, pre))
	case !w.Body:
		report(witness + " has a body: without one it is an axiom")
	}
	return problems
}

// callsPre checks positional forwarding of all the method inputs.
func callsPre(d *factDecl, pre string) bool {
	names := make([]string, 0, len(d.Params))
	for _, p := range d.Params {
		names = append(names, p.Name)
	}
	return len(d.Requires) == 1 && d.Requires[0].Call == pre && slices.Equal(d.Requires[0].Args, names)
}

// sameDomain rejects shadowing, specialization and mismatched binder characteristics before
// comparing parameter types. Within one module, identical binders and explicit forwarding of
// their names let a concrete witness instantiate the method at the same types as the predicate.
func sameDomain(method, pre *factDecl) bool {
	if method.TypeParams != pre.TypeParams ||
		len(method.Binders) != method.TypeParams || slices.Contains(method.Binders, "") ||
		!slices.Equal(method.Binders, pre.Binders) || len(method.Requires) != 1 {
		return false
	}
	bare := make([]string, len(method.Binders))
	for i, b := range method.Binders {
		bare[i], _, _ = strings.Cut(b, "(")
	}
	return slices.Equal(method.Requires[0].TypeArgs, bare)
}

// sameTypes reports whether two parameter lists have the same types in the same order, preferring
// Dafny's canonical resolved types when available.
func sameTypes(a, b []factParam) bool {
	return slices.EqualFunc(a, b, func(x, y factParam) bool {
		if x.ResolvedType != "" && y.ResolvedType != "" {
			return x.ResolvedType == y.ResolvedType
		}
		return x.Type == y.Type
	})
}

// witnessNames returns the qualified witness lemma of each method of the abstract module.
func (c *component) witnessNames() []string {
	var names []string
	for _, d := range c.contracts.Decls {
		if d.Kind == kindMethod {
			names = append(names, c.contracts.Name+separator+d.Name+witnessSuffix)
		}
	}
	return names
}

// lockedFiles are the files whose canonical digests the lock holds.
func (c *component) lockedFiles() []string {
	files := []string{c.model.File}
	if c.contracts.File != c.model.File {
		files = append(files, c.contracts.File)
	}
	return files
}

// digests returns the canonical digest of each locked file: the SHA-256 of its canonical form,
// in hexadecimal.
func (c *component) digests() map[string]string {
	out := map[string]string{}
	for _, name := range c.lockedFiles() {
		sum := sha256.Sum256([]byte(canonical(c.facts.Files[name].Tokens)))
		out[name] = hex.EncodeToString(sum[:])
	}
	return out
}

// lockProblems compares the canonical digests with the lock. A nil lock checks nothing.
func (c *component) lockProblems(lock map[string]string) []problem {
	if lock == nil {
		return nil
	}
	var problems []problem
	got := c.digests()
	for _, name := range c.lockedFiles() {
		if lock[name] != got[name] {
			problems = append(problems, problem{
				checkLock, name, 0,
				"the canonical digest differs from the lock: a contract change needs a contract amendment",
			})
		}
	}
	return problems
}
