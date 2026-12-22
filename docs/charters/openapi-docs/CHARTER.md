---
name: openapi-docs
description: Use when you add, change or review an API operation's OpenAPI summary, add or rename an endpoint, or change the verb list for summaries. Covers the summary rules and the audit actions snapshot.
---

# OpenAPI docs

This is how to write an API operation's OpenAPI summary. Each summary, with its spaces removed, becomes the action recorded for that operation in audit events, and customers filter audit events on it, so summaries follow fixed rules and a renamed one is a deliberate change.

## Where it applies

-   Any new operation in the OpenAPI YAML.
-   Any change to an existing operation's `summary`, method or route.
-   Any change to the verb list.
-   Any pull request you review that does one of these.

## Terms

| Term          | Meaning                                                                                                                                                                         |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| OpenAPI YAML  | The API description files under `packages/go/openapi/src`. Operations are in `packages/go/openapi/src/paths`.                                                                   |
| OpenAPI JSON  | The file `packages/go/openapi/doc/openapi.json`, built from the OpenAPI YAML by `just gen-spec`. The server embeds it.                                                          |
| Summary       | An operation's `summary` field, such as `Update SSO Provider`.                                                                                                                  |
| Action        | The summary with its spaces removed, such as `UpdateSSOProvider`. It is recorded on each audit event, as described in BHADR-0056.                                               |
| Verb list     | The `SummaryVerbs` map in `packages/go/openapi/actions.go`. It is the only source for which verbs are allowed and for each verb's category: read, write or action.              |
| Snapshot      | The file `packages/go/openapi/audit_actions.snapshot.json`, which lists the action of every documented operation, keyed by method and route.                                    |
| Summary check | The tests in `packages/go/openapi/actions_test.go`. They check every summary against the rules below and compare every action to the snapshot. They run with the Go unit tests. |

## Rules

1. Start every summary with a verb from the verb list. At the time of writing, the list is:
    - read: Get, List, Search, Download, Export, Preview
    - write: Create, Update, Delete, Upload, Import
    - action: Start, End, Cancel, Run, Test, Rotate, Retry, Share, Accept, Login, Logout, Enroll, Unenroll, Activate, Expire, Revoke, Certify, Regenerate, Enqueue, Claim, Renew, Ingest, Complete, Toggle, Report
2. A `GET` operation starts with a read verb. A `DELETE` operation never starts with a read verb. Other methods may use any verb, since some reads are sent as `POST`.
3. Write the summary in Title Case: every word starts with a capital letter or a digit, such as `Get Domain Entity Users`. Keep acronyms as they are written, such as `SSO` or `MFA`.
4. Use only letters, digits and single spaces. No punctuation, such as `/`, `-`, `.`, `'` or parentheses.
5. Do not use the articles "a", "an" or "the".
6. Use 8 words or fewer.
7. Every action is unique across the OpenAPI JSON. Two operations whose summaries differ only in spacing collide.
8. Changing an existing summary, method or route changes an action that customers may filter on. Update the snapshot in the same pull request, and add a changelog entry that gives the old and new action.
9. To add a verb, add it to `SummaryVerbs` with its category, and update the list in rule 1 in the same pull request. Prefer an existing verb when one fits.

## Not allowed

-   A summary that starts with a verb that is not in the verb list (rule 1).
-   A third-person or synonym verb, such as `Gets`, `Returns`, `Retrieves` or `Notifies` (rule 1).
-   A sentence-style summary, such as `Get the user's sessions.` (rules 3 to 5).
-   Updating the snapshot to make the summary check pass without mentioning the changed actions in the pull request description and the changelog (rule 8).
-   Editing `openapi.json` by hand instead of running `just gen-spec`.

## Commands

Run each command from the repo root.

| Command                                                               | What it does                                                                                                   |
| --------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| `just gen-spec`                                                       | Rebuilds the OpenAPI JSON from the OpenAPI YAML.                                                               |
| `go test ./packages/go/openapi`                                       | Runs the summary check. Each failure names the operation, the rule it breaks or the action that changed.       |
| `go test ./packages/go/openapi -run TestAuditActionsSnapshot -update` | Rewrites the snapshot from the current OpenAPI JSON. Use it only for an intended change to an action (rule 8). |

## Steps

1. Write or change the summary in the OpenAPI YAML, following rules 1 to 7.
2. Run `just gen-spec`.
3. Run `go test ./packages/go/openapi` and fix each failure it reports.
4. If the summary check reports changed or new actions and they are intended, run the update command, then commit the snapshot with the YAML and JSON. For a changed action, add a changelog entry and list the change in the pull request description (rule 8).
5. When information is missing, or no verb in the list fits, ask. Never guess.

## Check

Before you report done:

-   `go test ./packages/go/openapi` passes.
-   `git status -- packages/go/openapi` shows the OpenAPI YAML, `openapi.json` and the snapshot changed together, or not at all.
-   Every line that changed in the snapshot is a new operation or is listed in the pull request description and the changelog.
