---
name: go-code
description: Use when writing or reviewing Go code in this repo, tests included. Covers Go style, doc comments and test file layout.
---

# Go code

This is the Go style for this repo, plus how Go tests are laid out.

## Where it applies

-   Go code that a task writes or changes, tests included, whether you are writing it or reviewing it.
-   Not generated code, such as unit test mocks. Generated Go files usually start with a `Code generated ... DO NOT EDIT.` comment.
-   Existing code the task does not touch is not rewritten to match this charter.

## Terms

| Term                    | Meaning                                                                                                                                                                                                                                                                                                                             |
| ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Receiver                | The variable a method is called on: `s` in `func (s *Server) Start() error`.                                                                                                                                                                                                                                                        |
| Parameter               | A variable named in a function's or method's parameter list. It holds an input the caller supplied.                                                                                                                                                                                                                                 |
| Initializer-backed `if` | An `if` with a statement before its condition, such as `if value, err := load(); err != nil {`. The values it declares exist only in that `if` and its `else if` and `else` branches.                                                                                                                                               |
| Paragraph               | A run of statements with no blank line between them that does one logical step. The standard also calls this a logical phase.                                                                                                                                                                                                       |
| Grouped declaration     | One `var ( ... )` or `const ( ... )` block that declares several members.                                                                                                                                                                                                                                                           |
| Package-level           | Declared outside any function. Also called global.                                                                                                                                                                                                                                                                                  |
| Doc comment             | A `//` comment placed directly above a declaration, with no blank line between, that Go tools show as that declaration's documentation.                                                                                                                                                                                             |
| Keyed literal           | A struct literal that names each field it sets, such as `File{Path: name}`.                                                                                                                                                                                                                                                         |
| Generated code          | Code written by a tool rather than by a person or agent, such as unit test mocks.                                                                                                                                                                                                                                                   |
| Unit test               | A test kept in `<name>_test.go`, such as `auth_test.go` for `auth.go`, apart from integration tests (rule 43).                                                                                                                                                                                                                      |
| Integration test        | A test in a `<name>_integration_test.go` file, such as `auth_integration_test.go`, that has an `*integration` build tag: `integration`, `serial_integration` or `slow_integration` (rules 43 and 44). In a vertical-slice feature, layer-level tests, such as persistence against a real database, are integration tests (rule 45). |
| e2e test                | In a vertical-slice feature: a full-stack, production-routed test that exercises an endpoint end to end through the real router and middleware.                                                                                                                                                                                     |
| Vertical-slice feature  | A feature whose code, from its endpoint down to its persistence, lives in one folder: `server/<feature>/`.                                                                                                                                                                                                                          |
| Build tag               | A `//go:build <tag>` line at the top of a file. Go compiles the file only when that tag is set, such as with `go test -tags integration`.                                                                                                                                                                                           |

## Rules

### Formatting

1. Format with `gofmt` first. The rules below then choose the code's shape.

### Receiver names

2. Name every method receiver `s`, whatever the receiver's type. Avoid type-derived names such as `srv`, `cfg`, `db` or `wm`, or the first letter of the type, unless a local collision makes `s` unusable.

### Parameters

3. Do not reassign a function or method parameter. This covers direct assignment (`=`), compound assignment (such as `+=`), and using a parameter as the destination of an operation that replaces its value. Bind a transformed or validated value to a new local with a descriptive name: `cleanPath := filepath.Clean(path)`, not `path = filepath.Clean(path)`.
4. Mutating an object a parameter refers to is a separate API-design choice. A function that does it should make that explicit in its contract.

### Vertical spacing

5. Inside functions and closures, separate logical paragraphs with a single blank line. Setup, validation, resource acquisition, side-effecting work, mutation and the final return each get their own paragraph when they are independent steps.
6. Keep validation blocks at the top of a function compact when they are a single gate into the rest of the operation.

    ```go
    if len(kindIDs) == 0 {
    	return graph.Kinds{}, true
    }

    if mappedKinds, err := kindMapper.MapKindIDs(ctx, kindIDs); err == nil {
    	return mappedKinds, true
    }

    return nil, false
    ```

