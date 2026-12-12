---
paths:
  - "**/roadmaps/**"
---

# Roadmap Format Documentation

A roadmap is a single `roadmaps/<name>/index.md` file: the frontmatter defines the whole roadmap, and the markdown body is not rendered. The roadmap page draws a canvas from the `modules` - there is nothing to draw by hand. Below is a self-documenting sample.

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
# a lane of the canvas (`essential` is the main one, in the middle) and an option of
# the page's coverage switch. Optional: the labels of the views (up to 24 characters).
views:
  essential: Must Have
  extended: Digging Deeper
  complete: Extras

# A module is a milestone of the roadmap (a banner on the canvas). Its blocks group
# the content: challenges are the nodes of the canvas, while tutorials and courses
# (theory), Shell Gyms, and skill paths sit behind the block's tabs.
modules:
  - name: running-containers      # a slug (letters, digits, and dashes); unique
    title: Running Containers
    description: An optional line on what the module is about.  # up to 300 characters
    blocks:
      - name: prerequisites       # unique within the module
        title: Prerequisites      # optional heading of the block (up to 200 characters)
        view: essential           # essential | extended | complete
        prerequisite: true        # optional: drawn in a lane on the left, leading into the module
        challenges:
          - docker-install-on-ubuntu

      - name: container-basics
        title: Learn How to Run and Manage Containers
        description: An optional note under the block's heading.  # up to 400 characters
        view: essential
        # Up to 50 entries per list. An entry is a content name, or an object with a `name`.
        challenges:
          - docker-101-container-run
          - name: docker-101-container-exec
            title: A shorter node label  # optional; the challenge title, when omitted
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
- Node labels wrap at about 27 characters and are cut after three lines - give a challenge with a long title a shorter `title` in the roadmap.
- The canvas is always generated: the top-level `canvas:` attribute (a hand-drawn SVG) works only for the official iximiuz Labs roadmaps and is ignored otherwise.
