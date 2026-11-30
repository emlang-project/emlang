package parser

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/emlang-project/emlang/internal/ast"
	"gopkg.in/yaml.v3"
)

// isNullNode returns true if the node represents a YAML null value.
func isNullNode(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Tag == "!!null"
}

// commentText joins the non-empty YAML comment blocks and removes the
// leading '#' and one following space from each line. Empty lines are
// kept, so that blank comment lines separate paragraphs.
func commentText(comments ...string) string {
	var lines []string
	for _, c := range comments {
		if c == "" {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		for _, line := range strings.Split(c, "\n") {
			line = strings.TrimPrefix(strings.TrimSpace(line), "#")
			lines = append(lines, strings.TrimPrefix(line, " "))
		}
	}
	return strings.Join(lines, "\n")
}

// Parse parses an Emlang YAML file from the reader.
// Supports multiple YAML documents separated by ---.
func Parse(r io.Reader) (*ast.Document, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading input: %w", err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(raw))

	doc := &ast.Document{
		Slices:    make(map[string]*ast.Slice),
		RawSource: raw,
	}

	// yaml.v3 attaches the comment above a document that is followed by a
	// blank line to the foot of the previous document node.
	var lead string
	for {
		var root yaml.Node
		err := decoder.Decode(&root)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("yaml parse error: %w", err)
		}

		subDoc := &ast.SubDoc{
			Slices: make(map[string]*ast.Slice),
		}

		if err := parseDocument(&root, lead, doc, subDoc); err != nil {
			return nil, err
		}
		lead = root.FootComment

		doc.SubDocs = append(doc.SubDocs, subDoc)
	}

	return doc, nil
}

// parseDocument parses a single YAML document node and merges slices into doc.
// lead is the comment yaml.v3 left on the previous document for this one.
func parseDocument(root *yaml.Node, lead string, doc *ast.Document, subDoc *ast.SubDoc) error {
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return nil
	}

	// A document holds slices, imports or timelines (the spec, Overview). An empty
	// document is a null scalar, not a mapping, and {} is a mapping
	// without keys: both are rejected. yaml.v3 puts an empty document on
	// the line after its ---, so the error gives the line of the ---.
	docNode := root.Content[0]
	if docNode.Kind != yaml.MappingNode {
		line := docNode.Line
		if isNullNode(docNode) {
			line = root.Line
		}
		return errNoRootKey(line)
	}
	found := false

	// The comment above the document is attached to its first key.
	if len(docNode.Content) > 0 {
		subDoc.Comment = commentText(lead, root.HeadComment, docNode.Content[0].HeadComment)
	}

	for i := 0; i < len(docNode.Content); i += 2 {
		keyNode := docNode.Content[i]
		valueNode := docNode.Content[i+1]

		switch keyNode.Value {
		case "imports":
			found = true
			imports, err := parseImports(valueNode)
			if err != nil {
				return err
			}
			subDoc.Imports = imports

		case "slices":
			found = true
			slices, sliceOrder, err := parseSlices(valueNode)
			if err != nil {
				return err
			}
			for _, name := range sliceOrder {
				slice := slices[name]
				doc.Slices[name] = slice
				subDoc.Slices[name] = slice
			}
			subDoc.SliceOrder = sliceOrder

		case "timelines":
			found = true
			timelines, err := parseTimelines(valueNode)
			if err != nil {
				return err
			}
			subDoc.Timelines = timelines

		default:
			return fmt.Errorf("unknown top-level key %q at line %d", keyNode.Value, keyNode.Line)
		}
	}
	if !found {
		return errNoRootKey(docNode.Line)
	}

	return nil
}

// errNoRootKey reports a document that is not a mapping with a slices, an
// imports or a timelines key.
func errNoRootKey(line int) error {
	return fmt.Errorf("document at line %d must be a mapping with a slices, imports or timelines key", line)
}

// parseTimelines parses the timelines key: a mapping of timeline names to
// lists of slice names, or null (the spec, Timelines). A timeline is null
// or a list. Whether the slices it names exist is checked by the loader,
// since they may come from imported files.
func parseTimelines(node *yaml.Node) ([]*ast.Timeline, error) {
	if isNullNode(node) {
		return nil, nil
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("timelines must be a mapping at line %d", node.Line)
	}

	timelines := make([]*ast.Timeline, 0, len(node.Content)/2)
	seen := map[string]int{}
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]

		// A timeline name is defined once in an import set (the spec,
		// Timelines), and this file is part of it. yaml.v3 does not reject
		// a repeated key in a node tree.
		if first, ok := seen[keyNode.Value]; ok {
			return nil, fmt.Errorf("timeline %q at line %d is already defined at line %d", keyNode.Value, keyNode.Line, first)
		}
		seen[keyNode.Value] = keyNode.Line

		tl := &ast.Timeline{
			Name:    keyNode.Value,
			Comment: commentText(keyNode.HeadComment),
			Line:    keyNode.Line,
			Column:  keyNode.Column,
		}
		if !isNullNode(valueNode) {
			if valueNode.Kind != yaml.SequenceNode {
				return nil, fmt.Errorf("timeline %q must be a list of slice names at line %d", keyNode.Value, valueNode.Line)
			}
			for _, item := range valueNode.Content {
				if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
					return nil, fmt.Errorf("timeline %q: slice name must be a string at line %d", keyNode.Value, item.Line)
				}
				tl.Slices = append(tl.Slices, &ast.SliceRef{Name: item.Value, Line: item.Line, Column: item.Column})
			}
		}
		timelines = append(timelines, tl)
	}
	return timelines, nil
}

