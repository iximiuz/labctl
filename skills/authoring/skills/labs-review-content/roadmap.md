# Reviewing a roadmap

This file extends the steps of `SKILL.md` for roadmaps.
A roadmap is a map of existing materials, grouped into modules and blocks, so the review is about the selection, the structure, and the short texts on the map.

## Source

Read `index.md`: the frontmatter defines the whole roadmap, and the body is its optional "About" text.
Also read the `roadmap-format-docs` rule. Its comments hold the limits of every field, and its Guidelines section holds the rules.

Then look up every linked material as far as you need to know what it teaches and how hard it is.
Don't review the linked materials themselves.
If you notice that one of them is broken, mention it in the summary.

## Learning value

Each of the following is a **blocker**:

- **The roadmap doesn't cover what it promises.** If it follows a curriculum, such as a certification exam, compare its modules and blocks with the current official one, including the numbers it quotes ("20% of the exam").
- **The `essential` lane isn't a complete path on its own.** Nothing in it may depend on an `extended` or a `complete` block.
- **The order doesn't work.** A block or a challenge needs something that a later one teaches. The canvas shows the modules, blocks, and challenges in the order of the file, from simple to advanced.
- **The entries don't fit their block.** The title of a block names a skill, and each of its materials should train it.

In the report, name the blocks and entries involved, and propose where to move them or what to add.

## Writing and authoring rules

Go through the Guidelines section of the `roadmap-format-docs` rule and the limits in its sample. In particular:

- every block has challenges, since the progress counts only them, and preferably 3-10 of them (a prerequisite block can do with topics or other materials);
- an entry that appears in several blocks is there for a reason;
- a challenge with a long title has a shorter `title`, because the node labels are cut after three lines;
- the `practice` notes and the `topics` are short and concrete;
- the authors of the linked materials are listed in `credits`, by the name from their page URL and without a count of their materials;
- the entries under `planned` don't exist yet - a finished one belongs in `challenges`;
- the body doesn't repeat what the map shows already.

## Check the linked content

There is nothing to run, so check every entry of every block instead, including the prerequisites.
**Never check a sample.** A large roadmap has more than a hundred entries.

1. **The entry exists and is published:**

   ```sh
   labctl api /<kind>s/<name> | jq '{name, title, published, accessControl}'
   ```

   The kind follows from the list that the entry is in: `challenges`, `tutorials`, `courses`, `shellGyms` (`shell-gyms`), or `skillPaths` (`skill-paths`).
   A roadmap can refer to published content only, so a missing or unpublished entry is a blocker.
   So is an entry that only its owner can read or start.

2. **The lessons exist.** For a course entry with a `lesson:`, check that the course has this module and lesson.

3. **The links in the body work.**

In the summary, give the number of the entries that you checked, and list the ones that failed.
