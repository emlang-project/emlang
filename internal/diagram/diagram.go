package diagram

import (
	"bytes"
	"crypto/sha1"
	"embed"
	"fmt"
	"html/template"
	"slices"
	"sort"

	"github.com/emlang-project/emlang/internal/ast"
)

//go:embed templates/*.gohtml
var templateFS embed.FS

var tmpl = template.Must(template.ParseFS(templateFS, "templates/*.gohtml"))

// Generator generates HTML diagrams from an AST.
type Generator struct {
	CSSOverrides map[string]string
}

// New creates a new diagram Generator.
func New() *Generator {
	return &Generator{}
}

// contentHash returns the first 12 hex characters of the SHA-1 hash of the
// source of doc and of the files it imports. A document without imports
// keeps the hash of its source alone.
func contentHash(doc *ast.Document) string {
	if len(doc.Imported) == 0 {
		h := sha1.Sum(doc.RawSource)
		return fmt.Sprintf("%x", h)[:12]
	}
	h := sha1.New()
	h.Write(doc.RawSource)
	for _, f := range doc.Imported {
		h.Write([]byte{0})
		h.Write([]byte(f.Path))
		h.Write([]byte{0})
		h.Write(f.Source)
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:12]
}

// documentID returns the HTML id for a subdocument,
// e.g. "emlang-document-2fd4e1c67a2d-0".
func documentID(hash string, idx int) string {
	return fmt.Sprintf("emlang-document-%s-%d", hash, idx)
}

// layout holds precomputed layout info for one timeline.
type layout struct {
	slices        []*ast.Slice // slices of the timeline, in order; a slice may repeat
	sliceWidths   []int        // number of elements per slice
	totalColumns  int          // (1 swimlane if any) + sum of widths
	sliceStartCol []int        // grid-column start for each slice's div
	triggerLanes  []string     // swimlanes of the timeline's triggers, in document order
	eventLanes    []string     // swimlanes of the timeline's events/exceptions, in document order
	hasSwimlanes  bool         // true if any element has a swimlane
	hasMainRow    bool         // true if any element is a command or view
}

// laneOrder is the order of the swimlanes of a subdocument. A swimlane
// takes its place at its first appearance, following the slices in
// document order, then their steps. Triggers and events each have their
// own order. Every timeline keeps this order, so the swimlanes come in the
// same order from one timeline to the next.
type laneOrder struct {
	trigger []string
	event   []string
}

func documentLanes(sd *ast.SubDoc) laneOrder {
	var o laneOrder
	triggerSeen := map[string]bool{}
	eventSeen := map[string]bool{}
	for _, name := range sd.SliceOrder {
		for _, elem := range sd.Slices[name].Elements {
			switch elem.Type {
			case ast.ElementTrigger:
				if !triggerSeen[elem.Swimlane] {
					triggerSeen[elem.Swimlane] = true
					o.trigger = append(o.trigger, elem.Swimlane)
				}
			case ast.ElementEvent, ast.ElementException:
				if !eventSeen[elem.Swimlane] {
					eventSeen[elem.Swimlane] = true
					o.event = append(o.event, elem.Swimlane)
				}
			}
		}
	}
	return o
}

// computeLayout lays out the slices of one timeline. A timeline shows
// only the swimlanes its slices use, in the order of the document.
func computeLayout(slices []*ast.Slice, order laneOrder) *layout {
	l := &layout{
		slices:        slices,
		sliceWidths:   make([]int, len(slices)),
		sliceStartCol: make([]int, len(slices)),
	}

	totalWidth := 0
	triggerUsed := map[string]bool{}
	eventUsed := map[string]bool{}
	for i, slice := range slices {
		w := len(slice.Elements)
		if w == 0 {
			w = 1
		}
		l.sliceWidths[i] = w
		totalWidth += w

		for _, elem := range slice.Elements {
			if elem.Swimlane != "" {
				l.hasSwimlanes = true
			}
			switch elem.Type {
			case ast.ElementTrigger:
				triggerUsed[elem.Swimlane] = true
			case ast.ElementCommand, ast.ElementView:
				l.hasMainRow = true
			case ast.ElementEvent, ast.ElementException:
				eventUsed[elem.Swimlane] = true
			}
		}
	}
	for _, lane := range order.trigger {
		if triggerUsed[lane] {
			l.triggerLanes = append(l.triggerLanes, lane)
		}
	}
	for _, lane := range order.event {
		if eventUsed[lane] {
			l.eventLanes = append(l.eventLanes, lane)
		}
	}

	// Swimlane column only when swimlanes are present
	col := 1
	l.totalColumns = totalWidth
	if l.hasSwimlanes {
		col = 2
		l.totalColumns = 1 + totalWidth
	}
	for i := range slices {
		l.sliceStartCol[i] = col
		col += l.sliceWidths[i]
	}

	return l
}

