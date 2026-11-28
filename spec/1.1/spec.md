# Emlang Specification 1.1

Emlang is a YAML-based DSL for describing systems with Event Modeling patterns.

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD", "SHOULD NOT", "RECOMMENDED", "MAY", and "OPTIONAL" in this document are to be interpreted as described in [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119).

## Overview

- An Emlang file MUST be a valid YAML file
- Each YAML document MUST contain a `slices` top-level key, unless it contains an `imports` key
- `slices` MAY be empty (null value in YAML)
- A file MAY contain multiple YAML documents separated by `---`
- The root object MUST NOT contain properties other than `slices` and `imports` (see [Imports](#imports))

```yaml
---
slices:
  SliceName:
    - t: Swimlane/TriggerName
    - c: DoSomething
    - e: SomethingDone
```

## Elements

Emlang defines 5 element types, each with multiple prefix forms:

| Type      | Short | Acronym | Long         |
|-----------|-------|---------|--------------|
| Trigger   | `t:`  | `trg:`  | `trigger:`   |
| Command   | `c:`  | `cmd:`  | `command:`   |
| Event     | `e:`  | `evt:`  | `event:`     |
| Exception | `x:`  | `err:`  | `exception:` |
| View      | `v:`  |         | `view:`      |

- All prefix forms of a given type are semantically equivalent
- An element MUST contain exactly one type key
- An element MUST NOT contain more than one type key
- An element MAY contain a `props` key
- An element MUST NOT contain keys other than one type key and `props`

```yaml
# ✅ Valid
- c: RegisterUser
- e: UserRegistered

# ❌ Invalid: two type keys in the same item
- c: RegisterUser
  e: UserRegistered
```

### Naming

- Element names are free-form text
- Names MUST NOT be empty
- Names MUST NOT end with `/` (a swimlane prefix alone is not a valid name)
- Names MAY contain spaces, accents, and special characters

```yaml
# ✅ Valid
- c: RegisterUser
- e: Utilisateur enregistré

# ❌ Invalid: empty name
- e:
- e: foo/
- e: /
```

### Swimlanes

- Swimlanes are OPTIONAL
- A swimlane MUST be specified as a prefix separated by `/` before the element name
- The swimlane is the text before the first `/`. The rest is the element name, which MAY contain `/`
- Spaces around the swimlane and around the element name are ignored. An empty swimlane, as in `/RegisterUser`, means no swimlane

```yaml
- t: Customer/RegistrationForm   # Swimlane: Customer
- e: User/UserRegistered         # Swimlane: User
- c: RegisterUser                # No swimlane
- e: Order/Line/Added            # Swimlane: Order, name: Line/Added
- c: User / Register             # Swimlane: User, name: Register
```

### Properties

- Properties are OPTIONAL
- Properties MUST be defined under a `props` key
- The `props` value MUST be an object or empty (null value in YAML)
- The structure of `props` is free-form. Consuming tools decide how to interpret it

```yaml
- c: RegisterUser
  props:
    email: string
    password: string
```

## Slices

- A slice is a named sequence of elements representing a business scenario
- A slice MAY be empty (null value in YAML)
- A non-empty slice MUST be in either direct form or extended form

```yaml
# ✅ Valid: empty slices
slices:
  FooBar:
  BarBaz:
```

### Direct Form

- The direct form is a list of elements
- SHOULD be used when a slice has no attached tests

```yaml
slices:
  UserRegistration:
    - t: Customer/RegistrationForm
    - c: RegisterUser
    - e: User/UserRegistered
    - v: UserProfile
```

### Extended Form

- The extended form is an object with `steps` and optionally `tests`
- `steps` is REQUIRED but MAY be empty (null value in YAML)
- `tests` is OPTIONAL and MAY be empty (null value in YAML)
- The extended form MUST NOT contain properties other than `steps` and `tests`

```yaml
slices:
  UserRegistration:
    steps:
      - t: Customer/RegistrationForm
      - c: RegisterUser
      - e: User/UserRegistered
    tests:
      EmailMustBeUnique:
        given:
          - e: User/UserRegistered
            props:
              email: joe@example.com
        when:
          - c: RegisterUser
            props:
              email: joe@example.com
        then:
          - x: EmailAlreadyInUse
```

### Multiple Slices

- Multiple slices MAY be defined in the same document
- Both direct and extended forms MAY coexist in the same document

```yaml
slices:
  UserRegistration:
    - t: Customer/RegistrationForm
    - c: RegisterUser
    - e: User/UserRegistered

  UserLogin:
    - t: Customer/LoginForm
    - c: AuthenticateUser
    - e: User/UserAuthenticated
    - v: Dashboard
```

## Tests

- Tests MUST be defined inside a slice using the extended form
- `tests` MAY be empty (null value in YAML)
- Each test follows a Given-When-Then structure

### Test Structure

| Section  | Required | Allowed element types      |
|----------|----------|----------------------------|
| `given`  | No       | `e` (event), `v` (view)    |
| `when`   | No       | `c` (command)              |
| `then`   | No       | `e` (event), `v` (view), `x` (exception) |

- `given`, `when`, and `then` are all OPTIONAL and MAY be empty (null value in YAML)
- A test MAY be empty
- If `given` is present and non-empty, its elements MUST be events or views
- If `when` is present and non-empty, its elements MUST be commands
- If `then` is present and non-empty, its elements MUST be events, views, or exceptions
- A test MUST NOT contain properties other than `given`, `when`, and `then`

```yaml
tests:
  EmailMustBeUnique:
    given:
      - e: User/UserRegistered
        props:
          email: joe@example.com
    when:
      - c: RegisterUser
        props:
          email: joe@example.com
    then:
      - x: EmailAlreadyInUse
```

### Multiple Tests

- A slice MAY contain multiple named tests

```yaml
tests:
  EmailMustBeUnique:
    given:
      - e: UserRegistered
        props:
          email: joe@example.com
    when:
      - c: RegisterUser
        props:
          email: joe@example.com
    then:
      - x: EmailAlreadyInUse

  PasswordMustBeStrong:
    when:
      - c: RegisterUser
        props:
          password: "123"
    then:
      - x: PasswordTooWeak

  TodoCompleteRegistrationFlow:
```

## Document Structure

- A file MAY contain one or more YAML documents
- Documents MUST be separated by `---`
- Each document MUST independently conform to this specification
- Two documents of the same file MAY define the same slice name
- A file with no YAML document is valid and holds no slices

```yaml
---
slices:
  UserRegistration:
    - t: Customer/RegistrationForm
    - c: RegisterUser
    - e: User/UserRegistered

---
slices:
  UserDeletion:
    steps:
      - t: Admin/UserManagement
      - c: DeleteUser
      - e: User/UserDeleted
    tests:
      CannotDeleteActiveUser:
        given:
          - e: User/UserAuthenticated
        when:
          - c: DeleteUser
        then:
          - x: UserCurrentlyActive
```

## Imports

A document MAY import other files. Each imported file adds its slices to the timeline of the document that imports it. Imports split a large model into several files, for example one file per part of the system.

| Term           | Definition                                                                                   |
|----------------|----------------------------------------------------------------------------------------------|
| Main document  | A YAML document of the file given to the tool. Each main document has its own import set.   |
| Import set     | The main document and every file it imports, directly or not. It is validated as a whole.    |

```yaml
# model.yaml
imports:
  - parts/registration.yaml
  - parts/reporting.yaml

slices:
  Start registration:
    - t: Visitor/Landing page
    - c: StartRegistration
    - e: Visitor/RegistrationStarted
```

```yaml
# parts/registration.yaml
imports:
  - ../shared/errors.yaml    # relative to parts/

slices:
  Submit registration:
    - t: Visitor/Submit button
    - c: RegisterUser
    - e: User/UserRegistered
  Confirm email:
    - t: Visitor/Confirmation link
    - c: ConfirmEmail
    - e: User/EmailConfirmed
```

```yaml
# shared/errors.yaml
slices:
  Show submission errors:
    - e: UI/SubmissionRejected
    - v: FormErrors
```

```yaml
# parts/reporting.yaml
slices:
  Registered users:
    - e: User/EmailConfirmed
    - v: RegisteredUsers
```

The timeline of `model.yaml` is: `Start registration`, `Submit registration`, `Confirm email`, `Show submission errors`, `Registered users` (see [Timeline Order](#timeline-order)).

### The `imports` Key

- A document MAY contain an `imports` top-level key
- `imports` MUST be a list of strings, or empty (null value in YAML)
- Each string is a file path
- A document that contains `imports` MAY omit `slices`

```yaml
# ❌ Invalid: a string, not a list
imports: shared/errors.yaml

# ❌ Invalid: an object, not a string
imports:
  - path: shared/errors.yaml
```

### Paths

- A path MUST be relative to the directory of the file that contains the `imports` key
- A path MUST NOT be empty
- A path MUST NOT start with `/`
- The separator is `/` on every operating system. A path MUST NOT contain `\`
- A path MUST NOT contain `:`. This excludes drives such as `C:` and URLs
- A path MAY contain `..` at any position
- A path names the file exactly, extension included. Tools MUST NOT add an extension. The extension is free
- A path SHOULD match the case of the file name. Whether a tool ignores case is left to the tool
- A path that names no file is an error

```yaml
# models/ui/registration.yaml
imports:
  - ../shared/errors.yaml                # ✅ relative to models/ui/
  - ../../common/errors.yaml             # ✅
  - ../shared/errors                     # ❌ no such file: the extension is missing
  - /home/me/shared/errors.yaml          # ❌ absolute path
  - C:/shared/errors.yaml                # ❌ contains :
  - https://example.com/errors.yaml      # ❌ contains :
  - ..\shared\errors.yaml                # ❌ \ separator
  - ""                                   # ❌ empty path
```

### Imported Files

- An import takes the whole content of a file
- An imported file MUST NOT contain more than one YAML document
- An empty imported file adds nothing, like a document without slices
- An imported file MUST conform to this specification on its own, as a main document
- An imported file MAY contain an `imports` key. Its paths are relative to the directory of that file
- An import cycle is an error
- In a file with several YAML documents, each document has its own imports. A document does not see the imports of another document of the same file

```yaml
# a.yaml
imports:
  - b.yaml

# b.yaml
imports:
  - a.yaml       # ❌ cycle: a.yaml -> b.yaml -> a.yaml
```

```yaml
# model.yaml
imports:
  - parts/registration.yaml      # its slices join this document only

slices:
  Start registration:
    - c: StartRegistration
---
slices:                          # this document imports nothing
  Sign out:
    - c: SignOut
```

### Same File Imported Twice

- A file counts once in an import set, whether it appears twice in a list or is reached through two imports
- Its slices take the place of its first appearance in the [timeline order](#timeline-order). Later appearances have no effect
- Two imports name the same file when their paths, joined to the directory of the file that lists them, are equal once `./`, `..` and doubled `/` are resolved
- `..` is resolved on the text of the path: it removes the previous segment, even when that segment is a symbolic link

```yaml
imports:
  - shared/errors.yaml
  - ./shared/errors.yaml      # no effect: same file, already imported
```

### Timeline Order

- The local slices of a document come first
- The slices of its imports follow, file by file, in the order of `imports`
- The rule applies at every level: the slices of an imported file are followed by those of its own imports, before the next file of the list
- Within a file, the order of slices is kept

### Slice Names

- A slice name MUST be defined only once in an import set

```yaml
# slices/a.yaml
slices:
  Confirm email:
    - c: ConfirmEmail

# slices/b.yaml
slices:
  Confirm email:   # ❌ same name as in slices/a.yaml
    - c: ResendConfirmation
```

### Processing

A tool MUST give the same result as processing a main document in this order:

1. Parse the main document
2. Resolve the imports: read and parse each imported file, then resolve its own imports the same way. Check that each imported file holds at most one document, that there is no cycle, and count each file once
3. Assemble a single document: a `slices` key that holds all the slices, in the [timeline order](#timeline-order), and no `imports` key. `slices` is empty when the import set has no slice
4. Validate the assembled document with the rest of this specification

- The import set means exactly the same as the assembled document
- Each imported file is parsed on its own. A YAML anchor defined in one file is not visible in another
- A tool SHOULD report each error with the file and the line that cause it, not with a position in the assembled document
- For an error in an imported file, a cycle, or a duplicate slice name, a tool SHOULD also show the chain of imports that leads to each file involved

## Comments

- Standard YAML comments (`#`) MAY be used anywhere

```yaml
slices:
  OrderPlacement:
    - t: Customer/ProductPage    # User clicks "Buy Now"
    - c: PlaceOrder              # Validates inventory
    - e: Order/OrderPlaced       # Core domain event
```
