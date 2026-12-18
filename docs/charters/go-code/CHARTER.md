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
| Member                  | A struct field, an interface method, an embedded field or embedded interface element, or one name declared in a grouped declaration.                                                                                                                                                                                                |
| Package-level           | Declared outside any function. Also called global.                                                                                                                                                                                                                                                                                  |
| Doc comment             | A `//` comment placed directly above a declaration, with no blank line between, that Go tools show as that declaration's documentation.                                                                                                                                                                                             |
| Keyed literal           | A struct literal that names each field it sets, such as `File{Path: name}`.                                                                                                                                                                                                                                                         |
| Generated code          | Code written by a tool rather than by a person or agent, such as unit test mocks.                                                                                                                                                                                                                                                   |
| Unit test               | A test kept in `<name>_test.go`, such as `auth_test.go` for `auth.go`, apart from integration tests (rule 56).                                                                                                                                                                                                                      |
| Integration test        | A test in a `<name>_integration_test.go` file, such as `auth_integration_test.go`, that has an `*integration` build tag: `integration`, `serial_integration` or `slow_integration` (rules 56 and 57). In a vertical-slice feature, layer-level tests, such as persistence against a real database, are integration tests (rule 58). |
| e2e test                | In a vertical-slice feature: a full-stack, production-routed test that exercises an endpoint end to end through the real router and middleware.                                                                                                                                                                                     |
| Vertical-slice feature  | A feature whose code, from its endpoint down to its persistence, lives in one folder: `server/<feature>/`.                                                                                                                                                                                                                          |
| snake_case              | Lowercase words joined by underscores, such as `routing_tree`. A single lowercase word, such as `auth`, is also snake_case.                                                                                                                                                                                                         |
| Platform suffix         | The end of a Go file name, before `.go` or `_test.go`, that is an operating system or architecture name Go knows, such as `_windows`, `_js`, `_arm` or `_linux_amd64`. Go builds such a file only for that platform. Go's full list is in `src/internal/syslist/syslist.go` in the Go source.                                       |
| Build tag               | A `//go:build <tag>` line at the top of a file. Go compiles the file only when that tag is set, such as with `go test -tags integration`.                                                                                                                                                                                           |

## Rules

### Formatting

1. Format with `gofmt` first. The rules below then choose the code's shape.

### Receiver names

2. Name every method receiver `s`, whatever the receiver's type. Avoid type-derived names such as `srv`, `cfg`, `db` or `wm`, or the first letter of the type, unless a local collision makes `s` unusable.

### Parameters

3. Do not reassign a function or method parameter. This covers direct assignment (`=`), compound assignment (such as `+=`), and using a parameter as the destination of an operation that replaces its value. Bind a transformed or validated value to a new local with a descriptive name: `cleanPath := filepath.Clean(path)`, not `path = filepath.Clean(path)`.
4. Mutating an object a parameter refers to is a separate API-design choice. A function that does it should make that explicit in its contract.
5. When a function or method takes a `context.Context`, name it `ctx` and make it the first parameter. A signature the code must match but cannot change, such as a function type or interface from another package, may put it elsewhere, but it is still named `ctx`.

### Vertical spacing

6. Inside functions and closures, separate logical paragraphs with a single blank line. Setup, validation, resource acquisition, side-effecting work, mutation and the final return each get their own paragraph when they are independent steps.
7. Keep validation blocks at the top of a function compact when they are a single gate into the rest of the operation.

    ```go
    if len(kindIDs) == 0 {
    	return graph.Kinds{}, true
    }

    if mappedKinds, err := kindMapper.MapKindIDs(ctx, kindIDs); err == nil {
    	return mappedKinds, true
    }

    return nil, false
    ```

8. Put a blank line between a multi-line call and the next independent operation. This includes logging, progress emission, database calls and other side-effecting calls.
9. Within loops and callbacks, give each filter, transformation, mutation and checkpoint its own paragraph when the block does more than a couple of trivial statements.
10. Do not put blank lines between statements that are one tight operation, such as creating a value and immediately returning it, assigning a field and returning the receiver, or a short `if`/`else if` chain that represents one decision.

