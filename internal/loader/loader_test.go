package loader

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
)

// mapLoader returns a Loader that reads files from a map.
func mapLoader(files map[string]string) *Loader {
	return &Loader{ReadFile: func(name string) ([]byte, error) {
		src, ok := files[name]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(src), nil
	}}
}

// example is the import set of spec.md (Imports).
var example = map[string]string{
	"model.yaml": `imports:
  - parts/registration.yaml
  - parts/reporting.yaml

slices:
  Start registration:
    - t: Visitor/Landing page
    - c: StartRegistration
    - e: Visitor/RegistrationStarted
`,
	"parts/registration.yaml": `imports:
  - ../shared/errors.yaml

slices:
  Submit registration:
    - t: Visitor/Submit button
    - c: RegisterUser
    - e: User/UserRegistered
  Confirm email:
    - t: Visitor/Confirmation link
    - c: ConfirmEmail
    - e: User/EmailConfirmed
`,
	"shared/errors.yaml": `slices:
  Show submission errors:
    - e: UI/SubmissionRejected
    - v: FormErrors
`,
	"parts/reporting.yaml": `slices:
  Registered users:
    - e: User/EmailConfirmed
    - v: RegisteredUsers
`,
}

func TestLoadOrder(t *testing.T) {
	doc, err := mapLoader(example).Load("model.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.SubDocs) != 1 {
		t.Fatalf("expected 1 document, got %d", len(doc.SubDocs))
	}
	want := []string{"Start registration", "Submit registration", "Confirm email", "Show submission errors", "Registered users"}
	if got := doc.SubDocs[0].SliceOrder; !reflect.DeepEqual(got, want) {
		t.Errorf("slice order:\n got %q\nwant %q", got, want)
	}
	if len(doc.Slices) != 5 {
		t.Errorf("expected 5 merged slices, got %d", len(doc.Slices))
	}

	var imported []string
	for _, f := range doc.Imported {
		imported = append(imported, f.Path)
	}
	wantFiles := []string{"parts/registration.yaml", "shared/errors.yaml", "parts/reporting.yaml"}
	if !reflect.DeepEqual(imported, wantFiles) {
		t.Errorf("imported files:\n got %q\nwant %q", imported, wantFiles)
	}

	slice := doc.Slices["Show submission errors"]
	if slice.File != "shared/errors.yaml" || slice.Line != 2 {
		t.Errorf("slice position: got %s:%d", slice.File, slice.Line)
	}
	if elem := slice.Elements[1]; elem.File != "shared/errors.yaml" || elem.Line != 4 {
		t.Errorf("element position: got %s:%d", elem.File, elem.Line)
	}
	if f := doc.Slices["Start registration"].Elements[0].File; f != "model.yaml" {
		t.Errorf("main file element: got %q", f)
	}
}

