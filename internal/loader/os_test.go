package loader

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	files := map[string]string{
		"model.yaml":         "imports:\n  - shared/errors.yaml\n  - ../project/shared/errors.yaml\n  - a.yaml\n",
		"a.yaml":             "slices:\n  A:\n    - c: A\n",
		"shared/errors.yaml": "slices:\n  Errors:\n    - x: Failed\n",
	}
	for name, content := range files {
		p := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)

	doc, err := LoadFile("model.yaml", []byte(files["model.yaml"]))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := doc.SubDocs[0].SliceOrder; !reflect.DeepEqual(got, []string{"Errors", "A"}) {
		t.Errorf("slice order: got %q", got)
	}
	if f := doc.Slices["Errors"].File; f != filepath.Join("shared", "errors.yaml") {
		t.Errorf("file shown relative to the current directory, got %q", f)
	}
	if p := doc.Imported[0].Path; p != filepath.ToSlash(filepath.Join(project, "shared", "errors.yaml")) {
		t.Errorf("imported path should be absolute, got %q", p)
	}

	doc, err = LoadStdin([]byte("imports:\n  - a.yaml\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := doc.SubDocs[0].SliceOrder; !reflect.DeepEqual(got, []string{"A"}) {
		t.Errorf("stdin resolves against the current directory, got %q", got)
	}
}