### Error handling and scope

11. Prefer an initializer-backed `if` for an operation that can fail. Handle the error where it is raised, and keep successful values scoped to the branch that uses them.
12. Use an `else if` chain when each later step depends on the successful output of the step before. This keeps the happy path close to the failure path and keeps partly initialized variables out of wider scopes.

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

13. When an error needs a special-case branch, nest that branch at the error site, inside the `err != nil` branch.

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

14. Use plain early returns when there is no useful success value to scope, or when an initializer chain would make the code harder to follow.

### Variable grouping

15. Group related local variables aggressively in a `var ( ... )` block. This is preferred when several locals set up the state for the same operation, especially when some are initialized and others are left at their zero value. Values scoped by an initializer-backed `if` or an `else if` chain (rules 11 and 12) stay there.

    ```go
    var (
    	prefix  = []byte(recordKeyPrefix)
    	records HostRecords

    	txn  = s.db.NewTransaction(false)
    	iter = txn.NewIterator(badger.DefaultIteratorOptions)
    )
    ```

16. Inside a `var` group, use blank lines to separate conceptual clusters.
17. Prefer a single grouped declaration over several adjacent `var` statements.
18. For a short-lived value used immediately, `:=` is still appropriate, such as `line := scanner.Text()`.

### Logical spacing

Rules 19 to 23 are guidance, not hard formatting rules: prefer readability over mechanically inserting empty lines.

19. Use blank lines inside functions to separate logical phases.
20. Common phase boundaries are: setup before control flow, guard checks before work, resource acquisition before deferred cleanup and use, and mutation before the final return.
21. Within loops, use blank lines so that each filtering or transformation step stands on its own.
22. In a `select` statement, separate the cases with blank lines when each case does distinct work.
23. Avoid splitting tightly coupled statements when the second line is the immediate effect of the first.

### Documentation comments

24. Every function and method declaration, and every struct and interface definition, has a semantically relevant doc comment, whether it is exported or unexported.
25. Document every struct field and interface member individually, including embedded fields and embedded interface elements.
26. Follow Go doc form: start each comment with the declared identifier, when applicable.
27. A comment explains the declaration's purpose, meaning, behavior or contract. A comment that merely restates the identifier without adding useful information does not satisfy rules 24, 25 and 42.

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

28. Prefer ordering the functions in a file so that dependencies appear before the functions that call them, when that makes the file read naturally. This is guidance, not a hard formatting rule: public entry points, framework conventions and established local ordering may take precedence.

### Struct definitions

29. Write a struct type definition across multiple lines, one field per line, aligned naturally by `gofmt`. Never compress a struct onto one line.
30. Use field names in struct literals, especially for exported types, config types, tests, and any literal with more than one field.
31. Prefer multi-line keyed literals even when a literal is small now, because they stay stable as fields are added and make diffs easier to read.

    ```go
    freshWatch := db.File{
    	Path:   event.Name,
    	Offset: 0,
    }
    ```

### Member order

32. List the members of a struct type definition, an interface definition and a package-level grouped declaration in alphabetical order by name, ignoring case.
33. Put embedded fields and embedded interface elements first, before the other members and any groups.
34. Rule 32 does not apply where code depends on the order. Keep that order for constants whose values come from `iota`, and for struct fields that code reads by position, such as in an unkeyed literal, a row scan by position or binary encoding.
35. When the members fall into groups by meaning, such as the methods for each resource in an interface that stores several kinds of database records, keep each group together. Order the groups alphabetically by name, and the members alphabetically within each group. Start each group with a group heading: one `//` line that names the group, such as `// Job methods.`, followed by a blank line so that Go does not read it as the first member's doc comment. When a declaration has groups, every member that is not embedded belongs to one.

    ```go
    // JobStore persists clients and their jobs.
    type JobStore interface {
    	// Client methods.

    	// CreateClient stores client and returns its new ID.
    	CreateClient(ctx context.Context, client Client) (int64, error)

    	// GetClient returns the client with id, or ErrNotFound when there is none.
    	GetClient(ctx context.Context, id int64) (Client, error)

    	// Job methods.

    	// CreateJob stores job and returns its new ID.
    	CreateJob(ctx context.Context, job Job) (int64, error)

    	// ListJobs returns the jobs of the client with clientID, newest first.
    	ListJobs(ctx context.Context, clientID int64) ([]Job, error)
    }
    ```

