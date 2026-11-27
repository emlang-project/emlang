package loader

import (
	"os"
	"path"
	"path/filepath"

	"github.com/emlang-project/emlang/internal/ast"
)

// StdinName is the name of a main document read from stdin.
const StdinName = "<stdin>"

// LoadFile assembles src, the content of the file at the OS path p, with
// the files it imports. Errors show the main file as p and the other files
// relative to the current directory. The Path of each ast.SourceFile in
// Imported is absolute and slash-separated.
func LoadFile(p string, src []byte) (*ast.Document, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	main := filepath.ToSlash(abs)
	return loadOS(main, path.Dir(main), p, src)
}

// LoadStdin assembles src, read from stdin, with the files it imports.
// Its imports are resolved against the current directory.
func LoadStdin(src []byte) (*ast.Document, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return loadOS(StdinName, filepath.ToSlash(cwd), StdinName, src)
}

// loadOS loads src as the main document main, shown as shown, with its
// imports resolved against dir on the OS file system.
func loadOS(main, dir, shown string, src []byte) (*ast.Document, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	l := &Loader{Name: func(n string) string {
		if n == main {
			return shown
		}
		if rel, err := filepath.Rel(cwd, filepath.FromSlash(n)); err == nil {
			return rel
		}
		return filepath.FromSlash(n)
	}}
	return l.LoadSource(main, dir, src)
}
