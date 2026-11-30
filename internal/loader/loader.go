package loader

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/emlang-project/emlang/internal/ast"
	"github.com/emlang-project/emlang/internal/parser"
)

// Kind tells what went wrong in an Error.
type Kind int

const (
	// KindParse is a file that is not a valid Emlang document.
	KindParse Kind = iota
	// KindImport is an import that cannot be resolved: missing file,
	// cycle, several documents in an imported file, or a slice or
	// timeline name defined twice.
	KindImport
)

// Link is one step of an import chain: the file that holds an import and
// the line of that import.
type Link struct {
	File string
	Line int
}

func (l Link) String() string { return fmt.Sprintf("%s:%d", l.File, l.Line) }

// Error is an error in one file of an import set.
type Error struct {
	Kind   Kind
	File   string // name of the file at fault, as shown to the user
	Line   int    // 0 when the position is in the message or unknown
	Column int
	Chain  []Link // imports that lead to File, from the main file; empty for the main file
	Err    error
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.File)
	if e.Line > 0 {
		fmt.Fprintf(&b, ":%d:%d", e.Line, e.Column)
	}
	b.WriteString(": ")
	b.WriteString(e.Err.Error())
	if len(e.Chain) > 0 {
		b.WriteString(" (import chain: ")
		b.WriteString(chainText(e.Chain))
		b.WriteString(")")
	}
	return b.String()
}

func (e *Error) Unwrap() error { return e.Err }

func chainText(chain []Link) string {
	parts := make([]string, len(chain))
	for i, l := range chain {
		parts[i] = l.String()
	}
	return strings.Join(parts, " -> ")
}

// Loader reads files through ReadFile and shows their names through Name.
// Names are slash-separated paths.
type Loader struct {
	// ReadFile returns the content of a file. When nil, the loader reads
	// from the OS file system, with readRegularFile.
	ReadFile func(name string) ([]byte, error)
	// Name returns the name of a file shown in errors and set in the
	// File fields of the AST. When nil, the name is used as is.
	Name func(name string) string
}

func (l *Loader) readFile(name string) ([]byte, error) {
	if l.ReadFile != nil {
		return l.ReadFile(name)
	}
	return readRegularFile(filepath.FromSlash(name))
}

func (l *Loader) name(name string) string {
	if l.Name != nil {
		return l.Name(name)
	}
	return name
}

// Load reads the file name as the main document and assembles it with
// the files it imports. An error reading the main file is returned as is.
func (l *Loader) Load(name string) (*ast.Document, error) {
	name = path.Clean(name)
	src, err := l.readFile(name)
	if err != nil {
		return nil, err
	}
	return l.LoadSource(name, path.Dir(name), src)
}

// LoadSource assembles src as the main document. name identifies it in
// errors and in the import set, and dir is the directory its imports are
// resolved against.
func (l *Loader) LoadSource(name, dir string, src []byte) (*ast.Document, error) {
	doc, err := parser.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, &Error{Kind: KindParse, File: l.name(name), Err: err}
	}

	shown := l.name(name)
	for _, sd := range doc.SubDocs {
		setFile(sd, shown)
	}

	read := map[string]bool{}
	for _, sd := range doc.SubDocs {
		w := &walk{
			loader:    l,
			doc:       doc,
			target:    sd,
			visited:   map[string]bool{name: true},
			stack:     []string{name},
			owners:    map[string]owner{},
			timelines: map[string]owner{},
			files:     map[string]*file{},
			read:      read,
		}
		for _, sliceName := range sd.SliceOrder {
			w.owners[sliceName] = owner{file: sd.Slices[sliceName].File, line: sd.Slices[sliceName].Line}
		}
		for _, tl := range sd.Timelines {
			w.timelines[tl.Name] = owner{file: tl.File, line: tl.Line}
		}
		local := sd.Timelines
		for _, imp := range sd.Imports {
			if err := w.visit(name, dir, imp, nil); err != nil {
				return nil, err
			}
		}
		if err := w.checkTimelines(shown, local, sd.Slices, nil); err != nil {
			return nil, err
		}
		for _, f := range w.order {
			if err := w.checkTimelines(f.shown, f.sub.Timelines, w.scope(f), f.chain); err != nil {
				return nil, err
			}
		}
	}

	return doc, nil
}

// owner is where a slice or timeline name is defined in an import set.
type owner struct {
	file  string
	line  int
	chain []Link
}

func (o owner) String() string {
	where := fmt.Sprintf("%s:%d", o.file, o.line)
	if len(o.chain) > 0 {
		where += ", imported by " + chainText(o.chain)
	}
	return where
}

// file is an imported file of an import set.
type file struct {
	shown   string                // name shown in errors
	sub     *ast.SubDoc           // its YAML document
	imports []string              // names of the files it imports
	chain   []Link                // imports that lead to it
	slices  map[string]*ast.Slice // memo of scope
}

// walk holds the state of the walk of one import set.
type walk struct {
	loader    *Loader
	doc       *ast.Document
	target    *ast.SubDoc      // YAML document of the main file the slices join
	visited   map[string]bool  // files in the import set
	stack     []string         // files on the walk path, main file first
	owners    map[string]owner // slice name -> where it is defined
	timelines map[string]owner // timeline name -> where it is defined
	files     map[string]*file // imported files that hold a document, by name
	order     []*file          // the same files, in the order of the walk
	read      map[string]bool  // files already added to doc.Imported
}