36. In a local `var ( ... )` block, order the members of each cluster (rule 16) alphabetically where possible. A variable whose initializer uses another variable in the block comes after that variable, as `iter` follows `txn` in rule 15's example.
37. Reorder the members of an existing declaration only when the task asks for it. When you add a member to a declaration that is not in alphabetical order, keep the existing order of the other members.

### Practical defaults

38. Keep code direct and local. Favor readable control flow over abstractions that only hide one or two calls.
39. In a function with more than one return value, return zero values explicitly on error, such as `return FileWatcher{}, err`. The exception is an API whose contract requires results alongside an error: return those results, such as `io.Reader.Read` returning the bytes it read together with `io.EOF`.
40. Defer cleanup immediately after acquiring a resource.

    ```go
    fin, err := os.Open(fileWatch.Path)
    if err != nil {
    	return uniqueBanHosts, uniqueAllowHosts
    }
    defer fin.Close()
    ```

41. Declare related package-level values in a grouped `const` or `var` declaration.
42. Every package-level `var` and `const` has a semantically relevant doc comment, whether it is exported or unexported. Document each member of a grouped declaration individually.
43. Comments on `var` declarations inside a function are optional, at the author's discretion.
44. In a grouped `var` or `const` declaration, treat each leading comment and the member it documents as one unit. Separate each unit from the next with exactly one blank line, or with a group heading (rule 35) that has one blank line on each side. The last member may be followed directly by the closing `)`.

    ```go
    const (
    	// fileWatchKey formats a file watch key.
    	fileWatchKey KeyFormat = "file_watch.%s"

    	// hostRecordKey formats a host record key.
    	hostRecordKey KeyFormat = "hosts.%s"
    )
    ```

45. Avoid changing another package's package-level state. That covers assigning a variable (`pkg.Var = x`), changing its contents (`pkg.Defaults[key] = x`), and calling a setter function that updates an unexported package-level variable (`pkg.SetDefault(x)`). Pass the value in instead: as a parameter, a constructor argument or a struct field. Likewise, avoid exporting a package-level variable, or a setter for one, that other packages are expected to change. Exceptions:

    -   A `main` package may set a hook a library provides for that purpose, such as `flag.Usage`.
    -   Any package, tests included, may configure logging, such as with `slog.SetDefault`, `log.SetOutput` or `bhlog.ConfigureDefaultJSON`.
    -   Tests should avoid it too. A test may change another package's package-level state only when it cannot set up its case any other way without changing production code just for the test. It must then restore the original value with `t.Cleanup` and not call `t.Parallel`.

### Abstractions

46. Add an abstraction only for a need the code has now, not one it might have later. An abstraction here is an interface, a type parameter, a wrapper type or a layer of helper functions. Start with concrete code: adding an abstraction later is easier than removing one. In a vertical-slice feature, the interface each layer defines for the layer it calls is part of the feature's architecture and meets this need.
47. Avoid a type parameter when only one type uses the code in practice.

### Returns, types and names

