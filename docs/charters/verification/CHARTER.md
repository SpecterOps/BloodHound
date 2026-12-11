---
name: verification
description: Use when you finish a change to code or tests and are about to report it done, when you are about to open a pull request, or when you review any pull request, including for signs the author skipped these steps.
---

# Verification

This is what to run before you report a change done or open a pull request, and what to look for when you review one.

## Where it applies

-   Any change to code or tests in this repo, before you report it done.
-   Any pull request you open for this repo.
-   Any pull request you review for this repo.

## Terms

| Term         | Meaning                                                                                                                                   |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------- |
| Smell        | A sign in a pull request that the author may have skipped a step. No single command proves a step was run, so a reviewer looks for these. |
| Mock         | The generated `MockDatabase` struct in `cmd/api/src/database/mocks/db.go`. `mockgen` writes it from the `Database` interface.             |
| OpenAPI YAML | The API description files under `packages/go/openapi/src`.                                                                                |
| OpenAPI JSON | The file `packages/go/openapi/doc/openapi.json`, built from the OpenAPI YAML.                                                             |
| Tracker      | The migration tracker in Notion, which shows which endpoints have moved to the `server/<feature>/` vertical-slice structure.              |

## Rules

1. Before you report done on a change to code or tests, run `just test` for the code you changed and confirm it passes. Pass the flags that match the change: `-g` for Go only, `-y` for Yarn only, `-i` to include integration tests, `-tags` to set the Go build tags (default `integration,serial_integration`).
2. Before you open a pull request, run `just prepare-for-codereview` and confirm it finishes clean. It runs `ensure-deps`, `modsync`, `generate` (code generation and the license check, which adds a missing header), `analyze` and `show`. `show` fails if files changed. It does not run tests; rule 1 covers tests.
3. Every code file has the license header from `LICENSE.header` at the top, as a code comment block. `just check-license` checks each file and adds the header where it is missing.
4. The `Database` interface in `cmd/api/src/database/db.go` must be implemented by the generated `MockDatabase` in `cmd/api/src/database/mocks/db.go`. `just generate` regenerates the mock with `go.uber.org/mock/mockgen`.
5. A change that adds an API endpoint, or changes an existing one (URL, models marshaled to JSON, query parameters), should probably come with changes to the OpenAPI YAML under `packages/go/openapi/src`. Changed OpenAPI YAML should come with matching changes to `packages/go/openapi/doc/openapi.json`. `just generate` rebuilds the OpenAPI JSON from the YAML.
6. A pull request that moves an endpoint to the `server/<feature>/` vertical-slice structure, or removes a legacy handler from `cmd/api/src`, should update the tracker. Reviewers confirm the Notion status matches the scope of the pull request.

## Not allowed

-   Opening a pull request without running `just prepare-for-codereview` (rule 2).
-   Reporting a change to code or tests done without a passing `just test` for the code you changed (rule 1).
-   A code file with no license header (rule 3).
-   A mock that does not implement the `Database` interface (rule 4).

## Commands

Run each command from the repo root.

| Command                       | What it does                                                                                                                                                 |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `just test`                   | Runs the tests, then the coverage step. Takes the flags in rule 1.                                                                                           |
| `just prepare-for-codereview` | Sets up dependencies, syncs modules, generates code, checks licenses (adding missing headers), runs the analyzers, then fails if any file changed. No tests. |
| `just check-license`          | Checks that code files have the license header and adds it where it is missing.                                                                              |
| `just generate`               | Runs code generation, including the mock, then the license check (which adds a missing header).                                                              |

## Steps

Doing the work:

1. Run `just test` for the code you changed, with the flags that fit (rule 1). Fix failures.
2. Before you open a pull request, run `just prepare-for-codereview` (rule 2).
3. When information is missing, ask. Never guess.

Reviewing a pull request:

1. Look for the smells below. Each one points to a step the author may have skipped.
    - A code file with no license header (rule 3).
    - A mock that is out of date with the `Database` interface (rule 4).
    - An endpoint that changed with no change to the OpenAPI YAML (rule 5).
    - Changed OpenAPI YAML with no matching change to `openapi.json` (rule 5).
    - A move to `server/<feature>/`, or a removed legacy handler, with no tracker update (rule 6).
2. Ask the author to run `just prepare-for-codereview` when a smell shows.
3. When information is missing, ask. Never guess.

## Check

`just test` (rule 1) and `just prepare-for-codereview` (rule 2) together run this charter's checks. On the pull request, CI re-runs code generation, the license check and the clean-tree check (`.github/workflows/code-generation-check.yml`). A failure there means `just prepare-for-codereview` was not run, or not run after the last change. Analysis runs in `.github/workflows/static-code-analysis.yml`. `just prepare-for-codereview` does not run tests; CI runs tests in the `.github/workflows/run-go-tests.yml`, `.github/workflows/run-go-unit-tests.yml` and `.github/workflows/run-ui-tests.yml` workflows.