// timeline is one grid of the diagram: a named timeline, or the implicit
// timeline, which has no name.
type timeline struct {
	name    string
	comment string
	slices  []*ast.Slice
}

// placeholder stands for the single empty column of an empty timeline,
// drawn like an empty slice but without a name.
var placeholder = &ast.Slice{}

// timelines returns the grids of a subdocument, top to bottom: its
// timelines in order, then the implicit timeline, which holds the slices
// no timeline names (the spec, Timelines). The implicit timeline is left
// out when it is empty, unless the subdocument has no timeline: it is
// then the only grid, drawn even without slices. A name that is not a
// slice of sd is skipped; the loader rejects it, but the generator also
// draws documents read by the parser alone.
func timelines(sd *ast.SubDoc) []timeline {
	var result []timeline
	named := map[string]bool{}
	for _, tl := range sd.Timelines {
		t := timeline{name: tl.Name, comment: tl.Comment}
		for _, ref := range tl.Slices {
			if slice, ok := sd.Slices[ref.Name]; ok {
				t.slices = append(t.slices, slice)
				named[ref.Name] = true
			}
		}
		if len(t.slices) == 0 {
			t.slices = []*ast.Slice{placeholder}
		}
		result = append(result, t)
	}

	var implicit []*ast.Slice
	for _, name := range sd.SliceOrder {
		if !named[name] {
			implicit = append(implicit, sd.Slices[name])
		}
	}
	if len(implicit) > 0 || len(sd.Timelines) == 0 {
		result = append(result, timeline{slices: implicit})
	}
	return result
}

// --- Template data structures ---

type diagramData struct {
	Overrides []cssOverride
	Documents []documentData
}

type cssOverride struct {
	Key   template.CSS
	Value template.CSS
}

// documentData is one YAML document: its comment, then its timelines.
type documentData struct {
	ID        string
	Comment   template.HTML
	Timelines []timelineData
}

// timelineData is one timeline: its name, if any, above its grid.
// ChildIndex is its position among the children of the document, which
// the CSS of its grid selects it by.
type timelineData struct {
	ChildIndex   int
	Name         string
	Comment      template.HTML
	TotalColumns int
	HasSwimlanes bool
	SliceColumns []sliceColumnData
	SliceNames   []sliceNameData
	Rows         []rowData
	Connectors   []connectorData
}

// connectorData links two consecutive elements of a slice. From and To are
// anchor names; Direction is "down", "up" or "flat", from From to To.
type connectorData struct {
	From      template.CSS
	To        template.CSS
	Direction string
}

type sliceColumnData struct {
	ChildIndex int
	StartCol   int
	Span       int
}

type sliceNameData struct {
	DisplayName string
	Comment     template.HTML
}

type rowData struct {
	Class        string
	HasSwimlanes bool
	Swimlane     string
	Slices       []rowSliceData
}

type rowSliceData struct {
	Elements []elementData
	Tests    []testData
}

type elementData struct {
	CSSClass string
	Name     string
	GridCol  int
	Anchor   template.CSS
	Props    []propData
}

type testData struct {
	Name     string
	Comment  template.HTML
	HasGiven bool
	Given    []elementData
	HasWhen  bool
	When     []elementData
	HasThen  bool
	Then     []elementData
}

type propData struct {
	Key   string
	Value string
}

// --- Build template data ---

func (g *Generator) buildDiagramData(doc *ast.Document) (diagramData, error) {
	hash := contentHash(doc)

	var overrides []cssOverride
	if len(g.CSSOverrides) > 0 {
		css := renameCSSVariables(g.CSSOverrides)
		keys := make([]string, 0, len(css))
		for k := range css {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			overrides = append(overrides, cssOverride{Key: template.CSS(k), Value: template.CSS(css[k])})
		}
	}

	var docs []documentData
	for i, sd := range doc.SubDocs {
		comment, err := renderComment(sd.Comment)
		if err != nil {
			return diagramData{}, err
		}
		d := documentData{ID: documentID(hash, i), Comment: comment}
		first := 1
		if comment != "" {
			first = 2
		}
		order := documentLanes(sd)
		drawn := map[*ast.Slice]bool{}
		for k, tl := range timelines(sd) {
			// Anchor names start with the document id and the position of
			// the timeline, so they are unique on the page.
			t, err := buildTimelineData(fmt.Sprintf("%s-%d", d.ID, k+1), tl, order, drawn)
			if err != nil {
				return diagramData{}, err
			}
			t.ChildIndex = first + k
			d.Timelines = append(d.Timelines, t)
		}
		docs = append(docs, d)
	}

	return diagramData{
		Overrides: overrides,
		Documents: docs,
	}, nil
}

