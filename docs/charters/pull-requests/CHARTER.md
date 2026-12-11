---
name: pull-requests
description: Use when opening or editing a pull request in this repo, or naming one. Covers the title format and the description template.
---

# Pull requests

This is how a pull request is titled and described in this repo.

## Where it applies

-   Any pull request you open or edit for this repo, including its title and description.

## Terms

| Term        | Meaning                                                                                                    |
| ----------- | ---------------------------------------------------------------------------------------------------------- |
| Type        | The conventional commit tag that starts a pull request title, such as `fix`.                               |
| Jira tag    | The Jira issue key for the work, which ends the title.                                                     |
| Template    | The file `.github/pull_request_template.md`, which gives the layout for a pull request description.        |
| Title check | The CI workflow `.github/workflows/conventional-commits.yml`, which checks the title of each pull request. |

## Rules

1. Write the title as `<type>: <Title> <Jira tag>`. A scope in parentheses after the type, and a `!` for a breaking change, are optional: `feat(data-quality): <Title> <Jira tag>` and `feat!: <Title> <Jira tag>` are valid.
2. `<type>` is one of `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, `test`.
3. Write the description by filling in this repo's `.github/pull_request_template.md`.
4. Before opening a pull request, follow the `verification` charter.

## Not allowed

-   A type outside the list in rule 2.
-   A title with no Jira tag (rule 1).
-   Ignoring the template (rule 3).

## Commands

This charter has no commands of its own. Rule 4 points to the commands to run before opening a pull request.

## Steps

1. Do the work the `verification` charter requires before opening a pull request (rule 4).
2. Write the title (rules 1 and 2).
3. Write the description from the template (rule 3).
4. When information is missing, such as the Jira tag, ask. Never guess.

## Check

The title check runs on the pull request. Confirm it passes before reporting done. The check does not look for the Jira tag, so confirm by eye that the title ends with one.