// parseImports parses the imports key: a list of strings, or null
// (the spec, The imports Key). Each string is a path checked by checkImportPath.
func parseImports(node *yaml.Node) ([]*ast.Import, error) {
	if isNullNode(node) {
		return nil, nil
	}
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("imports must be a list at line %d", node.Line)
	}

	imports := make([]*ast.Import, 0, len(node.Content))
	for _, item := range node.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, fmt.Errorf("import must be a string at line %d", item.Line)
		}
		if err := checkImportPath(item.Value); err != nil {
			return nil, fmt.Errorf("import %q at line %d: %w", item.Value, item.Line, err)
		}
		imports = append(imports, &ast.Import{
			Path:   item.Value,
			Line:   item.Line,
			Column: item.Column,
		})
	}
	return imports, nil
}

// checkImportPath rejects the paths that the spec (Paths) forbids.
// A path is relative, so it does not start with '/'. The separator is
// always '/', so a backslash is rejected: Windows reads it as a separator,
// and the same path would name another file there. A ':' is rejected
// everywhere: Windows does not allow it in a file name and reads it as a
// drive (C:) or a stream (a.yaml:x). This rule also rejects URLs.
func checkImportPath(p string) error {
	switch {
	case p == "":
		return fmt.Errorf("path is empty")
	case strings.HasPrefix(p, "/"):
		return fmt.Errorf("path must be relative")
	case strings.Contains(p, `\`):
		return fmt.Errorf("path must use / as separator")
	case strings.Contains(p, ":"):
		return fmt.Errorf("path must not contain ':'")
	}
	return nil
}

// parseSlices parses the slices section.
func parseSlices(node *yaml.Node) (map[string]*ast.Slice, []string, error) {
	slices := make(map[string]*ast.Slice)
	var order []string

	if isNullNode(node) {
		return slices, order, nil
	}

	if node.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("slices must be a mapping at line %d", node.Line)
	}

	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]

		sliceName := keyNode.Value
		slice, err := parseSlice(sliceName, valueNode)
		if err != nil {
			return nil, nil, fmt.Errorf("slice %q: %w", sliceName, err)
		}
		slice.Comment = commentText(keyNode.HeadComment)
		slice.Line = keyNode.Line
		slice.Column = keyNode.Column
		slices[sliceName] = slice
		order = append(order, sliceName)
	}

	return slices, order, nil
}

// parseSlice parses a single slice in direct or extended form.
func parseSlice(name string, node *yaml.Node) (*ast.Slice, error) {
	// Empty slice (null value): placeholder
	if isNullNode(node) {
		return &ast.Slice{Name: name}, nil
	}

	switch node.Kind {
	case yaml.SequenceNode:
		elements, err := parseElementList(node)
		if err != nil {
			return nil, err
		}
		if len(elements) == 0 {
			return nil, fmt.Errorf("slice must have at least one element at line %d", node.Line)
		}
		return &ast.Slice{
			Name:     name,
			Elements: elements,
		}, nil

	case yaml.MappingNode:
		slice := &ast.Slice{
			Name:  name,
			Tests: make(map[string]*ast.Test),
		}

		for i := 0; i < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valueNode := node.Content[i+1]

			switch keyNode.Value {
			case "steps":
				if isNullNode(valueNode) {
					slice.Elements = []*ast.Element{}
				} else {
					elements, err := parseElementList(valueNode)
					if err != nil {
						return nil, fmt.Errorf("steps: %w", err)
					}
					if len(elements) == 0 {
						return nil, fmt.Errorf("steps must have at least one element at line %d", valueNode.Line)
					}
					slice.Elements = elements
				}

			case "tests":
				tests, testOrder, err := parseTests(valueNode)
				if err != nil {
					return nil, fmt.Errorf("tests: %w", err)
				}
				slice.Tests = tests
				slice.TestOrder = testOrder

			default:
				return nil, fmt.Errorf("unknown slice key %q at line %d", keyNode.Value, keyNode.Line)
			}
		}

		if slice.Elements == nil {
			return nil, fmt.Errorf("extended slice must have 'steps' at line %d", node.Line)
		}

		return slice, nil

	default:
		return nil, fmt.Errorf("slice must be a sequence or mapping at line %d", node.Line)
	}
}

// parseTests parses tests attached to a slice.
func parseTests(node *yaml.Node) (map[string]*ast.Test, []string, error) {
	tests := make(map[string]*ast.Test)

	if isNullNode(node) {
		return tests, nil, nil
	}

	if node.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("tests must be a mapping at line %d", node.Line)
	}

	order := make([]string, 0, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]

		testName := keyNode.Value
		test, err := parseTest(testName, valueNode)
		if err != nil {
			return nil, nil, fmt.Errorf("test %q: %w", testName, err)
		}
		test.Comment = commentText(keyNode.HeadComment)

		tests[testName] = test
		order = append(order, testName)
	}

	return tests, order, nil
}

// parseTest parses a single test definition.
func parseTest(name string, node *yaml.Node) (*ast.Test, error) {
	// A test MAY be empty (null node).
	if isNullNode(node) {
		return &ast.Test{Name: name}, nil
	}

	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("test must be a mapping at line %d", node.Line)
	}

	test := &ast.Test{Name: name}

	allowedGiven := map[ast.ElementType]bool{ast.ElementEvent: true, ast.ElementView: true}
	allowedWhen := map[ast.ElementType]bool{ast.ElementCommand: true}
	allowedThen := map[ast.ElementType]bool{ast.ElementEvent: true, ast.ElementView: true, ast.ElementException: true}

	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]

		switch keyNode.Value {
		case "given":
			test.HasGiven = true
			elems, err := parseTestSection(keyNode.Value, valueNode, allowedGiven)
			if err != nil {
				return nil, err
			}
			test.Given = elems

		case "when":
			test.HasWhen = true
			elems, err := parseTestSection(keyNode.Value, valueNode, allowedWhen)
			if err != nil {
				return nil, err
			}
			test.When = elems

		case "then":
			test.HasThen = true
			elems, err := parseTestSection(keyNode.Value, valueNode, allowedThen)
			if err != nil {
				return nil, err
			}
			test.Then = elems

		default:
			return nil, fmt.Errorf("unknown test key %q at line %d", keyNode.Value, keyNode.Line)
		}
	}

	return test, nil
}

// parseTestSection parses a given/when/then section, validating element types.
func parseTestSection(section string, node *yaml.Node, allowed map[ast.ElementType]bool) ([]*ast.Element, error) {
	if isNullNode(node) {
		return nil, nil
	}
	elements, err := parseElementList(node)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", section, err)
	}
	for _, elem := range elements {
		if !allowed[elem.Type] {
			return nil, fmt.Errorf("%s: %s not allowed at line %d", section, elem.Type, elem.Line)
		}
	}
	return elements, nil
}

// parseElementList parses a sequence of elements.
func parseElementList(node *yaml.Node) ([]*ast.Element, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("expected sequence at line %d", node.Line)
	}

	var elements []*ast.Element
	for _, itemNode := range node.Content {
		elem, err := parseElement(itemNode)
		if err != nil {
			return nil, err
		}
		elements = append(elements, elem)
	}

	return elements, nil
}

// parseElement parses a single element.
func parseElement(node *yaml.Node) (*ast.Element, error) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("element must be a mapping at line %d", node.Line)
	}

	elem := &ast.Element{
		Line:   node.Line,
		Column: node.Column,
	}

	var foundType bool
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]

		key := keyNode.Value

		if key == "props" {
			props, err := parseProps(valueNode)
			if err != nil {
				return nil, fmt.Errorf("props at line %d: %w", valueNode.Line, err)
			}
			elem.Props = props
			continue
		}

		// Check if it's an element type prefix
		if elemType, ok := ast.ElementTypeFromKey(key); ok {
			if foundType {
				return nil, fmt.Errorf("element has multiple type keys at line %d", node.Line)
			}
			foundType = true
			elem.Type = elemType
			elem.Name = strings.TrimSpace(valueNode.Value)
			if elem.Name == "" {
				return nil, fmt.Errorf("element %s has no name at line %d", elemType, keyNode.Line)
			}
			if strings.HasSuffix(elem.Name, "/") {
				return nil, fmt.Errorf("element name must not end with '/' at line %d", keyNode.Line)
			}
			elem.ParseSwimlane()
			elem.Swimlane = strings.TrimSpace(elem.Swimlane)
			elem.Name = strings.TrimSpace(elem.Name)
			if elem.Swimlane != "" && elem.Name == "" {
				return nil, fmt.Errorf("element %s has empty name after swimlane at line %d", elemType, keyNode.Line)
			}
		} else {
			return nil, fmt.Errorf("unknown key %q at line %d", key, keyNode.Line)
		}
	}

	if !foundType {
		return nil, fmt.Errorf("element missing type at line %d", node.Line)
	}

	return elem, nil
}

// parseProps parses the props field, preserving source order.
func parseProps(node *yaml.Node) ([]ast.PropEntry, error) {
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("props must be a mapping at line %d", node.Line)
	}
	props := make([]ast.PropEntry, 0, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valNode := node.Content[i+1]
		var val interface{}
		if err := valNode.Decode(&val); err != nil {
			return nil, err
		}
		props = append(props, ast.PropEntry{Key: keyNode.Value, Value: val})
	}
	return props, nil
}
