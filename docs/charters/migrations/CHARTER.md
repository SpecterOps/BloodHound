---
name: migrations
description: Use when you add, change or review a database migration file, or when a task asks you to modify an existing migration.
---

# Migrations

This is how to write a database migration file, and which migration files you must never change.

## Where it applies

-   Any new database migration file in this repo.
-   Any change to an existing migration file.
-   Any pull request you review that adds or changes a migration file.

## Terms

| Term                  | Meaning                                                                                                                    |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| Migration             | A `.sql` file in `cmd/api/src/database/migration/migrations/` that changes the database schema or data.                    |
| Baseline              | The first migration, `00000000000001_init.sql`. It sets up the starting state that every later migration builds on.        |
| Merged migration      | A migration file that is already on the `main` branch.                                                                     |
| Current major release | The major version number of the release this repo is on now, for example `v9`. The next major release is `v10`, and so on. |

## Rules

1. Create every new migration with `just goose-create v<release>_<name>`. `<release>` is the current major release and `<name>` is a descriptive name in snake_case, for example `just goose-create v9_add_feature_flags`. Do not write the file by hand or rename it afterwards, except as rule 4 allows.
2. Never modify the baseline, `00000000000001_init.sql`.
3. Never modify a merged migration. Write a new migration instead.
4. You may rename a migration you created only to change its timestamp so it runs in the right order relative to other migrations, and only after the user agrees. Ask first, saying which migrations are out of order and the timestamp you propose. Keep the 14-digit timestamp form and the `_v<release>_<name>.sql` part unchanged.

## Not allowed

-   Writing a migration file by hand instead of using `just goose-create` (rule 1).
-   Renaming a migration file, unless it is to fix the run order and the user agreed (rule 4).
-   Modifying the baseline (rule 2).
-   Modifying a merged migration, for any reason (rule 3).

## Commands

Run each command from the repo root.

| Command                                                | What it does                                                                                                                                                                                                                                          |
| ------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `just goose-create v<release>_<name>`                  | Creates `cmd/api/src/database/migration/migrations/<timestamp>_v<release>_<name>.sql`, with a UTC timestamp and both goose sections (`-- +goose Up`, `-- +goose Down`), each holding a placeholder `SELECT` line. It prints the path of the new file. |
| `ls cmd/api/src/database/migration/migrations \| tail` | Lists the last entries in the migrations folder. The latest `v<release>` in the file names is the current major release in use.                                                                                                                       |
| `git log --oneline origin/main -- <file>`              | Lists the commits on origin/main that touched `<file>`. Any output means the file is merged. No output means it is not on origin/main, or the path does not exist. It reads your local copy of origin/main, so fetch first if it may be out of date.  |

## Steps

1. Use `ls cmd/api/src/database/migration/migrations | tail` to find the current major release.
2. Run `just goose-create v<release>_<name>` (rule 1), then replace the placeholder lines in the file it printed with the Up and Down SQL. If it must run in a different order than its generated timestamp gives it, ask the user before renaming it (rule 4).
3. Before you edit an existing migration file, run `git log --oneline origin/main -- <file>`. Any output means it is a merged migration (rule 3).
4. When a task asks you to change a merged migration, do not change it. Write a new migration that makes the change, and tell the user why you did not edit the merged one.
5. When information is missing, ask. Never guess.

## Check

Before you report done:

-   Every migration file you added was created by `just goose-create`, still has its generated name (or a timestamp the user agreed to under rule 4), and no longer contains the placeholder lines `SELECT 'up SQL query';` or `SELECT 'down SQL query';`.
-   Neither `git diff --no-renames --name-only $(git merge-base origin/main HEAD) -- cmd/api/src/database/migration/migrations/` (commits on this branch and uncommitted changes; `--no-renames` lists both the old and new path of a renamed file) nor `git status -- cmd/api/src/database/migration/migrations/` (uncommitted changes) lists `00000000000001_init.sql`, or a merged migration you changed. A listed file is a changed merged migration when `git log --oneline origin/main -- <file>` prints output and `git diff --quiet origin/main -- <file>` exits non-zero. The second test matters when your own new migration was merged to main in the meantime, for example by a squash merge: it then matches main and is not a change.
