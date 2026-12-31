# Reviewing a skill path

This file extends the steps of `SKILL.md` for skill paths.
A skill path is a short list of existing materials with a common theme and little text of its own, so the review is about the selection, the order, and the texts between the entries.

## Source

Read `index.md` and every `unit-*.md` in the order of their numbers.
Also read the `skill-path-format-docs` rule with the sample skill path it points to.

Then read every linked material as far as you need to know what it teaches, how hard it is, and what it expects the learner to know.
Don't review the linked materials themselves.
If you notice that one of them is broken, mention it in the summary.

## Learning value

Each of the following is a **blocker**:

- **The materials don't form a path.** They should build toward the skill that the title names. A collection of everything on a topic, or of everything by one author, isn't a path.
- **The order doesn't work.** An entry needs something that a later one teaches, or the difficulty jumps without a reason.
- **An important step is missing.** The path promises a skill, and no entry teaches a part of it.
- **The text is wrong about a linked material.** For example, it promises something that the material doesn't cover, or it describes an older version.
- **The units have no real text.** Each one should say why this material comes next and what the learner takes from it. One or two sentences are enough. A placeholder or a copy of the material's own description doesn't help the learner.

In the report, name the entries involved, and propose the order, the addition, or the text that would fix the path.

## Writing and authoring rules

- The front page says what the learner will be able to do at the end and what they should know already.
- The `difficulties:` in the frontmatter match the linked materials.
- Every unit has a title that names the step, and its own unique `name:`.
- Skill paths add little on top of the linked materials. A unit that teaches a topic on its own belongs in a tutorial or a course.

## Check the linked content

There is nothing to run, so check every entry instead.

1. **Learners can open the entry:**

   ```sh
   labctl api /<kind>s/<name> | jq '{name, title, published, accessControl}'
   ```

   A missing entry is a blocker, and so is one that only its owner can read or start.
   An unpublished entry that is open to anyone still works. Suggest publishing it, because it isn't in the catalog.
   In many skill paths, the frontmatter key is the content name with underscores in place of the dashes. Convert such a key back first.

2. **The card points at the right entry.** The reference in the unit's `::card` (e.g., `:challenge: challenges.<key>`) matches the key in the frontmatter of the same unit. A card that points at a missing key is a blocker.

3. **The links in the texts work.**

In the summary, list every entry with its result.
