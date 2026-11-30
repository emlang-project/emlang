package parser

import (
	"strings"
	"testing"

	"github.com/emlang-project/emlang/internal/ast"
)

func TestParseEmptyDocument(t *testing.T) {
	input := ``
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc == nil {
		t.Fatal("expected document, got nil")
	}
}

func TestParseSimpleSlice(t *testing.T) {
	input := `
slices:
  user-registration:
    - t: User/ClickRegister
    - c: RegisterUser
    - e: UserRegistered
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.Slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(doc.Slices))
	}

	slice, ok := doc.Slices["user-registration"]
	if !ok {
		t.Fatal("expected slice 'user-registration'")
	}

	if len(slice.Elements) != 3 {
		t.Fatalf("expected 3 elements, got %d", len(slice.Elements))
	}

	// Check trigger
	if slice.Elements[0].Type != ast.ElementTrigger {
		t.Errorf("expected trigger, got %s", slice.Elements[0].Type)
	}
	if slice.Elements[0].Swimlane != "User" {
		t.Errorf("expected swimlane 'User', got %q", slice.Elements[0].Swimlane)
	}
	if slice.Elements[0].Name != "ClickRegister" {
		t.Errorf("expected name 'ClickRegister', got %q", slice.Elements[0].Name)
	}

	// Check command
	if slice.Elements[1].Type != ast.ElementCommand {
		t.Errorf("expected command, got %s", slice.Elements[1].Type)
	}

	// Check event
	if slice.Elements[2].Type != ast.ElementEvent {
		t.Errorf("expected event, got %s", slice.Elements[2].Type)
	}
}

func TestParseError_AnonymousSlice(t *testing.T) {
	input := `
slices:
  - t: Click
  - c: DoSomething
  - e: SomethingDone
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for anonymous slice (sequence)")
	}
}

func TestParseSliceWithProps(t *testing.T) {
	input := `
slices:
  checkout:
    - c: PlaceOrder
      props:
        customer_id: "123"
        total: 99.99
    - e: OrderPlaced
      props:
        order_id: "456"
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	slice := doc.Slices["checkout"]
	if slice == nil {
		t.Fatal("expected slice 'checkout'")
	}

	cmd := slice.Elements[0]
	if len(cmd.Props) == 0 {
		t.Fatal("expected props on command")
	}
	if cmd.Props[0].Key != "customer_id" || cmd.Props[0].Value != "123" {
		t.Errorf("expected customer_id '123', got %v: %v", cmd.Props[0].Key, cmd.Props[0].Value)
	}
}

func TestParseAllPrefixes(t *testing.T) {
	tests := []struct {
		prefix   string
		expected ast.ElementType
	}{
		{"t", ast.ElementTrigger},
		{"trg", ast.ElementTrigger},
		{"trigger", ast.ElementTrigger},
		{"c", ast.ElementCommand},
		{"cmd", ast.ElementCommand},
		{"command", ast.ElementCommand},
		{"e", ast.ElementEvent},
		{"evt", ast.ElementEvent},
		{"event", ast.ElementEvent},
		{"x", ast.ElementException},
		{"err", ast.ElementException},
		{"exception", ast.ElementException},
		{"v", ast.ElementView},
		{"view", ast.ElementView},
	}

	for _, tc := range tests {
		t.Run(tc.prefix, func(t *testing.T) {
			input := "slices:\n  test:\n    - " + tc.prefix + ": TestElement\n"
			doc, err := Parse(strings.NewReader(input))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			slice := doc.Slices["test"]
			if slice == nil {
				t.Fatal("expected slice 'test'")
			}
			if len(slice.Elements) != 1 {
				t.Fatalf("expected 1 element, got %d", len(slice.Elements))
			}
			if slice.Elements[0].Type != tc.expected {
				t.Errorf("expected %s, got %s", tc.expected, slice.Elements[0].Type)
			}
		})
	}
}

func TestParseError_InvalidYAML(t *testing.T) {
	input := `
slices:
  test:
    - invalid yaml here
      broken: indentation
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestParseError_ElementWithoutName(t *testing.T) {
	input := `
slices:
  test:
    - e:
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for element without name")
	}
}

func TestParseError_EmptyNameAfterSwimlane(t *testing.T) {
	input := `
slices:
  test:
    - e: ff/
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for empty name after swimlane")
	}
}

