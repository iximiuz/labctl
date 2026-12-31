# Reviewing a challenge

This file extends the steps of `SKILL.md` for challenges.

## Source

Read `index.md`, every solution file (`solution*.md`, `.solution*.sh`), and every startup file under `__static__/` (and the folders that `labctl` archives into them).
Also read the `challenge-authoring` and `challenge-format-docs` rules.

## Learning value

Read the title, the description, the scenario, the task section, and the hints.
Each of the following is a **blocker**:

- **The framing promises a skill that the task never exercises.** A "Troubleshoot ...", "Debug ...", or "Find out why ..." challenge whose scenario already names the cause, or whose task section spells out the fix (the resource kind, type, field, and values to set). The test: can a learner pass by following the text literally, without doing the diagnosis or making the decision the title promises? If yes, it is a blocker.
- **The problem statement is a recipe.** A numbered list that restates a docs page ("create X with these properties, add field Y, apply it") leaves the learner nothing to figure out. Constraints the checks need (a resource name, a namespace, a port) are fine to give. The approach (which mechanism, which command, which field) belongs to the learner and the hints.
- **The scenario is implausible or inconsistent.** The story should be a situation that happens in real work, and its details should hold on the live playground (cross-check them in the live test).
- **The hints or the text give the solution away.** A hint may name a command and its flags, but the exact copy/pastable command that solves the task is a no-go.

In the report, quote the sentences that give the solution away, name the gap between what the title promises and what the task asks, and propose a reworked plot: what the learner sees, what they must find out, and how the checks should change to accept it.

## Writing and authoring rules

Go through the `challenge-authoring` rules: the title and name conventions, the description, the task conventions, user input tasks, hints, completion and welcome messages, solution files, and the prose style.

Flag **narrative/diagnostic mismatches**: the symptom the text tells the learner to look for differs from what actually happens.
For example, a "the pod is OOMKilled, run `kubectl describe pod`" story when the pod is in fact *rejected at admission* and never exists to describe.
The fix the challenge teaches may still be correct while the explanation misleads the learner.

Check the frontmatter `description:` against the Description rules.
Flag a description that gives the learner more than one command: two or more sentences that start with an imperative verb, or a second command joined to the first with a colon or "and".
Also flag a description that names no problem, or one that runs longer than two sentences.
Quote it and propose a rewrite that outlines the problem first and ends with a single call to action.

## Live test

1. **Start a fresh attempt** as a free-tier learner would see it:

   ```sh
   labctl challenge start <name> --as-free-tier-user --safety-disclaimer-consent --no-open --no-ssh --skip-wait-init
   ```

   The command prints the play ID. Wait for the init tasks:

   ```sh
   labctl playground tasks <play-id> --kind init --wait --fail-fast --timeout 5m -o yaml
   ```

2. **Check the initial state.** Confirm with `labctl ssh <play-id> [--machine <machine>] -- <diagnostic>` that the playground matches the scenario (the broken service is broken, the files and processes the text mentions exist, and so on).
   Run `labctl playground tasks <play-id> -o yaml`: a verification task that is already `completed` before the learner did anything is a blocker.

3. **Solve it with the author's solution.** Apply `.solution*.sh` if there is one:

   ```sh
   { echo 'set -exuo pipefail'; cat <folder>/.solution.sh; } | labctl ssh <play-id> -- bash -s
   ```

   Otherwise, follow `solution*.md` step by step with `labctl ssh`.
   For multi-machine challenges, run each part on its machine (`--machine <machine>`).
   Then wait for all tasks:

   ```sh
   labctl playground tasks <play-id> --wait --fail-fast --timeout 10m -o yaml
   ```

   A verification task that the advertised solution can't pass is a blocker. So is a solution step that doesn't work as written.

4. **Check for flakiness.** Stop the attempt (`labctl challenge stop <name>`), start a fresh one, and solve it again. Both runs must pass.

5. **Clean up** with `labctl challenge stop <name>` (see the `labs-debug-challenge` skill if the playground lingers).

In the summary, cover the init tasks, the initial state, and both solution runs.
