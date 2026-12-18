package gate

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// The token classes of the fact extractor.
const (
	classIdent  = "ident"
	classArray  = "array"
	classBV     = "bv"
	classString = "string"
	classChar   = "char"
)

// tokenFields is the number of fields of a token in the facts: line, column, class and text.
const tokenFields = 4

// factToken is one token of Dafny's scanner: comments and white space are not tokens. The facts
// write it as the array [line, column, class, text], so a file's tokens stay small.
type factToken struct {
	Line  int
	Col   int
	Class string
	Text  string
}

// MarshalJSON writes the token as its four-element array.
func (t factToken) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal([]any{t.Line, t.Col, t.Class, t.Text})
	if err != nil {
		return nil, fmt.Errorf("encode a token: %w", err)
	}
	return data, nil
}

// UnmarshalJSON reads the token from its four-element array.
func (t *factToken) UnmarshalJSON(data []byte) error {
	var fields []json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("decode a token: %w", err)
	}
	if len(fields) != tokenFields {
		return fmt.Errorf("decode a token: %d fields, want %d", len(fields), tokenFields)
	}
	for i, into := range []any{&t.Line, &t.Col, &t.Class, &t.Text} {
		if err := json.Unmarshal(fields[i], into); err != nil {
			return fmt.Errorf("decode a token: %w", err)
		}
	}
	return nil
}

// factFile holds the tokens of one file that Dafny read.
type factFile struct {
	Tokens []factToken `json:"tokens"`
}

// factInclude is one include directive, with the file that Dafny resolved it to.
type factInclude struct {
	From string `json:"from"`
	To   string `json:"to"`
	Line int    `json:"line"`
}

// factClause is a requires or ensures clause read as one call: the name that it calls and, for
// each argument, the plain name that it passes or an empty string. A clause that is not one
// call of a plain name has an empty Call.
type factClause struct {
	Call     string   `json:"call"`
	Args     []string `json:"args"`
	TypeArgs []string `json:"typeArgs,omitempty"`
}

// factParam is one in-parameter: its name, its written type and, after resolution, its canonical
// resolved type.
type factParam struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	ResolvedType string `json:"resolvedType,omitempty"`
}

// factDecl is one declaration of a module.
type factDecl struct {
	Kind       string       `json:"kind"`
	Name       string       `json:"name"`
	Line       int          `json:"line"`
	Ghost      bool         `json:"ghost"`
	Body       bool         `json:"body"`
	TypeParams int          `json:"typeParams"`
	Binders    []string     `json:"binders,omitempty"`
	Params     []factParam  `json:"params"`
	Requires   []factClause `json:"requires"`
	Ensures    []factClause `json:"ensures"`
}

// factImport is one import of a module.
type factImport struct {
	Target string `json:"target"`
	Opened bool   `json:"opened"`
	Line   int    `json:"line"`
}

// factModule is one module with its span, its imports and its declarations. Parent is empty for
// a top-level module.
type factModule struct {
	Name     string       `json:"name"`
	File     string       `json:"file"`
	Line     int          `json:"line"`
	Col      int          `json:"col"`
	EndLine  int          `json:"endLine"`
	EndCol   int          `json:"endCol"`
	Abstract bool         `json:"abstract"`
	Refines  string       `json:"refines"`
	Parent   string       `json:"parent"`
	Imports  []factImport `json:"imports"`
	Decls    []factDecl   `json:"decls"`
}

// factNode is one node of the parse tree, with the features of its kind that it uses.
type factNode struct {
	Kind     string   `json:"kind"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Features []string `json:"features,omitempty"`
}

// facts are what the fact extractor read from the parsed program, before resolution.
type facts struct {
	Files    map[string]factFile `json:"files"`
	Includes []factInclude       `json:"includes"`
	Modules  []factModule        `json:"modules"`
	Nodes    []factNode          `json:"nodes"`
}

// parseFacts reads facts whose paths are already relative to the dafny folder, as a recording
// holds them.
func parseFacts(data []byte) (*facts, error) {
	var f facts
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("decode the facts: %w", err)
	}
	return &f, nil
}

// decodeFacts reads the extractor's output and makes every path relative to the dafny folder, so
// a file of the folder is its bare name and a file outside it starts with "..".
func decodeFacts(data []byte, folder string) (*facts, error) {
	f, err := parseFacts(data)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return nil, fmt.Errorf("resolve the dafny folder: %w", err)
	}
	base, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve the dafny folder: %w", err)
	}
	rel := func(path string) string {
		if path == "" {
			return ""
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		r, err := filepath.Rel(base, path)
		if err != nil {
			return path
		}
		return filepath.ToSlash(r)
	}
	files := make(map[string]factFile, len(f.Files))
	for path, file := range f.Files {
		files[rel(path)] = file
	}
	f.Files = files
	for i := range f.Includes {
		f.Includes[i].From, f.Includes[i].To = rel(f.Includes[i].From), rel(f.Includes[i].To)
	}
	for i := range f.Modules {
		f.Modules[i].File = rel(f.Modules[i].File)
	}
	for i := range f.Nodes {
		f.Nodes[i].File = rel(f.Nodes[i].File)
	}
	f.Nodes = distinctNodes(f.Nodes)
	return f, nil
}

// distinctNodes sorts the nodes by file, line and kind and drops repeats: the rules read the
// nodes as a set.
func distinctNodes(nodes []factNode) []factNode {
	key := func(n factNode) string {
		return fmt.Sprintf("%s\x00%09d\x00%s\x00%s", n.File, n.Line, n.Kind, strings.Join(n.Features, ","))
	}
	slices.SortFunc(nodes, func(a, b factNode) int { return strings.Compare(key(a), key(b)) })
	return slices.CompactFunc(nodes, func(a, b factNode) bool { return key(a) == key(b) })
}

// encodeFacts writes facts in the form that a fixture records: compact, with sorted map keys.
func encodeFacts(f *facts) ([]byte, error) {
	data, err := json.Marshal(f)
	if err != nil {
		return nil, fmt.Errorf("encode the facts: %w", err)
	}
	return append(data, '\n'), nil
}

// inFolder reports whether a relative path names a file of the dafny folder itself.
func inFolder(path string) bool {
	return path != "" && !strings.Contains(path, "/")
}

// topModules returns the top-level modules of the folder's files, in file and line order.
func (f *facts) topModules() []*factModule {
	var out []*factModule
	for i := range f.Modules {
		m := &f.Modules[i]
		if m.Parent == "" && inFolder(m.File) {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b *factModule) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return out
}

// moduleAt returns the top-level module whose span holds a position of a file, or nil. Columns
// count from 1, as the scanner's do.
func (f *facts) moduleAt(file string, line, col int) *factModule {
	for _, m := range f.topModules() {
		if m.File != file {
			continue
		}
		afterStart := line > m.Line || (line == m.Line && col >= m.Col)
		beforeEnd := line < m.EndLine || (line == m.EndLine && col <= m.EndCol)
		if afterStart && beforeEnd {
			return m
		}
	}
	return nil
}

// canonical is the canonical form of one file for the lock: each token of Dafny's scanner on its
// own line, as its length in bytes, a colon and its bytes. The scanner drops comments and white
// space and keeps literals byte for byte. The length keeps two token streams apart even when
// their texts join to the same bytes.
func canonical(tokens []factToken) string {
	var b strings.Builder
	for _, t := range tokens {
		fmt.Fprintf(&b, "%d:%s\n", len(t.Text), t.Text)
	}
	return b.String()
}