func TestParseError_WhitespaceNameAfterSwimlane(t *testing.T) {
	input := `
slices:
  test:
    - e: "ff/ "
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for whitespace-only name after swimlane")
	}
}

func TestParseEmptySlicePlaceholder(t *testing.T) {
	input := `
slices:
  FooBar:
  BarBaz:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.Slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(doc.Slices))
	}

	foo := doc.Slices["FooBar"]
	if foo == nil {
		t.Fatal("expected slice 'FooBar'")
	}
	if len(foo.Elements) != 0 {
		t.Errorf("expected 0 elements, got %d", len(foo.Elements))
	}

	bar := doc.Slices["BarBaz"]
	if bar == nil {
		t.Fatal("expected slice 'BarBaz'")
	}
	if len(bar.Elements) != 0 {
		t.Errorf("expected 0 elements, got %d", len(bar.Elements))
	}
}

func TestParseError_UnknownKey(t *testing.T) {
	input := `
slices:
  test:
    - unknown: Element
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for unknown key")
	}
}

func TestParseError_MultipleTypes(t *testing.T) {
	input := `
slices:
  test:
    - t: Trigger
      c: Command
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for multiple type keys")
	}
}

func TestParseWhenMultipleCommands(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests:
      multi-when:
        when:
          - c: First
          - c: Second
        then:
          - e: Done
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test := doc.Slices["MySlice"].Tests["multi-when"]
	if test == nil {
		t.Fatal("expected test 'multi-when'")
	}
	if len(test.When) != 2 {
		t.Errorf("expected 2 when elements, got %d", len(test.When))
	}
}

func TestParseEmptyTest(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests:
      TodoTest:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test := doc.Slices["MySlice"].Tests["TodoTest"]
	if test == nil {
		t.Fatal("expected test 'TodoTest'")
	}
	if len(test.Given) != 0 {
		t.Errorf("expected 0 given elements, got %d", len(test.Given))
	}
	if len(test.When) != 0 {
		t.Errorf("expected 0 when elements, got %d", len(test.When))
	}
	if len(test.Then) != 0 {
		t.Errorf("expected 0 then elements, got %d", len(test.Then))
	}
}

func TestParseTestWithoutWhen(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests:
      GivenThenOnly:
        given:
          - e: SomeEvent
        then:
          - e: AnotherEvent
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test := doc.Slices["MySlice"].Tests["GivenThenOnly"]
	if test == nil {
		t.Fatal("expected test 'GivenThenOnly'")
	}
	if len(test.Given) != 1 {
		t.Errorf("expected 1 given element, got %d", len(test.Given))
	}
	if len(test.When) != 0 {
		t.Errorf("expected 0 when elements, got %d", len(test.When))
	}
	if len(test.Then) != 1 {
		t.Errorf("expected 1 then element, got %d", len(test.Then))
	}
}

func TestParseTestWithoutThen(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests:
      WhenOnly:
        when:
          - c: DoSomething
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test := doc.Slices["MySlice"].Tests["WhenOnly"]
	if test == nil {
		t.Fatal("expected test 'WhenOnly'")
	}
	if len(test.When) != 1 {
		t.Errorf("expected 1 when element, got %d", len(test.When))
	}
	if len(test.Then) != 0 {
		t.Errorf("expected 0 then elements, got %d", len(test.Then))
	}
}

func TestParseSwimlane(t *testing.T) {
	input := `
slices:
  test:
    - t: Customer/ClickButton
    - e: System/EventFired
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	slice := doc.Slices["test"]

	trigger := slice.Elements[0]
	if trigger.Swimlane != "Customer" {
		t.Errorf("expected swimlane 'Customer', got %q", trigger.Swimlane)
	}
	if trigger.Name != "ClickButton" {
		t.Errorf("expected name 'ClickButton', got %q", trigger.Name)
	}

	event := slice.Elements[1]
	if event.Swimlane != "System" {
		t.Errorf("expected swimlane 'System', got %q", event.Swimlane)
	}
	if event.Name != "EventFired" {
		t.Errorf("expected name 'EventFired', got %q", event.Name)
	}
}

func TestParseMultipleSlices(t *testing.T) {
	input := `
slices:
  slice-one:
    - c: CommandOne
    - e: EventOne
  slice-two:
    - c: CommandTwo
    - e: EventTwo
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.Slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(doc.Slices))
	}

	if doc.Slices["slice-one"] == nil {
		t.Error("expected slice 'slice-one'")
	}
	if doc.Slices["slice-two"] == nil {
		t.Error("expected slice 'slice-two'")
	}
}