48. Do not use named return values. Every return variable is defined in the function body.
49. Write `any`, not `interface{}`.
50. Prefer names that are clear, so the reader knows what a name refers to, and precise, so the reader knows what it does not refer to. Do not abbreviate to save letters: `database`, not `di` or `dbi`. Omit words that add nothing:

    -   Words the type already says: `name`, not `nameString`, and `holidays`, not `holidayDateList`. Keep a type word only when two forms of the same value are in scope, such as `limitRaw` and `limit`.
    -   Details that nothing in scope needs to be told apart from: `boss`, not `finalBattleMostDangerousBossMonster`, when there is only one boss.
    -   Words the package, receiver type or function already says: `widget.New`, not `widget.NewWidget`, and `func (s *Project) Name()`, not `ProjectName()`.
    -   Words that could apply to any name, such as `data`, `state`, `amount`, `number`, `value`, `manager`, `engine`, `object`, `entity`, `instance`, `helper`, `util`, `broker`, `metadata`, `process`, `handle` or `context`.

    A name that is too long is still better than one that is too short. Receivers follow rule 2, and a `context.Context` parameter is named `ctx` (rule 5).

51. Prefer naming a map `<values>By<key>`: the plural of what the map holds, then `By`, then what each key is. The value part is plural whether each key holds one value or a slice: `usersByName` for a `map[string][]User`, and `usersByID` for a `map[string]User`. This covers local variables, parameters, struct fields and package-level values whose type is written as `map[K]V`. It does not cover values of a named map type, such as `http.Header` or `url.Values`. Sets, such as `map[string]struct{}` or `map[string]bool`, are exempt and follow rule 50.
52. Prefer a plural name for a slice or array, such as `users` for a `[]User`. This covers local variables, parameters, struct fields and package-level values whose type is written as `[]T` or `[N]T`. A name for the value's role as a whole, such as `result`, may stay singular. Byte and rune slices, such as `content` for a `[]byte`, are exempt.
53. Name a Go file in snake_case, such as `routing_tree.go` and `routing_tree_test.go`. Do not end a file name in a platform suffix unless the file should build only for that platform.

### Tests

54. A test file that tests internal (unexported) logic may be in the same package as the code it tests.
55. A test file that tests only exported code uses the package name of the code it tests with `_test` appended. Example: `auth.go` has `package api`, so an `auth_test.go` that tests only exported logic in `auth.go` has `package api_test`.
56. Keep integration tests apart from unit tests. For `auth.go`, unit tests go in `auth_test.go` and integration tests go in `auth_integration_test.go`.
57. An integration test file has an `*integration` build tag at the top of the file, under the license header: `//go:build integration`, `//go:build serial_integration` or `//go:build slow_integration`.
58. Exception for vertical-slice features under `server/<feature>/`: e2e tests use the `_e2e_test.go` suffix, such as `<feature>_e2e_test.go` or `sso_e2e_test.go`, while layer-level integration tests, such as persistence against a real database, keep the `*_integration_test.go` suffix. Both use the `//go:build integration` build tag.

## Not allowed

-   Reassigning a parameter to hold a cleaned, defaulted or validated value (rule 3).
-   A `context.Context` parameter that is not named `ctx`, or that is not first when the code controls the signature (rule 5).
-   A type-derived receiver name such as `srv` or `cfg` when `s` is usable (rule 2).
-   A struct type definition on one line (rule 29).
-   A doc comment that only restates the identifier, or no doc comment on an unexported declaration (rules 24 to 27, 42).
-   Reordering `iota` constants, or struct fields that code reads by position, into alphabetical order (rule 34).
-   Reordering an existing declaration's members when the task did not ask for it (rule 37).
-   A test that changes another package's package-level state, other than logging, without restoring it with `t.Cleanup`, or while calling `t.Parallel` (rule 45).
-   Named return values, or `interface{}` (rules 48 and 49).
-   A Go file name that is not snake_case, such as `routingTree.go`, `routing-tree.go` or `routingtree.go` (rule 53).
-   A Go file name that ends in a platform suffix when the file should build on every platform (rule 53).
-   An integration test in a plain `*_test.go` file without an `*integration` build tag, or mixed into the unit test file (rules 56 to 58).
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
