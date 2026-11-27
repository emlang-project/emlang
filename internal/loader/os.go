package loader

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/emlang-project/emlang/internal/ast"
)

// StdinName is the name of a main document read from stdin.
const StdinName = "<stdin>"

// MaxFileSize is the largest file the loader reads from the OS file system.
const MaxFileSize = 10 << 20

// readRegularFile reads a regular file of at most MaxFileSize bytes. A
// model chooses the paths it imports, and a path with enough .. can name
// any file. A device such as /dev/zero would never end, and opening a
// FIFO would block, so the file is checked with Stat before it is opened.
// The read is limited too, in case the file grows in between.
func readRegularFile(name string) ([]byte, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	if info.Size() > MaxFileSize {
		return nil, fmt.Errorf("file is larger than %d MB", MaxFileSize>>20)
	}

	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(src) > MaxFileSize {
		return nil, fmt.Errorf("file is larger than %d MB", MaxFileSize>>20)
	}
	return src, nil
}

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