func TestParseExtendedSlice(t *testing.T) {
	input := `
slices:
  UserRegistration:
    steps:
      - t: Customer/RegistrationForm
      - c: RegisterUser
      - e: UserRegistered
    tests:
      EmailMustBeUnique:
        given:
          - e: UserRegistered
        when:
          - c: RegisterUser
        then:
          - x: EmailAlreadyInUse
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.Slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(doc.Slices))
	}

	slice := doc.Slices["UserRegistration"]
	if slice == nil {
		t.Fatal("expected slice 'UserRegistration'")
	}

	// Check steps
	if len(slice.Elements) != 3 {
		t.Fatalf("expected 3 elements, got %d", len(slice.Elements))
	}
	if slice.Elements[0].Type != ast.ElementTrigger {
		t.Errorf("expected trigger, got %s", slice.Elements[0].Type)
	}
	if slice.Elements[1].Type != ast.ElementCommand {
		t.Errorf("expected command, got %s", slice.Elements[1].Type)
	}
	if slice.Elements[2].Type != ast.ElementEvent {
		t.Errorf("expected event, got %s", slice.Elements[2].Type)
	}

	// Check attached tests
	if len(slice.Tests) != 1 {
		t.Fatalf("expected 1 attached test, got %d", len(slice.Tests))
	}

	test := slice.Tests["EmailMustBeUnique"]
	if test == nil {
		t.Fatal("expected test 'EmailMustBeUnique'")
	}

	if len(test.Given) != 1 {
		t.Errorf("expected 1 given element, got %d", len(test.Given))
	}
	if len(test.When) != 1 {
		t.Errorf("expected 1 when element, got %d", len(test.When))
	}
	if len(test.Then) != 1 {
		t.Errorf("expected 1 then element, got %d", len(test.Then))
	}
	if test.Then[0].Type != ast.ElementException {
		t.Errorf("expected exception, got %s", test.Then[0].Type)
	}
}

func TestParseMixedSliceForms(t *testing.T) {
	input := `
slices:
  DirectSlice:
    - c: DoSomething
    - e: SomethingDone

  ExtendedSlice:
    steps:
      - c: DoOther
      - e: OtherDone
    tests:
      TestOther:
        when:
          - c: DoOther
        then:
          - e: OtherDone
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.Slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(doc.Slices))
	}

	// Direct form
	direct := doc.Slices["DirectSlice"]
	if direct == nil {
		t.Fatal("expected slice 'DirectSlice'")
	}
	if len(direct.Elements) != 2 {
		t.Errorf("expected 2 elements, got %d", len(direct.Elements))
	}
	if len(direct.Tests) != 0 {
		t.Errorf("expected 0 tests for direct slice, got %d", len(direct.Tests))
	}

	// Extended form
	extended := doc.Slices["ExtendedSlice"]
	if extended == nil {
		t.Fatal("expected slice 'ExtendedSlice'")
	}
	if len(extended.Elements) != 2 {
		t.Errorf("expected 2 elements, got %d", len(extended.Elements))
	}
	if len(extended.Tests) != 1 {
		t.Errorf("expected 1 test for extended slice, got %d", len(extended.Tests))
	}
}

func TestParseExtendedSliceWithoutTests(t *testing.T) {
	input := `
slices:
  SliceWithSteps:
    steps:
      - c: DoSomething
      - e: SomethingDone
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	slice := doc.Slices["SliceWithSteps"]
	if slice == nil {
		t.Fatal("expected slice 'SliceWithSteps'")
	}
	if len(slice.Elements) != 2 {
		t.Errorf("expected 2 elements, got %d", len(slice.Elements))
	}
}

func TestParseError_ExtendedSliceMissingSteps(t *testing.T) {
	input := `
slices:
  Invalid:
    tests:
      TestOnly:
        when:
          - c: DoSomething
        then:
          - e: SomethingDone
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for extended slice without steps")
	}
}

