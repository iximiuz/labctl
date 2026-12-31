# Reviewing a course

This file extends the steps of `SKILL.md` for courses.
A lesson is a tutorial, so read `tutorial.md` too and apply all of its criteria to every lesson.
This file adds what matters for the course as a whole.

## Source

A course is a tree of numbered folders:

```
<name>/
  index.md                      # the front page of the course
  010.<module>/
    0.index.md                  # the module: title and description
    10.<lesson>/
      000.index.md              # the lesson: frontmatter with its playground and tasks
      unit-010.md               # the text of the lesson, one file per unit
```

The names vary. A small course can have lessons without modules, a lesson's index file can be a plain `index.md`, and a unit is any other markdown file of the lesson.
Read all of these files in the order in which the learner sees them, and the startup files under every `__static__/`.
**Never review a sample of the lessons.** A long course takes long, so keep a list of the lessons and tick off each one.

A lesson can also embed a challenge from the frontmatter `challenges:` instead of having a playground of its own.
Check that learners can open the challenge (see the embedded challenges in `tutorial.md`) and that the text around the card matches it.
The challenge itself needs its own review.

## Learning value

Apply the blockers of `tutorial.md` to every lesson.
Each of the following is also a **blocker**:

- **The course doesn't deliver what its front page promises.** Every promised topic should have a lesson. Numbers count too ("44 lessons in 15 modules").
- **A lesson relies on something that comes later or never.** Note what each lesson introduces and what it takes for granted, and compare the two lists.
- **A lesson needs the state of an earlier lesson.** Every lesson starts with a fresh playground, so its init tasks have to recreate what the learner built before.
- **The lessons don't add up to a course.** They repeat each other, or they are separate tutorials that only share a tag. A list of independent materials is a skill path.

In the report, name the lessons involved, and propose where to move, merge, or introduce the missing piece.

## Writing and authoring rules

Apply the rules of `tutorial.md` to every lesson, and check the course as a whole:

- the module and lesson titles and descriptions match what is inside;
- the names, versions, terms, and conventions are the same in all lessons;
- the links between the lessons work, and phrases like "in the previous lesson" are still true;
- the front page says who the course is for and what they should know already.

## Live test

Test every lesson that has a playground, one after another, as the live test of `tutorial.md` describes.
Only the commands to start and stop differ:

```sh
labctl course start <name> <lesson> --as-free-tier-user --safety-disclaimer-consent --no-open --no-ssh --skip-wait-init --quiet
labctl course stop <name> <lesson>
```

- The `<lesson>` argument is the `name:` from the lesson's index file. If two modules have a lesson with this name, add `--module <module>`.
- With the `--quiet` flag, the start command prints only the play ID.
- The first start enrolls your account in the course.
- Stop a lesson before you start the next one.
- A lesson without a playground can't be started. Check only its text and links.

In the report, name the lesson in every finding.
In the summary, list every lesson with its result, including the ones that you couldn't test.
