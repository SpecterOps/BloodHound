---
name: go-testing
description: Use when writing, updating, diagnosing or reviewing Go tests in this repo, including HTTP API contract tests, integration tests and vertical-slice e2e tests. Covers what to test, where tests live, how they are laid out, and how to run them.
---

# Go testing

This is how Go tests are written, laid out and run in this repo. Tests are documentation: a test's name, inputs and assertions tell a reader what the code promises.

## Where it applies

-   Go tests that a task writes, changes or diagnoses, and Go tests you review in a pull request.
-   Unit tests, HTTP contract tests, integration tests, and e2e tests in vertical-slice features.
-   The `go-code` charter also applies to test code, for Go style and doc comments.
-   Not tests in other languages, such as the UI's Yarn tests.
-   Not generated code, such as mocks.
-   Existing tests the task does not touch are not rewritten to match this charter.

## Terms

| Term                   | Meaning                                                                                                                                                                                                                                                                           |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Unit test              | A test that needs no real database or other outside service, kept apart from integration tests (rule 7).                                                                                                                                                                          |
| Integration test       | A test that needs a real database or other outside service. It is in a `<name>_integration_test.go` file with an `*integration` build tag: `integration` or `slow_integration` (rules 7 to 9). Some existing files have the deprecated `serial_integration` tag instead (rule 8). |
| e2e test               | In a vertical-slice feature: a full-stack, production-routed test that exercises an endpoint end to end through the real router and middleware.                                                                                                                                   |
| Vertical-slice feature | A feature whose code, from its endpoint down to its persistence, lives in one folder: `server/<feature>/`.                                                                                                                                                                        |
| Layer                  | One of a vertical-slice feature's packages under `server/<feature>/internal/`: `appdb` (persistence), `services` (domain logic), `handlers` (HTTP) and `routes` (route registration).                                                                                             |
| Port                   | An interface a layer declares for what it needs from the layer it calls. The called layer implements it, and tests replace it with a mock.                                                                                                                                        |
| Legacy handler         | An endpoint's handler outside `server/<feature>/`, from before the endpoint moved into a vertical-slice feature.                                                                                                                                                                  |
| Build tag              | A `//go:build <tag>` line at the top of a file. Go compiles the file only when that tag is set, such as with `go test -tags integration`.                                                                                                                                         |
| External test package  | The package `<name>_test`, for a test file that tests only exported code of package `<name>`.                                                                                                                                                                                     |
| White-box test         | A test in the same package as the code it tests, so it can reach unexported identifiers.                                                                                                                                                                                          |
| Production seam        | An interface, hook, variable or parameter in non-test code that exists only so a test can replace or observe something.                                                                                                                                                           |
| HTTP contract test     | A test of what an endpoint promises its clients: request validation, status codes, error mapping and response shape.                                                                                                                                                              |
| Regression test        | A test that fails without a bug fix and passes with it.                                                                                                                                                                                                                           |
| Subject                | The function or method under test.                                                                                                                                                                                                                                                |
| Setup                  | Everything a test does before it calls the subject: building fixtures, dependencies and mocks, and checking that they are ready.                                                                                                                                                  |
| Outcome                | What the subject does when called: its return values, its error and its effects, such as stored data or calls to mocks.                                                                                                                                                           |
| Table-driven test      | A test that lists its cases in one slice and runs each one with `t.Run` in one loop.                                                                                                                                                                                              |
| Runner                 | The loop body of a table-driven test. It builds dependencies, applies the case's setup, calls the subject and asserts the result.                                                                                                                                                 |
| `setupMock`            | A field of a table case: a function that sets that case's mock expectations.                                                                                                                                                                                                      |
| Mock                   | A generated test double in a `mocks` folder. mockery (configured in `.mockery.yml`) or mockgen (`go.uber.org/mock`) writes it; the package's `//go:generate` line shows which.                                                                                                    |
| Test-bound constructor | A mock constructor that takes the test's `t` and checks the mock's expectations when the test ends: `mocks.NewMock<Name>(t)` for a mockery mock, or `gomock.NewController(t)` for mockgen mocks.                                                                                  |
| Typed expectation      | An expectation set through the mock's `EXPECT()` method, whose arguments and return values are checked by the compiler.                                                                                                                                                           |
| Test database          | The databases that `docker-compose.testing.yml` starts. Integration tests find them through the JSON config file whose path is in the `INTEGRATION_CONFIG_PATH` environment variable. Some integration helpers wipe the database they connect to.                                 |
| Isolated fixture       | Test data a test creates for itself, in a database or state no other test uses. In `server/`, `servertest.NewDatabase(t)` from `server/internal/servertest` creates a new, migrated database for each test.                                                                       |
| Background work        | Code that runs outside a request: daemons, workers, job queues, periodic loops and one-shot startup tasks.                                                                                                                                                                        |
| Terminal outcome       | How an operation the code retries ends once retrying stops: it succeeds, or it fails after the last attempt.                                                                                                                                                                      |
| Gate                   | A setting that turns behavior on or off, such as a feature flag.                                                                                                                                                                                                                  |

