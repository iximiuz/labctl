# Reviewing a tutorial

This file extends the steps of `SKILL.md` for tutorials.
It also holds the criteria for course lessons (see `course.md`).

## Source

Read `index.md`, every startup file under `__static__/` (and the folders that `labctl` archives into them), and any other file in the folder.
Look at the images too, since a diagram can be wrong or outdated like any sentence.
Also read the `tutorial-format-docs` rule with the sample tutorial it points to.
The task, user input, startup file, hint, and completion message sections of the `challenge-authoring` rule apply to tutorials as well.

## Learning value

A tutorial combines an explanation with hands-on examples.
Each of the following is a **blocker**:

- **The tutorial doesn't deliver what the title and the introduction promise.** List what they promise, and find the section that covers each point.
- **The text is a list of commands without an explanation.** The test: can a reader run every command, see every task turn green, and still not be able to say why it works? If yes, it is a blocker.
- **A technical statement is wrong.** Check the claims against the official documentation of the versions used and against the live playground. Open the linked sources, and confirm that they support the sentence they are attached to.
- **The reader gets stuck on something the text never introduced.** A concept, a tool, or a file that the text relies on should be explained, linked, or named as a prerequisite in the introduction.
- **The tutorial can't be finished without an outside account, license key, or payment, and the introduction doesn't say so.** A tutorial about a product is fine as long as the reader learns to use it here.

In the report, quote the promise or the statement, say what is missing or wrong, and propose the text or the section that would fix it.

Unlike a challenge, a tutorial shows its commands, so a command in the text or in a hint is not a finding.
The exception is an exercise that the tutorial leaves to the reader. There, the solution belongs in a collapsed box.

## Writing and authoring rules

- **Frontmatter:** the title has 10-120 characters, the description has up to 500 characters, and there is a cover. There are up to 2 categories from the closed list and up to 5 tags, preferably existing ones.
- **Tasks and components match.** Every regular task has a `::simple-task` or `::user-input-task` in the text, and every `:name:` refers to an existing task. A task without a component is a **blocker**, because the reader can't see it, and for a user input task can't complete it.
- **The playground is at least as accessible as the tutorial.** A public tutorial on a private or restricted playground is a **blocker**, because readers can't start it.
- **Embedded challenges:** every `::card` refers to a key from the frontmatter `challenges:`, and learners can open the challenge. Check its `accessControl` with `labctl api /challenges/<name>`. A challenge that is missing, or that only its owner can read or start, is a **blocker**.
- **Commands can be copied as they are.** They have no prompt characters, their placeholders are marked and explained, and the text says which machine or tab to use when there are several.
- **Nothing relies on the IP addresses or the number of network interfaces of the machines.** The platform doesn't guarantee them, so the text should use hostnames. The exception is a playground that defines its own networks.
- **The `__static__` folder has no private files.** Everything in it is public, even when the tutorial isn't.
- **Links work,** and links to pages of iximiuz Labs are relative.
- **Length:** a tutorial that covers several topics reads better as a series or a course.

## Live test

Test the whole tutorial, from the first command to the last one.
If the tutorial has no playground, run its commands in the closest official one and name it in the report.

1. **Start a fresh session** as a free-tier learner would see it:

   ```sh
   labctl tutorial start <name> --as-free-tier-user --safety-disclaimer-consent --no-open --no-ssh --skip-wait-init
   ```

   This command doesn't print the play ID, so look it up. Then wait for the init tasks:

   ```sh
   labctl playground list --filter tutorial=<name> --quiet
   labctl playground tasks <play-id> --kind init --wait --fail-fast --timeout 5m -o yaml
   ```

2. **Check the initial state** with `labctl playground tasks <play-id> --kind regular`.
   A task that is already `completed` before the reader did anything is a blocker.

3. **Follow the text as written.** Put the commands of a section into a script, in the order of the text, and run it in one session, so that the current directory, the variables, and the background jobs carry over from one command to the next:

   ```sh
   labctl ssh <play-id> [--machine <machine>] -- bash -s < <script>
   ```

   - Start the script with `set -x` and leave out `set -e`, because some commands in tutorials are meant to fail.
   - After the commands of each task, add `examinerctl task wait <task> --timeout 60s`. A state that the text removes again later would otherwise be gone before the task sees it.
   - A command that reads the standard input swallows the rest of the script. Add `< /dev/null` to it.
   - For a user input task, submit a wrong answer first and check that the task rejects it (`examinerctl task get <task>` shows the last run). Then submit the correct one:

     ```sh
     echo -n "<answer>" | examinerctl task input <task>
     ```

   - Replace interactive steps (an editor, an attached shell) with an equivalent command. List them, and everything that needs a browser, as not tested.

4. **Compare the results with the text.** Each of the following is a **blocker**:
   - a command fails and the text doesn't say that it should;
   - the output contradicts the text (a different name, state, number, or behavior);
   - a task never completes, or it completes at an earlier step than the text says.

   Differences that the reader expects anyway, such as IDs, timestamps, and patch versions, are fine.

5. **Check that all tasks are done:**

   ```sh
   labctl playground tasks <play-id> --wait --fail-fast --timeout 5m -o yaml
   ```

6. **Check for flakiness.** Stop the session (`labctl tutorial stop <name>`), start a fresh one, and run the same scripts again. Both runs must pass.

7. **Clean up** with `labctl tutorial stop <name>`.

In the summary, cover the init tasks, the initial state, both runs, and the steps that weren't tested.
