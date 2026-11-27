//go:build js && wasm

package main

import (
	"errors"
	"io/fs"
	"path"
	"strings"
	"syscall/js"

	"github.com/emlang-project/emlang/internal/buildinfo"
	"github.com/emlang-project/emlang/internal/diagram"
	"github.com/emlang-project/emlang/internal/formatter"
	"github.com/emlang-project/emlang/internal/linter"
	"github.com/emlang-project/emlang/internal/loader"
	"github.com/emlang-project/emlang/internal/parser"
)

func render(_ js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return map[string]interface{}{"error": "missing source argument"}
	}

	src := args[0].String()

	// Optional files to import, from the third argument (JS object of
	// path to content), and name of the main file, from the fourth.
	files := map[string]string{}
	if len(args) >= 3 && args[2].Type() == js.TypeObject {
		files = stringMap(args[2])
	}
	name := "model.yaml"
	if len(args) >= 4 && args[3].Type() == js.TypeString {
		name = path.Clean(args[3].String())
	}

	l := &loader.Loader{ReadFile: func(n string) ([]byte, error) {
		content, ok := files[n]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(content), nil
	}}
	doc, err := l.LoadSource(name, path.Dir(name), []byte(src))
	if err != nil {
		// An error in the main file itself is shown without the file
		// name, since the playground shows it next to that file.
		var lerr *loader.Error
		if errors.As(err, &lerr) && lerr.Kind == loader.KindParse && lerr.File == name {
			return map[string]interface{}{"error": lerr.Err.Error()}
		}
		return map[string]interface{}{"error": err.Error()}
	}

	gen := diagram.New()

	// Optional CSS overrides from second argument (JS object)
	if len(args) >= 2 && args[1].Type() == js.TypeObject {
		gen.CSSOverrides = stringMap(args[1])
	}

	html, err := gen.Generate(doc)
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}

	lint := linter.New()
	issues := lint.Lint(doc)
	var lintItems []interface{}
	for _, issue := range issues {
		lintItems = append(lintItems, map[string]interface{}{
			"rule":     issue.Rule,
			"message":  issue.Message,
			"file":     issue.File,
			"line":     issue.Line,
			"column":   issue.Column,
			"severity": issue.Severity.String(),
		})
	}

	return map[string]interface{}{"html": string(html), "lint": lintItems}
}

// stringMap reads a JS object whose values are strings.
func stringMap(obj js.Value) map[string]string {
	m := make(map[string]string)
	keys := js.Global().Get("Object").Call("keys", obj)
	for i := 0; i < keys.Length(); i++ {
		k := keys.Index(i).String()
		m[k] = obj.Get(k).String()
	}
	return m
}

func format(_ js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return map[string]interface{}{"error": "missing source argument"}
	}

	src := args[0].String()

	doc, err := parser.Parse(strings.NewReader(src))
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}

	var keyStyle string // empty: formatter default
	if len(args) >= 2 && args[1].Type() == js.TypeString {
		keyStyle = args[1].String()
	}

	out, err := formatter.Format(doc, formatter.Options{KeyStyle: keyStyle})
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}

	return map[string]interface{}{"yaml": string(out)}
}

func version(_ js.Value, _ []js.Value) interface{} {
	return buildinfo.Version
}

func main() {
	js.Global().Set("emlangRender", js.FuncOf(render))
	js.Global().Set("emlangFormat", js.FuncOf(format))
	js.Global().Set("emlangVersion", js.FuncOf(version))

	// Signal ready
	if cb := js.Global().Get("onEmlangReady"); cb.Truthy() {
		cb.Invoke()
	}

	select {}
}