func TestLoadSameFileTwice(t *testing.T) {
	files := map[string]string{
		"model.yaml":         "imports:\n  - a.yaml\n  - shared/errors.yaml\n  - ./shared/errors.yaml\n",
		"a.yaml":             "imports:\n  - shared/../shared//errors.yaml\nslices:\n  A:\n    - c: A\n",
		"shared/errors.yaml": "slices:\n  Errors:\n    - x: Failed\n",
	}
	doc, err := mapLoader(files).Load("model.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"A", "Errors"}
	if got := doc.SubDocs[0].SliceOrder; !reflect.DeepEqual(got, want) {
		t.Errorf("slice order: got %q, want %q", got, want)
	}
}

func TestLoadSeparateDocuments(t *testing.T) {
	files := map[string]string{
		"model.yaml": "imports:\n  - a.yaml\nslices:\n  Main:\n    - c: Main\n---\nimports:\n  - a.yaml\nslices:\n  Other:\n    - c: Other\n",
		"a.yaml":     "slices:\n  A:\n    - c: A\n",
	}
	doc, err := mapLoader(files).Load("model.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := doc.SubDocs[0].SliceOrder; !reflect.DeepEqual(got, []string{"Main", "A"}) {
		t.Errorf("first document: got %q", got)
	}
	if got := doc.SubDocs[1].SliceOrder; !reflect.DeepEqual(got, []string{"Other", "A"}) {
		t.Errorf("second document: got %q", got)
	}
	if len(doc.Imported) != 1 {
		t.Errorf("a file imported by two documents is read once, got %d", len(doc.Imported))
	}
}

func TestLoadSource(t *testing.T) {
	files := map[string]string{"dir/a.yaml": "slices:\n  A:\n    - c: A\n"}
	doc, err := mapLoader(files).LoadSource("<stdin>", "dir", []byte("imports:\n  - a.yaml\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := doc.SubDocs[0].SliceOrder; !reflect.DeepEqual(got, []string{"A"}) {
		t.Errorf("got %q", got)
	}
}

func TestLoadName(t *testing.T) {
	l := mapLoader(map[string]string{"/p/model.yaml": "imports:\n  - missing.yaml\n"})
	l.Name = func(name string) string { return strings.TrimPrefix(name, "/p/") }
	_, err := l.Load("/p/model.yaml")
	want := "model.yaml:2:5: file missing.yaml not found"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		kind  Kind
		want  string
	}{
		{
			name:  "main parse error",
			files: map[string]string{"model.yaml": "nope: 1\n"},
			kind:  KindParse,
			want:  `model.yaml: unknown top-level key "nope" at line 1`,
		},
		{
			name:  "missing file",
			files: map[string]string{"model.yaml": "imports:\n  - shared/errors\n"},
			kind:  KindImport,
			want:  "model.yaml:2:5: file shared/errors not found",
		},
		{
			name: "parse error in imported file",
			files: map[string]string{
				"model.yaml": "imports:\n  - ch/a.yaml\n",
				"ch/a.yaml":  "imports:\n  - b.yaml\n",
				"ch/b.yaml":  "slices:\n  B:\n    - q: B\n",
			},
			kind: KindParse,
			want: `ch/b.yaml: slice "B": unknown key "q" at line 3 (import chain: model.yaml:2 -> ch/a.yaml:2)`,
		},
		{
			name: "cycle",
			files: map[string]string{
				"model.yaml": "imports:\n  - a.yaml\n",
				"a.yaml":     "imports:\n  - b.yaml\n",
				"b.yaml":     "imports:\n  - a.yaml\n",
			},
			kind: KindImport,
			want: "b.yaml:2:5: import cycle: a.yaml -> b.yaml -> a.yaml (import chain: model.yaml:2 -> a.yaml:2)",
		},
		{
			name: "main file imported again",
			files: map[string]string{
				"model.yaml": "imports:\n  - a.yaml\n",
				"a.yaml":     "imports:\n  - model.yaml\n",
			},
			kind: KindImport,
			want: "a.yaml:2:5: import cycle: model.yaml -> a.yaml -> model.yaml (import chain: model.yaml:2)",
		},
		{
			name: "several documents",
			files: map[string]string{
				"model.yaml": "imports:\n  - a.yaml\n",
				"a.yaml":     "slices:\n  A:\n---\nslices:\n  B:\n",
			},
			kind: KindImport,
			want: "a.yaml: an imported file must hold one document, found 2 (import chain: model.yaml:2)",
		},
		{
			name: "collision between imported files",
			files: map[string]string{
				"model.yaml":    "imports:\n  - slices/a.yaml\n  - slices/b.yaml\n",
				"slices/a.yaml": "slices:\n  Confirm email:\n    - c: ConfirmEmail\n",
				"slices/b.yaml": "slices:\n  Confirm email:\n    - c: ResendConfirmation\n",
			},
			kind: KindImport,
			want: `slices/b.yaml:2:3: slice "Confirm email" is already defined at slices/a.yaml:2, imported by model.yaml:2 (import chain: model.yaml:3)`,
		},
		{
			name: "collision with a local slice",
			files: map[string]string{
				"model.yaml": "imports:\n  - a.yaml\nslices:\n  A:\n    - c: A\n",
				"a.yaml":     "slices:\n  A:\n    - c: Other\n",
			},
			kind: KindImport,
			want: `a.yaml:2:3: slice "A" is already defined at model.yaml:4 (import chain: model.yaml:2)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := mapLoader(tt.files).Load("model.yaml")
			var lerr *Error
			if !errors.As(err, &lerr) {
				t.Fatalf("expected *Error, got %v", err)
			}
			if lerr.Kind != tt.kind {
				t.Errorf("kind: got %d, want %d", lerr.Kind, tt.kind)
			}
			if err.Error() != tt.want {
				t.Errorf("message:\n got %s\nwant %s", err, tt.want)
			}
		})
	}
}

func TestLoadMissingMainFile(t *testing.T) {
	_, err := mapLoader(nil).Load("model.yaml")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected fs.ErrNotExist, got %v", err)
	}
}

func TestLoadEmptyFile(t *testing.T) {
	files := map[string]string{
		"model.yaml": "imports:\n  - empty.yaml\n  - a.yaml\nslices:\n  Main:\n    - c: Main\n",
		"empty.yaml": "",
		"a.yaml":     "slices:\n  A:\n    - c: A\n",
	}
	doc, err := mapLoader(files).Load("model.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := doc.SubDocs[0].SliceOrder; !reflect.DeepEqual(got, []string{"Main", "A"}) {
		t.Errorf("slice order: got %q", got)
	}
	if len(doc.Imported) != 2 || doc.Imported[0].Path != "empty.yaml" {
		t.Errorf("an empty file is still part of the import set")
	}
}

func timelineNames(t *testing.T, files map[string]string) []string {
	t.Helper()
	doc, err := mapLoader(files).Load("model.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var names []string
	for _, tl := range doc.SubDocs[0].Timelines {
		names = append(names, tl.Name+"@"+tl.File)
	}
	return names
}

func TestLoadTimelinesOrder(t *testing.T) {
	files := map[string]string{
		"model.yaml": "imports:\n  - a.yaml\n  - c.yaml\ntimelines:\n  M:\n",
		"a.yaml":     "imports:\n  - b.yaml\ntimelines:\n  A:\n",
		"b.yaml":     "timelines:\n  B:\n",
		"c.yaml":     "imports:\n  - b.yaml\ntimelines:\n  C:\n",
	}
	got := timelineNames(t, files)
	want := []string{"M@model.yaml", "A@a.yaml", "B@b.yaml", "C@c.yaml"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("timelines = %v, want %v", got, want)
	}
}

func TestLoadTimelinesScope(t *testing.T) {
	// routes.yaml names a slice of shared.yaml, which it imports through
	// a.yaml. The walk reaches shared.yaml first through model.yaml.
	files := map[string]string{
		"model.yaml":  "imports:\n  - shared.yaml\n  - routes.yaml\ntimelines:\n  All:\n    - S\n    - R\n",
		"shared.yaml": "slices:\n  S:\n    - c: S\n",
		"a.yaml":      "imports:\n  - shared.yaml\n",
		"routes.yaml": "imports:\n  - a.yaml\nslices:\n  R:\n    - c: R\ntimelines:\n  Route:\n    - S\n    - R\n",
	}
	got := timelineNames(t, files)
	want := []string{"All@model.yaml", "Route@routes.yaml"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("timelines = %v, want %v", got, want)
	}
}

func TestLoadTimelinesErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		kind  Kind
		want  string
	}{
		{
			name:  "unknown slice in the main file",
			files: map[string]string{"model.yaml": "slices:\n  A:\ntimelines:\n  T:\n    - A\n    - B\n"},
			kind:  KindParse,
			want:  `model.yaml:6:7: timeline "T": slice "B" is not defined in this file or in the files it imports`,
		},
		{
			name: "slice of a file not imported",
			files: map[string]string{
				"model.yaml":   "imports:\n  - catalog.yaml\n  - routes.yaml\n",
				"catalog.yaml": "slices:\n  Browse catalog:\n    - c: SearchBooks\n",
				"routes.yaml":  "timelines:\n  Happy path:\n    - Browse catalog\n",
			},
			kind: KindParse,
			want: `routes.yaml:3:7: timeline "Happy path": slice "Browse catalog" is not defined in this file or in the files it imports (import chain: model.yaml:3)`,
		},
		{
			name: "timeline defined in two files",
			files: map[string]string{
				"model.yaml": "imports:\n  - a.yaml\ntimelines:\n  T:\n",
				"a.yaml":     "timelines:\n  T:\n",
			},
			kind: KindImport,
			want: `a.yaml:2:3: timeline "T" is already defined at model.yaml:4 (import chain: model.yaml:2)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := mapLoader(tt.files).Load("model.yaml")
			var lerr *Error
			if !errors.As(err, &lerr) {
				t.Fatalf("expected *Error, got %v", err)
			}
			if lerr.Kind != tt.kind {
				t.Errorf("kind: got %d, want %d", lerr.Kind, tt.kind)
			}
			if err.Error() != tt.want {
				t.Errorf("message:\n got %s\nwant %s", err, tt.want)
			}
		})
	}
}