// buildTimelineData builds the grid of one timeline. drawn holds the
// slices that earlier grids of the document have drawn: a slice shows its
// tests only the first time it is drawn. buildTimelineData adds the
// slices of tl to drawn.
func buildTimelineData(prefix string, tl timeline, order laneOrder, drawn map[*ast.Slice]bool) (timelineData, error) {
	l := computeLayout(tl.slices, order)

	withTests := make([]bool, len(l.slices))
	for i, slice := range l.slices {
		withTests[i] = !drawn[slice] && len(slice.Tests) > 0
		drawn[slice] = true
	}

	comment, err := renderComment(tl.comment)
	if err != nil {
		return timelineData{}, err
	}

	// Slice columns for CSS
	var cols []sliceColumnData
	first := 1
	if l.hasSwimlanes {
		cols = append(cols, sliceColumnData{ChildIndex: 1, StartCol: 1, Span: 1})
		first = 2
	}
	for i := range l.slices {
		cols = append(cols, sliceColumnData{
			ChildIndex: i + first,
			StartCol:   l.sliceStartCol[i],
			Span:       l.sliceWidths[i],
		})
	}

	// Slice names
	var names []sliceNameData
	for _, slice := range l.slices {
		if slice == placeholder {
			names = append(names, sliceNameData{})
			continue
		}
		displayName := slice.Name
		if displayName == "" {
			displayName = "(anonymous)"
		}
		comment, err := renderComment(slice.Comment)
		if err != nil {
			return timelineData{}, err
		}
		names = append(names, sliceNameData{DisplayName: displayName, Comment: comment})
	}

	anchors := elementAnchors(prefix, l)

	// Rows
	var rows []rowData

	// Trigger rows (one per swimlane)
	for _, lane := range l.triggerLanes {
		rows = append(rows, buildElementRow(l, anchors, "emlang-row-triggers", lane, func(e *ast.Element) bool {
			return e.Type == ast.ElementTrigger && e.Swimlane == lane
		}))
	}

	// Main row (commands + views)
	if l.hasMainRow {
		rows = append(rows, buildElementRow(l, anchors, "emlang-row-main", "", func(e *ast.Element) bool {
			return e.Type == ast.ElementCommand || e.Type == ast.ElementView
		}))
	}

	// Event rows (one per swimlane)
	for _, lane := range l.eventLanes {
		rows = append(rows, buildElementRow(l, anchors, "emlang-row-events", lane, func(e *ast.Element) bool {
			return (e.Type == ast.ElementEvent || e.Type == ast.ElementException) && e.Swimlane == lane
		}))
	}

	// Tests row
	if slices.Contains(withTests, true) {
		row, err := buildTestsRow(l, withTests)
		if err != nil {
			return timelineData{}, err
		}
		rows = append(rows, row)
	}

	return timelineData{
		Name:         tl.name,
		Comment:      comment,
		TotalColumns: l.totalColumns,
		HasSwimlanes: l.hasSwimlanes,
		SliceColumns: cols,
		SliceNames:   names,
		Rows:         rows,
		Connectors:   buildConnectors(l, anchors),
	}, nil
}

// elementAnchors gives each element of a timeline a CSS anchor name,
// unique on the page because it starts with prefix. A slice named twice
// in a timeline gets two sets of names, one per position. The name is made
// of the prefix, built from the document id, and a counter only, which
// makes it safe to insert as template.CSS.
func elementAnchors(prefix string, l *layout) [][]template.CSS {
	anchors := make([][]template.CSS, len(l.slices))
	n := 0
	for i, slice := range l.slices {
		for range slice.Elements {
			n++
			anchors[i] = append(anchors[i], template.CSS(fmt.Sprintf("--%s-%d", prefix, n)))
		}
	}
	return anchors
}

