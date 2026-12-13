---
paths:
  - "**/roadmaps/**"
---

# Roadmap Format Documentation

A roadmap is a single `roadmaps/<name>/index.md` file: the frontmatter defines the whole roadmap, and the optional markdown body is its "About" copy (a button on the roadmap page opens it in a dialog). The roadmap page draws a canvas from the `modules` - there is nothing to draw by hand. Below is a self-documenting sample.

```yaml
---
kind: roadmap

title: Docker The Hands-On Way

description: |
  Master Docker by solving practical problems.

categories:
  - containers

tagz:
  - docker

createdAt: 2026-12-12
updatedAt: 2026-12-12  # optional

cover: __static__/cover.png  # optional

# The opening line of the roadmap page's sidebar (optional, up to 300 characters);
# `**...**` makes a part of it bold.
intro: "**Learn Docker by solving practical problems**, from the basics to more advanced topics, and dive into the theory along the way."

# The learner chooses how much of the roadmap to follow: only the `essential` blocks,
# the `essential` and `extended` ones, or all of them (`complete`). Each view in use is
# a column of the canvas (`essential` is the main one, in the middle; the columns have
# no headings) and an option of the page's coverage switch. Optional: the labels of
# the options (up to 24 characters; "Essentials", "Deep dive", and "Everything" by default).
views:
  essential: Essentials
  extended: Deep dive
  complete: Everything

# A module is a milestone of the roadmap: a "Module N: Title" divider across the canvas,
# with the description under it. Its blocks group the content: challenges are the nodes
# of the canvas, while tutorials and courses (theory), Shell Gyms, and skill paths sit
# behind the block's tabs.
#
# The `essential` blocks go one below another, and the order of the blocks matters:
# an `extended` or a `complete` block is drawn next to the `essential` block it follows,
# and a `prerequisite` block - next to the `essential` block it precedes.
modules:
  - name: running-containers      # a slug (letters, digits, and dashes); unique
    title: Running Containers
    description: An optional line on what the module is about.  # up to 300 characters
    blocks:
      - name: prerequisites       # unique within the module
        title: Prerequisites      # optional heading of the block (up to 200 characters)
        view: essential           # essential | extended | complete
        prerequisite: true        # optional: drawn on the left, leading into the next essential block
        topics:                   # optional, prerequisite blocks only: what to brush up on first
          - Linux shell commands  # up to 8 lines of up to 80 characters
        challenges:
          - docker-install-on-ubuntu

      - name: container-basics
        title: Learn How to Run and Manage Containers
        description: An optional note under the block's heading.  # up to 400 characters
        view: essential
        # Optional, essential (non-prerequisite) blocks only: what the learner will practice -
        # a "You'll practice" note on the left of the block (up to 8 lines of up to 80 characters).
        practice:
          - run and stop containers
        # Up to 50 entries per list. An entry is a content name, or an object with a `name`.
        challenges:
          - docker-101-container-run
          - name: docker-101-container-exec
            title: A shorter node label  # optional; the challenge title, when omitted
          # Optional: a key challenge. With milestones in a block, they go down its left side,
          # and the challenges leading from one milestone to the next - down the right side.
          - name: docker-101-container-lifecycle
            milestone: true
          # Optional: a note next to the challenges this one starts with (same limits as above;
          # use either these notes or the block's `practice`).
          - name: docker-101-container-run-in-background
            practice:
              - run background containers
        tutorials:
          - docker-run-vs-attach-vs-exec
        courses:
          - some-course
          - name: another-course
            lesson: module-slug/lesson-slug  # optional: a single lesson of the course
        shellGyms:
          - some-shell-gym
        skillPaths:
          - docker-101-run-and-manage-containers
        # Titles of the challenges that are coming soon (grayed out nodes).
        planned:
          - Pause and Resume a Container

      - name: beyond-docker
        title: Run Containers Across Runtimes
        view: extended
        challenges:
          - start-container-with-podman

# The credits (optional, 1 to 12 authors): the authors of the content the roadmap builds on.
# They are shown below the roadmap, apart from its modules - a card per author: the photo and
# the name (a link to the author's page), the role, the count of the author's content in the
# roadmap (calculated - do not write it in the note), the note, and the author's social links.
credits:
  - jane-doe              # the author's name, as in the author's page URL (/a/jane-doe)
  - name: john-roe
    role: Curator         # optional badge (up to 24 characters)
    note: Workloads, volumes, and every practice drill.  # optional (up to 200 characters)
---
```

Guidelines:

- Any published content can be referenced, not only the author's own - use the full content names (including the `-<hash>` suffix of community content).
- The roadmap's progress counts challenges only, so every block should have some. Aim at 3-10 challenges per block; split larger blocks by topic.
- The order of modules, blocks, and challenges is the order on the canvas (top to bottom) - go from simple to advanced.
- Keep the `essential` lane a complete path on its own; use `extended` and `complete` for depth, never for something the following modules depend on.
- To credit the authors of the content a roadmap builds on, list them in the top-level `credits` (the curator included, with `role: Curator`) - do not make them the roadmap's co-authors, and do not add modules or blocks for them. Use the authors' names from their page URLs (`/a/<name>`), not the display names, and keep a `note` to the topics the author covered - the content counts are added automatically.
- The markdown body is optional. Keep it to what the map itself cannot say (who the roadmap is for, how to use it, reference links); use relative links for the pages of iximiuz Labs (`/a/<author>`, `/challenges/<name>`), and `:badge[Label]{color="green"}` (amber, blue, green, red, or the default slate) for an inline label.
- Node labels wrap at about 28 characters and are cut after three lines - give a challenge with a long title a shorter `title` in the roadmap.
- The canvas is always generated: the top-level `canvas:` attribute (a hand-drawn SVG) works only for the official iximiuz Labs roadmaps and is ignored otherwise.