func TestParseSliceTestWithoutGiven(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests:
      MyTest:
        when:
          - c: DoSomething
        then:
          - e: SomethingDone
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test := doc.Slices["MySlice"].Tests["MyTest"]
	if test == nil {
		t.Fatal("expected test 'MyTest'")
	}
	if len(test.Given) != 0 {
		t.Errorf("expected 0 given elements, got %d", len(test.Given))
	}
	if len(test.When) != 1 {
		t.Errorf("expected 1 when element, got %d", len(test.When))
	}
	if len(test.Then) != 1 {
		t.Errorf("expected 1 then element, got %d", len(test.Then))
	}
}

// v0.4.0: multi-document support

func TestParseMultiDocument(t *testing.T) {
	input := `---
slices:
  UserRegistration:
    - t: Customer/RegistrationForm
    - c: RegisterUser
    - e: UserRegistered
---
slices:
  UserDeletion:
    - t: Admin/UserManagement
    - c: DeleteUser
    - e: UserDeleted
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.Slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(doc.Slices))
	}

	if doc.Slices["UserRegistration"] == nil {
		t.Error("expected slice 'UserRegistration'")
	}
	if doc.Slices["UserDeletion"] == nil {
		t.Error("expected slice 'UserDeletion'")
	}

	// SubDocs
	if len(doc.SubDocs) != 2 {
		t.Fatalf("expected 2 SubDocs, got %d", len(doc.SubDocs))
	}
	if doc.SubDocs[0].Slices["UserRegistration"] == nil {
		t.Error("expected SubDoc[0] to contain 'UserRegistration'")
	}
	if doc.SubDocs[1].Slices["UserDeletion"] == nil {
		t.Error("expected SubDoc[1] to contain 'UserDeletion'")
	}
	if len(doc.SubDocs[0].SliceOrder) != 1 || doc.SubDocs[0].SliceOrder[0] != "UserRegistration" {
		t.Errorf("expected SubDoc[0] SliceOrder=['UserRegistration'], got %v", doc.SubDocs[0].SliceOrder)
	}
	if len(doc.SubDocs[1].SliceOrder) != 1 || doc.SubDocs[1].SliceOrder[0] != "UserDeletion" {
		t.Errorf("expected SubDoc[1] SliceOrder=['UserDeletion'], got %v", doc.SubDocs[1].SliceOrder)
	}
}

func TestParseMultiDocumentWithExtendedForm(t *testing.T) {
	input := `---
slices:
  UserRegistration:
    - t: Customer/RegistrationForm
    - c: RegisterUser
    - e: UserRegistered
---
slices:
  UserDeletion:
    steps:
      - t: Admin/UserManagement
      - c: DeleteUser
      - e: UserDeleted
    tests:
      CannotDeleteActiveUser:
        given:
          - e: UserAuthenticated
        when:
          - c: DeleteUser
        then:
          - x: UserCurrentlyActive
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.Slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(doc.Slices))
	}

	deletion := doc.Slices["UserDeletion"]
	if deletion == nil {
		t.Fatal("expected slice 'UserDeletion'")
	}
	if len(deletion.Tests) != 1 {
		t.Fatalf("expected 1 test, got %d", len(deletion.Tests))
	}

	test := deletion.Tests["CannotDeleteActiveUser"]
	if test == nil {
		t.Fatal("expected test 'CannotDeleteActiveUser'")
	}
	if test.When == nil {
		t.Fatal("expected when element")
	}
	if len(test.Then) != 1 {
		t.Fatalf("expected 1 then element, got %d", len(test.Then))
	}
	if test.Then[0].Type != ast.ElementException {
		t.Errorf("expected exception, got %s", test.Then[0].Type)
	}
}