## Rules

### What to test

1. Test what the code promises its callers. Take it from the callers, the documented contract (doc comments, ADRs, design docs, the OpenAPI YAML) and the implementation. Cover missing behavior and edge cases before adding tests only to raise coverage.
2. For a bug fix, prefer a regression test.
3. Test each behavior in the layer that owns it (rules 36 to 42 for vertical-slice features). An e2e test does not replace a test in the owning layer.
4. Test unexported code directly only when tests of exported behavior cannot adequately assert its meaningful branches or invariants. Do not export an identifier or add a production seam only for a test.
5. Add or change tests only for the behavior the task covers. When a task deletes tests on purpose, keep them deleted.
6. Write each case so that its name, inputs and assertions show the behavior it locks down. Use a comment only to say why a case, input or constraint matters, never to repeat what the code says.

### Files and packages

7. Keep integration tests apart from unit tests. For `auth.go`, unit tests go in `auth_test.go` and integration tests go in `auth_integration_test.go`.
8. An integration test file has an `*integration` build tag at the top of the file. A new integration test file uses `//go:build integration`, or `//go:build slow_integration` when it is slow or resource-intensive. `//go:build serial_integration` is deprecated: some existing files still have it, but never add it to a new file or to an existing test file. New tests may go in an existing file that has it.
9. Exception for vertical-slice features under `server/<feature>/`: e2e tests use the `_e2e_test.go` suffix, such as `<feature>_e2e_test.go` or `sso_e2e_test.go`, while layer-level integration tests, such as persistence against a real database, keep the `*_integration_test.go` suffix. Both use the `//go:build integration` build tag.
10. A test file that tests only exported code uses the external test package, also under `internal/`. Example: `auth.go` has `package api`, so an `auth_test.go` that tests only exported logic in `auth.go` has `package api_test`.
11. A white-box unit test goes in `<name>_internal_test.go` for `<name>.go`, such as `auth_internal_test.go` for `auth.go`, in the same package as `<name>.go`.
12. A fixture that only one test file uses stays in that file. A shared test helper file holds only helpers that the tests of more than one source file use.
13. Do not give an import a camelCase alias, such as `authMocks`. Use the package's own name. When two imports have the same name, alias one in lower case, such as `authmocks`.

### Layout and naming

14. Where practical, declare test functions in the same order as the functions they cover.
15. In a table, put the success cases first.
16. Name each subtest in the form `<Outcome>: <behavior>`, where `<Outcome>` is `Success` or `Error`, such as `Success: returns an empty list` or `Error: rejects an invalid cursor`.

### Table-driven tests