// rowIndex returns the position of the row holding elem, counted from the
// top, with the row order of buildTimelineData.
func rowIndex(l *layout, elem *ast.Element) int {
	lanePos := func(lanes []string, lane string) int {
		for i, s := range lanes {
			if s == lane {
				return i
			}
		}
		return 0
	}
	switch elem.Type {
	case ast.ElementTrigger:
		return lanePos(l.triggerLanes, elem.Swimlane)
	case ast.ElementCommand, ast.ElementView:
		return len(l.triggerLanes)
	default:
		return len(l.triggerLanes) + 1 + lanePos(l.eventLanes, elem.Swimlane)
	}
}

// buildConnectors links each element to the next one in its slice. The
// browser places each connector between its two elements with CSS anchor
// positioning, so the HTML needs no script. The generator only knows
// whether the connector goes down, up or stays in the same row, and picks the
// diagonal to draw from that.
func buildConnectors(l *layout, anchors [][]template.CSS) []connectorData {
	var connectors []connectorData
	for k, slice := range l.slices {
		elems := slice.Elements
		for i := 1; i < len(elems); i++ {
			from, to := rowIndex(l, elems[i-1]), rowIndex(l, elems[i])
			dir := "flat"
			if to > from {
				dir = "down"
			} else if to < from {
				dir = "up"
			}
			connectors = append(connectors, connectorData{
				From:      anchors[k][i-1],
				To:        anchors[k][i],
				Direction: dir,
			})
		}
	}
	return connectors
}

func buildElementRow(l *layout, anchors [][]template.CSS, class string, lane string, match func(*ast.Element) bool) rowData {
	var slices []rowSliceData
	for k, slice := range l.slices {
		var elems []elementData
		for i, elem := range slice.Elements {
			if match(elem) {
				elems = append(elems, elementData{
					CSSClass: "emlang-" + elem.Type.String(),
					Name:     elem.Name,
					GridCol:  i + 1,
					Anchor:   anchors[k][i],
					Props:    buildProps(elem.Props),
				})
			}
		}
		slices = append(slices, rowSliceData{Elements: elems})
	}
	return rowData{
		Class:        class,
		HasSwimlanes: l.hasSwimlanes,
		Swimlane:     lane,
		Slices:       slices,
	}
}

// buildTestsRow builds the tests row of a timeline. Only the slices at the
// positions where withTests is true show their tests.
func buildTestsRow(l *layout, withTests []bool) (rowData, error) {
	var cells []rowSliceData
	for i, slice := range l.slices {
		var tests []testData
		if !withTests[i] {
			cells = append(cells, rowSliceData{})
			continue
		}
		for _, tn := range slice.TestOrder {
			test := slice.Tests[tn]
			comment, err := renderComment(test.Comment)
			if err != nil {
				return rowData{}, err
			}
			tests = append(tests, testData{
				Name:     test.Name,
				Comment:  comment,
				HasGiven: test.HasGiven,
				Given:    buildTestElements(test.Given),
				HasWhen:  test.HasWhen,
				When:     buildTestElements(test.When),
				HasThen:  test.HasThen,
				Then:     buildTestElements(test.Then),
			})
		}
		cells = append(cells, rowSliceData{Tests: tests})
	}
	return rowData{
		Class:        "emlang-row-tests",
		HasSwimlanes: l.hasSwimlanes,
		Slices:       cells,
	}, nil
}

func buildTestElements(elems []*ast.Element) []elementData {
	var result []elementData
	for _, elem := range elems {
		result = append(result, elementData{
			CSSClass: "emlang-" + elem.Type.String(),
			Name:     elem.Name,
			Props:    buildProps(elem.Props),
		})
	}
	return result
}

func buildProps(props []ast.PropEntry) []propData {
	if len(props) == 0 {
		return nil
	}
	result := make([]propData, len(props))
	for i, p := range props {
		result[i] = propData{
			Key:   p.Key,
			Value: fmt.Sprintf("%v", p.Value),
		}
	}
	return result
}

// Generate creates an HTML diagram from the given document.
func (g *Generator) Generate(doc *ast.Document) ([]byte, error) {
	if len(doc.SubDocs) == 0 {
		return []byte(""), nil
	}

	data, err := g.buildDiagramData(doc)
	if err != nil {
		return nil, fmt.Errorf("rendering comment: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "diagram", data); err != nil {
		return nil, fmt.Errorf("executing diagram template: %w", err)
	}

	return buf.Bytes(), nil
}