func TestParseError_UnknownTopLevelKey(t *testing.T) {
	input := `
slices:
  test:
    - c: DoSomething
    - e: SomethingDone
tests:
  my-test:
    when:
      - c: DoSomething
    then:
      - e: SomethingDone
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for unknown top-level key 'tests'")
	}
}

func TestSubDocsBackwardsCompat(t *testing.T) {
	input := `
slices:
  slice-one:
    - c: CommandOne
    - e: EventOne
  slice-two:
    - c: CommandTwo
    - e: EventTwo
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Merged slices still work
	if len(doc.Slices) != 2 {
		t.Fatalf("expected 2 merged slices, got %d", len(doc.Slices))
	}

	// SubDocs populated
	if len(doc.SubDocs) != 1 {
		t.Fatalf("expected 1 SubDoc, got %d", len(doc.SubDocs))
	}

	sd := doc.SubDocs[0]
	if len(sd.Slices) != 2 {
		t.Fatalf("expected 2 slices in SubDoc, got %d", len(sd.Slices))
	}
	if len(sd.SliceOrder) != 2 {
		t.Fatalf("expected SliceOrder length 2, got %d", len(sd.SliceOrder))
	}

	// Same slice objects in both
	if doc.Slices["slice-one"] != sd.Slices["slice-one"] {
		t.Error("expected same Slice pointer in doc.Slices and SubDoc.Slices")
	}
}

func TestSubDocsSliceOrder(t *testing.T) {
	input := `
slices:
  alpha:
    - c: A
  beta:
    - c: B
  gamma:
    - c: C
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(doc.SubDocs) != 1 {
		t.Fatalf("expected 1 SubDoc, got %d", len(doc.SubDocs))
	}

	order := doc.SubDocs[0].SliceOrder
	expected := []string{"alpha", "beta", "gamma"}
	if len(order) != len(expected) {
		t.Fatalf("expected SliceOrder %v, got %v", expected, order)
	}
	for i, name := range expected {
		if order[i] != name {
			t.Errorf("expected SliceOrder[%d]=%q, got %q", i, name, order[i])
		}
	}
}

func TestParseError_NameEndingWithSlash(t *testing.T) {
	input := `
slices:
  test:
    - e: foo/
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for element name ending with /")
	}
}

func TestParseError_JustSlash(t *testing.T) {
	input := `
slices:
  test:
    - e: /
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for element name that is just /")
	}
}

func TestParseError_EmptyDirectSlice(t *testing.T) {
	input := `
slices:
  empty-slice: []
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for empty direct slice")
	}
}

func TestParseNullSlices(t *testing.T) {
	input := `
slices:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Slices) != 0 {
		t.Errorf("expected 0 slices, got %d", len(doc.Slices))
	}
}

func TestParseNullSteps(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	slice := doc.Slices["MySlice"]
	if slice == nil {
		t.Fatal("expected slice 'MySlice'")
	}
	if len(slice.Elements) != 0 {
		t.Errorf("expected 0 elements, got %d", len(slice.Elements))
	}
}

func TestParseError_EmptyStepsList(t *testing.T) {
	input := `
slices:
  MySlice:
    steps: []
`
	_, err := Parse(strings.NewReader(input))
	if err == nil {
		t.Fatal("expected error for empty steps list")
	}
}

func TestParseNullTests(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	slice := doc.Slices["MySlice"]
	if slice == nil {
		t.Fatal("expected slice 'MySlice'")
	}
	if len(slice.Tests) != 0 {
		t.Errorf("expected 0 tests, got %d", len(slice.Tests))
	}
}

func TestParseEmptyTestsMapping(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests: {}
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	slice := doc.Slices["MySlice"]
	if slice == nil {
		t.Fatal("expected slice 'MySlice'")
	}
	if len(slice.Tests) != 0 {
		t.Errorf("expected 0 tests, got %d", len(slice.Tests))
	}
}

func TestParseNullGivenWhenThen(t *testing.T) {
	input := `
slices:
  MySlice:
    steps:
      - c: DoSomething
      - e: SomethingDone
    tests:
      NullSections:
        given:
        when:
        then:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test := doc.Slices["MySlice"].Tests["NullSections"]
	if test == nil {
		t.Fatal("expected test 'NullSections'")
	}
	if len(test.Given) != 0 {
		t.Errorf("expected 0 given elements, got %d", len(test.Given))
	}
	if len(test.When) != 0 {
		t.Errorf("expected 0 when elements, got %d", len(test.When))
	}
	if len(test.Then) != 0 {
		t.Errorf("expected 0 then elements, got %d", len(test.Then))
	}
}