17. Group cases by the operation they exercise and the assertions they share, not by test name or fixture. If cases make the same call and check the same result fields or effects, use one table. Different inputs, expected values, fixtures, or mock expectations are row data, not reasons to create another runner.
18. Put each case's inputs, expected values and expected error in the table, so that the runner asserts every case the same way. For the occasional case that needs an extra check, give the case its own assertion function.
19. Keep separate tests when the sequence of operations, checkpoints, or test boundary differs. One extra assertion does not require splitting a case out. If combining cases would make the runner branch on a mode or delegate nearly all assertions to callbacks, split them.
20. Set a case's mock expectations in its `setupMock` function. The runner only builds dependencies, calls `setupMock`, calls the subject and asserts the result.
21. Reuse fixtures across cases, but keep what varies between cases visible in each case.

### Assertions

22. Write every assertion with testify: `github.com/stretchr/testify/require` or `github.com/stretchr/testify/assert`. Do not use another assertion package, or check a value with `if` and report it with `t.Error`, `t.Errorf`, `t.Fatal` or `t.Fatalf`.
23. Use `require` for setup. When setup fails, the test stops at once, because nothing after it can run correctly.
24. Use `assert` for the outcome, and only for the outcome. Every outcome check then runs and reports, so one run shows every way the result is wrong.

### Mocks

25. Reuse the package's existing mocks. Generate a missing mock with the tool the package already uses, and run `just generate`.
26. Never edit a generated mock by hand.
27. Create each mock through its test-bound constructor, so its expectations are checked when the test ends.
28. Prefer typed expectations. Set an explicit call count, such as `.Once()` or `.Times(n)`, when the number of calls matters.

### Parallel tests

29. Call `t.Parallel()` in unit tests and their subtests when their fixtures, mocks and dependencies are isolated.
30. Do not call `t.Parallel()` in a test, or its subtests, that changes package-level variables or the process environment.
31. Do not call `t.Parallel()` in integration tests, e2e tests, or their subtests.

### Integration tests

32. Run integration tests only against the test database. Before you run them, confirm that the config file at `INTEGRATION_CONFIG_PATH` points at the databases `docker-compose.testing.yml` starts, not at a development database.
33. Each integration test uses isolated fixtures, and does not depend on data another test leaves behind.
34. Seed integration fixtures through the code's own write path, such as the appdb or service function that creates the data, when one exists. Use direct SQL only when none does.

### HTTP contract tests

35. Test an endpoint's HTTP contract through the router, in process, with `net/http/httptest`. Test logic that does not depend on routing with direct calls.

### Vertical-slice features

36. Before a legacy handler is removed, the endpoint that replaces it in a vertical-slice feature has unit tests in each layer and an e2e test.
37. appdb: unit tests use pgxmock created with `pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual)`, which matches the exact SQL after collapsing whitespace. Assert the SQL, the bound arguments, row mapping and how driver errors are translated. Use `pgxmock.AnyArg()` only for values that are nondeterministic on purpose, such as generated UUIDs, credentials and timestamps. Assert every deterministic value exactly.
38. appdb: use integration tests against a real, migrated PostgreSQL for what a mock cannot prove: constraints, atomicity, rollback, concurrency and generated values.
39. services: mock the service's ports. Assert validation, orchestration and state transitions. When the service owns retries, backoff or terminal outcomes, test them here.
40. handlers: use generated service mocks and `httptest`. Assert request validation, status codes and error mapping, response shape, and that auth and query context reach the service. When the endpoint handles sensitive fields, assert they are left out of the response.
41. routes: test the registration risks that matter: permissions, middleware attachment, gates, and collisions between a static path and a path with a parameter, such as `/jobs/latest` and `/jobs/{id}`. Stub middleware factories in route unit tests. Test middleware behavior in its own tests, and with an integration test when how the real pieces combine matters.
42. e2e tests at the feature's root (`server/<feature>/`) verify a public workflow across layers, including what it stores when that is observable.

### Background work

43. Wait for background work through the code's own completion or stop mechanism, with a bounded timeout that fails the test. Do not wait with `time.Sleep`, and do not add coordination the test does not need to observe the behavior.

### Reporting

44. In the done report, give each command you ran and its result. Report blockers in the environment or dependencies apart from test failures. Never say a test passed unless you ran it and it passed.

## Not allowed