7. Put a blank line between a multi-line call and the next independent operation. This includes logging, progress emission, database calls and other side-effecting calls.
8. Within loops and callbacks, give each filter, transformation, mutation and checkpoint its own paragraph when the block does more than a couple of trivial statements.
9. Do not put blank lines between statements that are one tight operation, such as creating a value and immediately returning it, assigning a field and returning the receiver, or a short `if`/`else if` chain that represents one decision.

### Error handling and scope

10. Prefer an initializer-backed `if` for an operation that can fail. Handle the error where it is raised, and keep successful values scoped to the branch that uses them.
11. Use an `else if` chain when each later step depends on the successful output of the step before. This keeps the happy path close to the failure path and keeps partly initialized variables out of wider scopes.

    ```go
    if content, err := os.ReadFile(path); err != nil {
    	return cfg, err
    } else if err := toml.Unmarshal(content, &cfg); err != nil {
    	return cfg, err
    } else {
    	cfg = cfg.withDefaults()
    	return cfg, nil
    }
    ```

12. When an error needs a special-case branch, nest that branch at the error site, inside the `err != nil` branch.

    ```go
    if record, err := s.db.GetHostRecord(match.IPAddress); err != nil {
    	if !errors.Is(err, db.ErrNotFound) {
    		return err
    	}

    	// Create the missing record here.
    } else {
    	// Update the existing record here.
    }
    ```

13. Use plain early returns when there is no useful success value to scope, or when an initializer chain would make the code harder to follow.

### Variable grouping

14. Group related local variables aggressively in a `var ( ... )` block. This is preferred when several locals set up the state for the same operation, especially when some are initialized and others are left at their zero value. Values scoped by an initializer-backed `if` or an `else if` chain (rules 10 and 11) stay there.

    ```go
    var (
    	records HostRecords

    	txn    = s.db.NewTransaction(false)
    	iter   = txn.NewIterator(badger.DefaultIteratorOptions)
    	prefix = []byte(recordKeyPrefix)
    )
    ```

15. Inside a `var` group, use blank lines to separate conceptual clusters.
16. Prefer a single grouped declaration over several adjacent `var` statements.
17. For a short-lived value used immediately, `:=` is still appropriate, such as `line := scanner.Text()`.

### Logical spacing

Rules 18 to 22 are guidance, not hard formatting rules: prefer readability over mechanically inserting empty lines.

18. Use blank lines inside functions to separate logical phases.
19. Common phase boundaries are: setup before control flow, guard checks before work, resource acquisition before deferred cleanup and use, and mutation before the final return.
20. Within loops, use blank lines so that each filtering or transformation step stands on its own.
21. In a `select` statement, separate the cases with blank lines when each case does distinct work.
22. Avoid splitting tightly coupled statements when the second line is the immediate effect of the first.

### Documentation comments

23. Every function and method declaration, and every struct and interface definition, has a semantically relevant doc comment, whether it is exported or unexported.
24. Document every struct field and interface member individually, including embedded fields and embedded interface elements.
25. Follow Go doc form: start each comment with the declared identifier, when applicable.
26. A comment explains the declaration's purpose, meaning, behavior or contract. A comment that merely restates the identifier without adding useful information does not satisfy rules 23, 24 and 35.

    ```go
    // RecordStore retrieves and persists records.
    type RecordStore interface {
    	// Find returns the record identified by key.
    	Find(ctx context.Context, key string) (Record, error)

    	// Save persists record and returns any write failure.
    	Save(ctx context.Context, record Record) error
    }
    ```

### Function ordering

27. Prefer ordering the functions in a file so that dependencies appear before the functions that call them, when that makes the file read naturally. This is guidance, not a hard formatting rule: public entry points, framework conventions and established local ordering may take precedence.

### Struct definitions

28. Write a struct type definition across multiple lines, one field per line, aligned naturally by `gofmt`. Never compress a struct onto one line.
29. Use field names in struct literals, especially for exported types, config types, tests, and any literal with more than one field.
30. Prefer multi-line keyed literals even when a literal is small now, because they stay stable as fields are added and make diffs easier to read.

    ```go
    freshWatch := db.File{
    	Path:   event.Name,
    	Offset: 0,
    }
    ```

