# Reviewing a Shell Gym

This file extends the steps of `SKILL.md` for Shell Gyms.

## Source

Read `index.md`, `path/path.yaml`, every `module.md` and `unit.md` (with their `init:`, `check:`, `hint:`, and `solve:` scripts), and the startup files under `__static__/` other than the `path.tar.gz` archive that `labctl` builds.
Also read the `shell-gym-authoring` and `shell-gym-format-docs` rules, and the shellgym tool's own authoring guide - especially its "Reliable checks" and "Authoring guidelines" sections: https://github.com/iximiuz/shellgym/blob/main/skills/authoring.md (or `shellgym skills authoring`).

The `init:` scripts of the units run as root, like the playground's init tasks, so the security step covers them too.

## Learning value

A Shell Gym trains command-line skills through many short, repeated reps.
A path that works technically but builds no skill is **not** ready for publication.
Read the front page, the modules, and the units from the student's seat.
Each of the following is a **blocker**:

- **The path has no focus.** It should train one coherent skill area. A tour of unrelated commands builds none of them.
- **Too little repetition.** A single rep forms no skill. Every command the path teaches should come up in many reps across the path.
- **Repetition without variation.** Five identical reps in a row, or units with no `vars:` or scenarios, so that a second session is a copy of the first. The command should keep coming up on its own in small realistic scenarios, each hitting the same skill from a different angle.
- **The units are not quick, one-action reps.** One skill per unit, and most units should complete in under a minute. A multi-step exercise that takes minutes belongs in a challenge.
- **The always-visible text gives the solution away.** The unit body, `::tip`, `::note`, `::warn`, and the `#active` and `#completed` slots of `::task` must never contain the exact command. Collapsed `::hint` boxes may point at it or hold the full solution, for example in a last "Solution" hint. The student opens them only when stuck, and typing the answer after looking it up is still practice. Don't flag solution hints.

In the report, name the units involved and propose the change: which reps to add or merge, how to vary them, and which skill area to focus on.

## Checks

Review every unit's checks against both failure modes (see "Reliable checks" in the shellgym guide). Each confirmed case is a **blocker**:

- **False positives** - a check completes on something that isn't the rep: a command typed earlier or elsewhere, state left over from a previous session or unit, a wrapper process whose argv mentions the command, the check's own text (`pgrep -f` and `wait_proc*` patterns without the bracket trick or `^...$` anchors).
- **False negatives** - a check never completes although the rep was done: an over-exact regex, a fast command that was missed, a builtin that never `exec`s, a check killed by its own `--timeout`.
- **Negative checks without a baseline** - a task verifying that something *disappears* must first confirm that it existed, or it completes before the scene exists.

## Writing and authoring rules

Flag the authoring issues, even when the tooling tolerates them:

- the module and unit folders aren't `NNN.name` with lowercase letters, digits, and dashes only;
- a unit has no `solve:` script, or its `needs:` chain is broken;
- the startup file's `path` and `shellgym.path` in `index.md` differ, or `__static__/path.tar.gz` is hand-made instead of built by `labctl`;
- scenes in the wrong place for their lifetime (`/tmp/gym` for standalone units, the student's home for state that later units build on);
- files created by root in `init:` but not `chown`ed to `$GYM_USER`, or student-owned processes started without `systemd-run --uid=$GYM_USER`;
- distro-specific commands in units without `labels:`, or random tokens generated with `openssl` (it isn't installed everywhere).

Then go through the `shell-gym-authoring` rules: the "Shell Gym" naming, the short factual front page, terse imperative unit texts, sentences that start with a code token, the word "rep" in student-facing text, and completion messages longer than one short sentence.

## Live test

1. **Start a fresh session** as a free-tier student would see it:

   ```sh
   labctl shell-gym start <name> --as-free-tier-user --safety-disclaimer-consent --no-open --no-ssh --skip-wait-init
   ```

   The command prints the play ID. Wait for the playground's init tasks:

   ```sh
   labctl playground tasks <play-id> --kind init --wait --fail-fast --timeout 5m -o yaml
   ```

2. **Find the path to test.** The learning path is extracted to `shellgym.path` from `index.md` (`/opt/shellgym/path` by default).
   If its `unit.md` files have no `solve:` scripts, the daemon runs in live mode (only the gym's author gets a session without it), so copy the local `path/` folder into the VM and use the copy as the solver's `--path`:

   ```sh
   labctl cp -r <folder>/path <play-id>:/tmp/review-path
   ```

3. **Validate it:**

   ```sh
   labctl ssh <play-id> -- sudo /opt/shellgym/shellgym validate --path <path>
   ```

   Any error is a blocker.

4. **Solve it.** Run `/opt/shellgym/shellgym solve --path <path>` in the VM exactly as step 3 of the `labs-edit-shell-gym` skill describes: as the shell user (never with `sudo`), detached, with the SIGINT disposition reset, polling its log with short `labctl ssh` calls.
   Every unit must pass. A failing unit is a blocker - either its check or its `solve:` script is broken.

5. **Check for flakiness.** Stop the session (`labctl shell-gym stop <name>`), start a fresh one, and solve the path again. Both runs must pass.

6. **Clean up** with `labctl shell-gym stop <name>`.

In the summary, cover the init tasks, `validate`, and both solver runs with their per-unit results.
