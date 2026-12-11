---
name: typescript-code
description: Use when writing or reviewing TypeScript code in this repo. Covers how functions treat their inputs and where side effects live.
---

# TypeScript code

This is the TypeScript style for this repo: prefer pure functions.

## Where it applies

-   TypeScript code that a task writes or changes, whether you are writing it or reviewing it.

## Terms

| Term                 | Meaning                                                                                                                     |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| Pure function        | A function whose result depends only on its arguments and that does not mutate its arguments or state its caller owns.      |
| Out parameter        | An array or object passed in for a function to fill, instead of the function returning the result.                          |
| Side effect          | Work a function does besides returning a value: throwing, logging or I/O.                                                   |
| Entry-point function | The top-level function where a unit of work starts, such as a command's main function. It is the one that runs the helpers. |

## Rules

1. Prefer pure functions. A function's result should depend only on its arguments, and it should not mutate its arguments or other state owned by its caller.
2. Do not pass in an array or object for a function to fill (an out parameter). Return the result and let the caller combine it. Write `problems.push(...checkKeys(raw, ['cards', 'docs'], 'config'))`, not `checkKeys(raw, ['cards', 'docs'], 'config', problems)`.
3. Mutating a local variable inside a function is fine, as long as the mutation is not visible to the caller until the value is returned.
4. Keep side effects (throwing, logging, I/O) in the top-level or entry-point function rather than spreading them across helpers.

## Not allowed

-   An out parameter: passing in an array or object for a function to fill (rule 2).
-   Side effects spread across helper functions (rule 4).

## Commands

Run each command from the repo root.

| Command        | What it does                                            |
| -------------- | ------------------------------------------------------- |
| `just analyze` | Runs static analysis and applies the fixes it can make. |
| `just test -y` | Runs the Yarn tests only.                               |

## Steps

1. Write the code.
2. Check it against each rule under Rules.
3. Run the commands under Commands and fix what they report.
4. When information is missing, or a rule's intent is unclear, ask. Never guess.

## Check

Read the TypeScript diff against each rule under Rules before reporting done.