### Practical defaults

31. Keep code direct and local. Favor readable control flow over abstractions that only hide one or two calls.
32. In a function with more than one return value, return zero values explicitly on error, such as `return FileWatcher{}, err`. The exception is an API whose contract requires results alongside an error: return those results, such as `io.Reader.Read` returning the bytes it read together with `io.EOF`.
33. Defer cleanup immediately after acquiring a resource.

    ```go
    fin, err := os.Open(fileWatch.Path)
    if err != nil {
    	return uniqueBanHosts, uniqueAllowHosts
    }
    defer fin.Close()
    ```

34. Declare related package-level values in a grouped `const` or `var` declaration.
35. Every package-level `var` and `const` has a semantically relevant doc comment, whether it is exported or unexported. Document each member of a grouped declaration individually.
36. Comments on `var` declarations inside a function are optional, at the author's discretion.
37. In a grouped `var` or `const` declaration, treat each leading comment and the member it documents as one unit. Separate each unit from the next with exactly one blank line. The last member may be followed directly by the closing `)`.

    ```go
    const (
    	// fileWatchKey formats a file watch key.
    	fileWatchKey KeyFormat = "file_watch.%s"

    	// hostRecordKey formats a host record key.
    	hostRecordKey KeyFormat = "hosts.%s"
    )
    ```

### Returns, types and names

38. Do not use named return values. Every return variable is defined in the function body.
39. Write `any`, not `interface{}`.
40. Prefer rich variable names, such as `databaseInterface` instead of `di` or `dbi`. Receivers follow rule 2 instead.

### Tests

41. A test file that tests internal (unexported) logic may be in the same package as the code it tests.
42. A test file that tests only exported code uses the package name of the code it tests with `_test` appended. Example: `auth.go` has `package api`, so an `auth_test.go` that tests only exported logic in `auth.go` has `package api_test`.
43. Keep integration tests apart from unit tests. For `auth.go`, unit tests go in `auth_test.go` and integration tests go in `auth_integration_test.go`.
44. An integration test file has an `*integration` build tag at the top of the file, under the license header: `//go:build integration`, `//go:build serial_integration` or `//go:build slow_integration`.
45. Exception for vertical-slice features under `server/<feature>/`: e2e tests use the `_e2e_test.go` suffix, such as `<feature>_e2e_test.go` or `sso_e2e_test.go`, while layer-level integration tests, such as persistence against a real database, keep the `*_integration_test.go` suffix. Both use the `//go:build integration` build tag.

## Not allowed

-   Reassigning a parameter to hold a cleaned, defaulted or validated value (rule 3).
-   A type-derived receiver name such as `srv` or `cfg` when `s` is usable (rule 2).
-   A struct type definition on one line (rule 28).
-   A doc comment that only restates the identifier, or no doc comment on an unexported declaration (rules 23 to 26, 35).
-   Named return values, or `interface{}` (rules 38 and 39).
-   An integration test in a plain `*_test.go` file without an `*integration` build tag, or mixed into the unit test file (rules 43 to 45).
-   Rewriting existing code the task does not touch to match this charter.
-   Reworking generated code, such as a unit test mock, to match these rules.

## Commands

Run each command from the repo root.

| Command        | What it does                                            |
| -------------- | ------------------------------------------------------- |
| `just analyze` | Runs static analysis and applies the fixes it can make. |
| `just test -g` | Runs the Go tests only.                                 |

## Steps

1. Write the code.
2. Check it against each rule under Rules.
3. Run the commands under Commands and fix what they report.
4. When information is missing, or a rule's intent is unclear, ask. Never guess.

## Check

`just analyze` covers what static analysis covers. For the rest, read the Go diff against the base branch (`git diff $(git merge-base origin/main HEAD) -- '*.go'`, which covers commits on this branch, staged and unstaged changes) and every new untracked `.go` file (`git ls-files --others --exclude-standard -- '*.go'`) against each rule under Rules before reporting done.