// visit resolves imp, listed in the file importer whose directory is dir,
// then the imports of the file it names. chain leads to importer.
func (w *walk) visit(importer, dir string, imp *ast.Import, chain []Link) error {
	l := w.loader
	name := path.Join(dir, imp.Path)
	importErr := func(err error) error {
		return &Error{Kind: KindImport, File: l.name(importer), Line: imp.Line, Column: imp.Column, Chain: chain, Err: err}
	}

	for i, onPath := range w.stack {
		if onPath == name {
			cycle := make([]string, 0, len(w.stack)-i+1)
			for _, f := range w.stack[i:] {
				cycle = append(cycle, l.name(f))
			}
			cycle = append(cycle, l.name(name))
			return importErr(fmt.Errorf("import cycle: %s", strings.Join(cycle, " -> ")))
		}
	}
	if w.visited[name] {
		return nil
	}
	w.visited[name] = true

	src, err := l.readFile(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return importErr(fmt.Errorf("file %s not found", l.name(name)))
		}
		return importErr(fmt.Errorf("cannot read %s: %w", l.name(name), err))
	}

	shown := l.name(name)
	chain = append(chain[:len(chain):len(chain)], Link{File: l.name(importer), Line: imp.Line})

	doc, err := parser.Parse(bytes.NewReader(src))
	if err != nil {
		return &Error{Kind: KindParse, File: shown, Chain: chain, Err: err}
	}
	if len(doc.SubDocs) > 1 {
		return &Error{Kind: KindImport, File: shown, Chain: chain,
			Err: fmt.Errorf("an imported file must hold one document, found %d", len(doc.SubDocs))}
	}

	if !w.read[name] {
		w.read[name] = true
		w.doc.Imported = append(w.doc.Imported, &ast.SourceFile{Path: name, Source: src})
	}

	// An empty file adds nothing.
	if len(doc.SubDocs) == 0 {
		return nil
	}
	sub := doc.SubDocs[0]
	setFile(sub, shown)

	for _, sliceName := range sub.SliceOrder {
		slice := sub.Slices[sliceName]
		if first, ok := w.owners[sliceName]; ok {
			return &Error{Kind: KindImport, File: shown, Line: slice.Line, Column: slice.Column, Chain: chain,
				Err: fmt.Errorf("slice %q is already defined at %s", sliceName, first)}
		}
		w.owners[sliceName] = owner{file: shown, line: slice.Line, chain: chain}
		w.target.Slices[sliceName] = slice
		w.target.SliceOrder = append(w.target.SliceOrder, sliceName)
		w.doc.Slices[sliceName] = slice
	}

	// Timelines join in the same order as slices (the spec, Timelines).
	for _, tl := range sub.Timelines {
		if first, ok := w.timelines[tl.Name]; ok {
			return &Error{Kind: KindImport, File: shown, Line: tl.Line, Column: tl.Column, Chain: chain,
				Err: fmt.Errorf("timeline %q is already defined at %s", tl.Name, first)}
		}
		w.timelines[tl.Name] = owner{file: shown, line: tl.Line, chain: chain}
		w.target.Timelines = append(w.target.Timelines, tl)
	}

	f := &file{shown: shown, sub: sub, chain: chain}
	for _, next := range sub.Imports {
		f.imports = append(f.imports, path.Join(path.Dir(name), next.Path))
	}
	w.files[name] = f
	w.order = append(w.order, f)

	w.stack = append(w.stack, name)
	defer func() { w.stack = w.stack[:len(w.stack)-1] }()
	for _, next := range sub.Imports {
		if err := w.visit(name, path.Dir(name), next, chain); err != nil {
			return err
		}
	}
	return nil
}

// scope returns the slices a timeline of f may name: those of f and of
// the files it imports, directly or not (the spec, Timelines). A file
// that f imports may have been reached first through another file, so the
// scope follows the imports of each file rather than the order of the walk.
func (w *walk) scope(f *file) map[string]*ast.Slice {
	if f.slices != nil {
		return f.slices
	}
	f.slices = map[string]*ast.Slice{}
	for name, slice := range f.sub.Slices {
		f.slices[name] = slice
	}
	for _, name := range f.imports {
		// An empty file holds no document and adds nothing.
		if next, ok := w.files[name]; ok {
			for n, slice := range w.scope(next) {
				f.slices[n] = slice
			}
		}
	}
	return f.slices
}

// checkTimelines reports the first slice that a timeline of a file names
// and that is not in scope. The file is then not valid on its own, hence
// a KindParse error.
func (w *walk) checkTimelines(shown string, timelines []*ast.Timeline, scope map[string]*ast.Slice, chain []Link) error {
	for _, tl := range timelines {
		for _, ref := range tl.Slices {
			if _, ok := scope[ref.Name]; !ok {
				return &Error{Kind: KindParse, File: shown, Line: ref.Line, Column: ref.Column, Chain: chain,
					Err: fmt.Errorf("timeline %q: slice %q is not defined in this file or in the files it imports", tl.Name, ref.Name)}
			}
		}
	}
	return nil
}

// setFile records file as the source of every slice, element and
// timeline of sd.
func setFile(sd *ast.SubDoc, file string) {
	for _, tl := range sd.Timelines {
		tl.File = file
	}
	for _, slice := range sd.Slices {
		slice.File = file
		for _, elem := range slice.Elements {
			elem.File = file
		}
		for _, test := range slice.Tests {
			for _, list := range [][]*ast.Element{test.Given, test.When, test.Then} {
				for _, elem := range list {
					elem.File = file
				}
			}
		}
	}
}
