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
	// cycle, several documents in an imported file, or a slice name
	// defined twice.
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
			loader:  l,
			doc:     doc,
			target:  sd,
			visited: map[string]bool{name: true},
			stack:   []string{name},
			owners:  map[string]owner{},
			read:    read,
		}
		for _, sliceName := range sd.SliceOrder {
			w.owners[sliceName] = owner{slice: sd.Slices[sliceName]}
		}
		for _, imp := range sd.Imports {
			if err := w.visit(name, dir, imp, nil); err != nil {
				return nil, err
			}
		}
	}

	return doc, nil
}

// owner is where a slice name is defined in an import set.
type owner struct {
	slice *ast.Slice
	chain []Link
}

// walk holds the state of the walk of one import set.
type walk struct {
	loader  *Loader
	doc     *ast.Document
	target  *ast.SubDoc      // YAML document of the main file the slices join
	visited map[string]bool  // files in the import set
	stack   []string         // files on the walk path, main file first
	owners  map[string]owner // slice name -> where it is defined
	read    map[string]bool  // files already added to doc.Imported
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
			where := fmt.Sprintf("%s:%d", first.slice.File, first.slice.Line)
			if len(first.chain) > 0 {
				where += ", imported by " + chainText(first.chain)
			}
			return &Error{Kind: KindImport, File: shown, Line: slice.Line, Column: slice.Column, Chain: chain,
				Err: fmt.Errorf("slice %q is already defined at %s", sliceName, where)}
		}
		w.owners[sliceName] = owner{slice: slice, chain: chain}
		w.target.Slices[sliceName] = slice
		w.target.SliceOrder = append(w.target.SliceOrder, sliceName)
		w.doc.Slices[sliceName] = slice
	}

	w.stack = append(w.stack, name)
	defer func() { w.stack = w.stack[:len(w.stack)-1] }()
	for _, next := range sub.Imports {
		if err := w.visit(name, path.Dir(name), next, chain); err != nil {
			return err
		}
	}
	return nil
}

// setFile records file as the source of every slice and element of sd.
func setFile(sd *ast.SubDoc, file string) {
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