func TestParseTestWithException(t *testing.T) {
	input := `
slices:
  PaymentFlow:
    steps:
      - c: ProcessPayment
      - e: PaymentProcessed
      - x: PaymentFailed
    tests:
      payment-fails:
        given:
          - e: OrderCreated
        when:
          - c: ProcessPayment
        then:
          - x: PaymentFailed
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	test := doc.Slices["PaymentFlow"].Tests["payment-fails"]
	if test == nil {
		t.Fatal("expected test 'payment-fails'")
	}

	if len(test.Then) != 1 {
		t.Fatalf("expected 1 then element, got %d", len(test.Then))
	}
	if test.Then[0].Type != ast.ElementException {
		t.Errorf("expected exception in then, got %s", test.Then[0].Type)
	}
}

func TestParseComments(t *testing.T) {
	input := `# first line
# second line
slices:
  # slice comment
  #
  # second paragraph
  Slice1:
    steps:
      - c: Register user # line comment, not kept
      - e: User/User registered
    tests:
      # test comment
      Test1:
        when:
          - c: Register user
      Test2:
        when:
          - c: Register user
  # other slice
  Slice2:
    - c: Register user
---
# separated by a blank line

slices:
  Slice3:
    - c: Register user
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	checks := []struct {
		name string
		got  string
		want string
	}{
		{"document 1", doc.SubDocs[0].Comment, "first line\nsecond line"},
		{"Slice1", doc.Slices["Slice1"].Comment, "slice comment\n\nsecond paragraph"},
		{"Test1", doc.Slices["Slice1"].Tests["Test1"].Comment, "test comment"},
		{"Test2", doc.Slices["Slice1"].Tests["Test2"].Comment, ""},
		{"Slice2", doc.Slices["Slice2"].Comment, "other slice"},
		{"document 2", doc.SubDocs[1].Comment, "separated by a blank line"},
		{"Slice3", doc.Slices["Slice3"].Comment, ""},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: comment = %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestParseImports(t *testing.T) {
	input := `
imports:
  - parts/registration.yaml
  - ../shared/errors.yaml
slices:
  Start:
    - c: Start
---
slices:
  Other:
    - c: Other
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.SubDocs) != 2 {
		t.Fatalf("expected 2 documents, got %d", len(doc.SubDocs))
	}
	imports := doc.SubDocs[0].Imports
	if len(imports) != 2 {
		t.Fatalf("expected 2 imports, got %d", len(imports))
	}
	if imports[0].Path != "parts/registration.yaml" || imports[0].Line != 3 || imports[0].Column != 5 {
		t.Errorf("unexpected first import: %+v", *imports[0])
	}
	if imports[1].Path != "../shared/errors.yaml" {
		t.Errorf("unexpected second import: %q", imports[1].Path)
	}
	if len(doc.SubDocs[1].Imports) != 0 {
		t.Errorf("second document must not see the imports of the first")
	}
}

func TestParseImportsWithoutSlices(t *testing.T) {
	doc, err := Parse(strings.NewReader("imports:\n  - a.yaml\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.SubDocs[0].Imports) != 1 {
		t.Fatalf("expected 1 import")
	}
}

func TestParseImportsNull(t *testing.T) {
	doc, err := Parse(strings.NewReader("imports:\nslices:\n  A:\n    - c: A\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.SubDocs[0].Imports) != 0 {
		t.Fatalf("expected no import")
	}
}

func TestParseImportsErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"string", "imports: a.yaml\n", "imports must be a list"},
		{"mapping", "imports:\n  path: a.yaml\n", "imports must be a list"},
		{"object item", "imports:\n  - path: a.yaml\n", "import must be a string"},
		{"number item", "imports:\n  - 42\n", "import must be a string"},
		{"null item", "imports:\n  - ~\n", "import must be a string"},
		{"empty", "imports:\n  - ''\n", "path is empty"},
		{"absolute", "imports:\n  - /home/me/a.yaml\n", "path must be relative"},
		{"drive", "imports:\n  - C:/a.yaml\n", "path must not contain ':'"},
		{"url", "imports:\n  - https://example.com/a.yaml\n", "path must not contain ':'"},
		{"colon", "imports:\n  - notes:v2.yaml\n", "path must not contain ':'"},
		{"backslash", "imports:\n  - shared\\\\a.yaml\n", "path must use / as separator"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.input))
			if err == nil {
				t.Fatalf("expected error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("expected error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestParseDocumentCommentOnImports(t *testing.T) {
	input := `# Registration model
imports:
  - a.yaml
slices:
  A:
    - c: A
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := doc.SubDocs[0].Comment; got != "Registration model" {
		t.Errorf("document comment: got %q", got)
	}
}

func TestParseError_NoRootKey(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty mapping", "{}\n", "document at line 1 must be a mapping with a slices, imports or timelines key"},
		{"empty document", "slices:\n---\n", "document at line 2 must be a mapping with a slices, imports or timelines key"},
		{"null document", "---\n", "document at line 1 must be a mapping with a slices, imports or timelines key"},
		{"list", "- a\n", "document at line 1 must be a mapping with a slices, imports or timelines key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.input))
			if err == nil {
				t.Fatalf("expected error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("expected error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestParseCommentsOnlyFile(t *testing.T) {
	doc, err := Parse(strings.NewReader("# nothing yet\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.SubDocs) != 0 {
		t.Errorf("expected no document, got %d", len(doc.SubDocs))
	}
}

func TestParseTimelines(t *testing.T) {
	input := `slices:
  A:
    - c: A
  B:
    - c: B
timelines:
  Happy path:
    - A
    - B
    - A
  Placeholder:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tls := doc.SubDocs[0].Timelines
	if len(tls) != 2 {
		t.Fatalf("expected 2 timelines, got %d", len(tls))
	}
	if tls[0].Name != "Happy path" || tls[0].Line != 7 || tls[0].Column != 3 {
		t.Errorf("first timeline = %q at %d:%d", tls[0].Name, tls[0].Line, tls[0].Column)
	}
	var names []string
	for _, ref := range tls[0].Slices {
		names = append(names, ref.Name)
	}
	if got := strings.Join(names, ","); got != "A,B,A" {
		t.Errorf("slices of the first timeline = %s, want A,B,A", got)
	}
	if ref := tls[0].Slices[1]; ref.Line != 9 || ref.Column != 7 {
		t.Errorf("slice ref B at %d:%d, want 9:7", ref.Line, ref.Column)
	}
	if tls[1].Name != "Placeholder" || len(tls[1].Slices) != 0 {
		t.Errorf("second timeline = %q with %d slices", tls[1].Name, len(tls[1].Slices))
	}
}

func TestParseTimelinesOnly(t *testing.T) {
	doc, err := Parse(strings.NewReader("timelines:\n  Late return:\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.SubDocs[0].Timelines) != 1 {
		t.Fatalf("expected 1 timeline")
	}
}

func TestParseTimelinesNull(t *testing.T) {
	doc, err := Parse(strings.NewReader("slices:\n  A:\ntimelines:\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.SubDocs[0].Timelines) != 0 {
		t.Fatalf("expected no timeline")
	}
}

func TestParseTimelinesErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"list", "timelines:\n  - A\n", "timelines must be a mapping at line 2"},
		{"scalar timeline", "timelines:\n  T: A\n", `timeline "T" must be a list of slice names at line 2`},
		{"object item", "timelines:\n  T:\n    - a: 1\n", `timeline "T": slice name must be a string at line 3`},
		{"number item", "timelines:\n  T:\n    - 12\n", `timeline "T": slice name must be a string at line 3`},
		{"defined twice", "timelines:\n  T:\n  T:\n", `timeline "T" at line 3 is already defined at line 2`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.input))
			if err == nil {
				t.Fatalf("expected error")
			}
			if err.Error() != tt.want {
				t.Errorf("error = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestParseTimelineComments(t *testing.T) {
	input := `slices:
  A:
timelines:
  # The main path.
  # Second line.
  Happy path:
    - A

  # Kept for later.
  Later:
  Other:
`
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tls := doc.SubDocs[0].Timelines
	want := []string{"The main path.\nSecond line.", "Kept for later.", ""}
	for i, w := range want {
		if tls[i].Comment != w {
			t.Errorf("comment of %q = %q, want %q", tls[i].Name, tls[i].Comment, w)
		}
	}
}