-   Exporting an identifier, or adding a production seam, only for a test (rule 4).
-   An integration test in a plain `*_test.go` file without an `*integration` build tag, or mixed into the unit test file (rules 7 to 9).
-   Adding the deprecated `serial_integration` build tag to any file (rule 8).
-   A camelCase import alias (rule 13).
-   Modes in a table, or a runner that branches on the case name (rule 19).
-   An assertion written without testify's `require` or `assert` (rule 22).
-   `require` for the outcome, or `assert` for setup (rules 23 and 24).
-   Editing a generated mock by hand (rule 26).
-   `t.Parallel()` in an integration or e2e test, or in a test that changes package-level variables or the process environment (rules 30 and 31).
-   Running integration tests against any database other than the test database (rule 32).
-   An e2e test in place of tests in the owning layer (rule 3).
-   `time.Sleep` to wait for background work (rule 43).
-   Saying a test passed when it did not run (rule 44).
-   Rewriting existing tests the task does not touch.

## Commands

Run `just` and `docker compose` commands from the repo root. Run `go test` from the folder that holds the package's `go.mod`.

| Command                                                                                 | What it does                                                                                                                                                         |
| --------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `go test ./<package path> -run '^<TestName>$' -count=1`                                 | Runs one unit test, without cached results. `-run` takes a regular expression.                                                                                       |
| `go test ./<package path> -count=1`                                                     | Runs every unit test in the package. Add `-race` to run them with the race detector.                                                                                 |
| `docker compose -f docker-compose.testing.yml up -d`                                    | Starts the test databases.                                                                                                                                           |
| `INTEGRATION_CONFIG_PATH=<absolute path> go test -tags <tag> ./<package path> -count=1` | Runs the package's unit tests and its integration tests with build tag `<tag>`. Add `-run` to narrow it.                                                             |
| `just test -g`                                                                          | Runs every Go unit test, then the coverage step.                                                                                                                     |
| `just test -g -i`                                                                       | Adds integration tests with build tags `integration,serial_integration`. When `INTEGRATION_CONFIG_PATH` is unset, it uses `local-harnesses/integration.config.json`. |
| `just test -g -i -tags integration,serial_integration,slow_integration`                 | Adds the `slow_integration` tests, which the default tags leave out.                                                                                                 |
| `just generate`                                                                         | Runs code generation, including mocks.                                                                                                                               |

## Steps

Doing the work:

1. Read the code under test, its callers, its documented contract and the nearby tests. Find the behavior to lock down (rule 1). For a bug fix, write the regression test first and see it fail (rule 2).
2. Choose the layer, file and package for each test (rules 3 and 7 to 12, and rules 36 to 42 in a vertical-slice feature).
3. Write or extend the tests (rules 13 to 31 and 33 to 35, and rule 43 for background work).
4. For integration tests, start the test database and confirm the config points at it (rule 32).
5. Report each command and its result (rule 44).
6. When information is missing, or a rule's intent is unclear, ask. Never guess.

Reviewing a pull request:

1. Read the test changes against each rule under Rules.
2. Ask the author to fix each rule a change breaks, naming the rule.
3. When information is missing, ask. Never guess.

## Check

Before you report done:

-   The tests you changed pass with the narrowest command, and `just test -g -i` passes. Add `-tags integration,serial_integration,slow_integration` when you changed a `slow_integration` file. When the change involves concurrency, also run the changed packages with `go test -race`, if the environment supports it.
-   Read the test diff against the base branch (`git diff $(git merge-base origin/main HEAD) -- '*_test.go'`, which covers commits on this branch, staged and unstaged changes) and every new untracked test file (`git ls-files --others --exclude-standard -- '*_test.go'`) against each rule under Rules.

On a pull request, CI runs unit tests in `.github/workflows/run-go-unit-tests.yml` and unit and integration tests in `.github/workflows/run-go-tests.yml`. `slow_integration` tests run in `.github/workflows/run-slow-go-tests.yml`, which runs on pushes to `main` and on release tags, not on the pull request.
