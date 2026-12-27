---
name: labs-optimize-playground-startup
description: Measures how long an iximiuz Labs playground takes to become ready on fresh instances - the platform side (rootfs image pulls, VM preparation) and the author side (boot services, init tasks) - finds the critical path, and recommends what would shorten it. Works for a playground and for the playground of a challenge, tutorial, or course lesson. Use when asked why a playground starts slowly or how to make it start faster, to audit startup before publishing, or to check that a change to a playground's image or init tasks didn't make it slower.
argument-hint: "<playground-name> | challenge <name> | tutorial <name> | course <course> <lesson>"
---

Measure how long `$ARGUMENTS` takes to start, find where the time goes, and report what would shorten it.

**Never run content commands on the local machine.** Anything that the content or its image ships runs in a playground through `labctl ssh`, and so does every probe of a registry or an app (`curl`, `docker`, `skopeo`).
Locally, run `labctl` (under `timeout` when it streams) and read-only tools such as `jq` and `grep` on its output and on the source files. Editing a temporary copy of the manifest locally is fine too.

## How a playground starts

The learner's wait has two phases, both counted from the play's `createdAt`:

- **The platform side** runs from the start request until the VMs boot. The platform pulls every machine's rootfs image (`drives[].source`) and prepares the VMs. No machine boots until the slowest pull finishes. The author controls this phase only through the images and the machines.
- **The author side** runs from the kernel start until the last init task completes. It covers the image's boot services and setup scripts, then the init tasks, their `needs:` order, and how their checks poll.

The platform reports the playground as ready when its last init task completes.
If the learner's first step uses an app that still shows a loading screen after that, the learner's real wait ends when the first action is possible. Measure that moment too.

The rootfs decides where to look:

- **A stock rootfs** (`source: docker`, `ubuntu-24-04`, or another catalog name) has nothing to pull, and its VM runs about a second after the start. There is usually nothing to optimize on the platform side, so the wait is in the init tasks. When they download or build things (`apt-get install`, `docker compose pull`, `git clone`), the usual fix is a custom image that ships them. That moves the cost into the pull, where it is cached on warm hosts but still paid on cold ones.
- **A custom OCI image** (`source: oci://...`) can make the pull the largest part of a cold start. Its boot path (systemd units, setup scripts, image imports, first-run migrations) is the author's code and runs before any init task, so it is often the biggest lever.

How pulls behave:

- A host keeps the images it has pulled. The same playground can pull for 46 s on one start and 0-3 s on the next.
- Learners get a cold start on every host that hasn't run the image yet. They also get one after every publish, for the layers that changed.
- The machines' pulls share the host's bandwidth, so every distinct layer across all the images adds to the wait. Machines that share one image pull it once.
- Images built on the official `ghcr.io/iximiuz/labs/rootfs:*` bases share those layers with other playgrounds, so hosts often have them already.

## Rules of measurement

- **Reading the source gives hypotheses, not findings.** A finding needs a measured interval on the critical path, and a saving is measured only when a fresh instance shows it. Make no recommendation until you have timelines from at least two fresh instances.
- **Measure only fresh instances.** A running or restarted instance has its init tasks done and its caches filled. Label each run cold or warm by its pull time. You can't choose the host, so you may never see one of the two.
- **Don't disturb the measurement.** Stay off SSH while the playground initializes: on one or two vCPUs, even a short session competes with the setup. Follow its progress through the API with `labctl playground status <play-id>`, which needs no tunnel.
- **Measure every run the same way.** Collect the same sources with the same commands, so that the runs can be compared.
- **Report every run, not just the best one.** Don't rerun until the numbers look good. Runs that disagree point to a cold or warm pull or to a race, and either one belongs in the report.
- **Check that a change took effect before you measure what it did.** A change reaches only the instances that start after it was pushed or published. Confirm that the fresh instance runs the new image digest, unit, or task. A change that never applied measures as "no improvement".
- **Check that each signal means what you think.** For example, an init task that only checks a port can pass before the app can serve the learner.
- **Change one thing at a time.** Measure fresh instances again after each change, and record the numbers before and after.
- **Don't change the content, the images, or the published manifest unless the user asks.** You can still measure a fix to an init task: start a fresh instance from an edited copy of the manifest (see step 3). Every other saving stays estimated until the user approves the change and a fresh instance shows the result.

## 1. Read the source

Find the content folder (see the `labs-content` skill) and the manifest (`labctl playground manifest <playground-name>`).
A challenge, tutorial, or lesson names its playground in the `playground:` section of `index.md`, and its `tasks:` add init tasks to the playground's own.
If the user has the image sources, read them too, along with their recent git history, so that you don't propose something that was just changed.

For each machine, note its rootfs (stock or OCI), its CPU and RAM, and its boot services and their ordering.
For each init task, note its `needs:`, its `timeout_seconds:`, and what it waits for and how.
Note what the learner's first step needs.
Write the hypotheses down, but don't report them yet.

## 2. Start a fresh instance

```sh
labctl playground start <playground-name> --quiet --skip-wait-running --skip-wait-ready --skip-wait-init --safety-disclaimer-consent
labctl challenge start <name> --no-open --no-ssh --skip-wait-init --safety-disclaimer-consent
labctl tutorial start <name> --no-open --no-ssh --skip-wait-init --safety-disclaimer-consent
labctl course start <course> <lesson> --quiet --no-open --no-ssh --skip-wait-init --safety-disclaimer-consent
```

Every later step needs the play ID. The `playground`, `challenge`, and `course` commands above print it, but `labctl tutorial start` doesn't, so look it up:

```sh
labctl playground list --filter tutorial=<name>
```

Add `--as-free-tier-user` when free-tier learners can start the content.
All the times come from server and VM timestamps, so it doesn't matter when the command returns.
Wait until every init task is `completed` or `failed`, and any later milestone has passed, before you use SSH.

## 3. Collect the timings

- **The platform phases** are in `labctl api /plays/<play-id>`. Use `createdAt` and `status.stateEvents[]`: the pulls and the VM preparation run from `WARMING_UP` to `WARMED_UP`, and then the play is `RUNNING`. Each entry of `status.machines[].conditions[]` has a `lastTransitionAt`. `DriveSourcePulled=True` ends that machine's pull, and `RootfsBaked` and `SandboxStarted` follow. Read the conditions only after the play is `RUNNING`, because they can still move during the pulls.
- **The init tasks** are in `labctl playground tasks <play-id> -o json`, with `lastRunAt` (one-second resolution, last run only) and `lastDurationMs`. Don't take the moment when `labctl playground tasks --wait` returns as the ready time: it polls with a backoff of up to 10 s.
- **The examiner's log** (`examiner.service` on each machine) has a millisecond timestamp for every run of every task. It logs `starting task`, `exited with code N - will retry in 1s`, and `completed successfully`. A `needs:` wait starts at `depends on non-completed task ... postponing` and ends at `no longer blocked`. The examiner reruns a failing task about once a second. **The ready time** is the last init task's `completed successfully` minus `createdAt`. To cross-check it without SSH, use `status.initializedAt` from `labctl api /plays/<play-id>`, which comes about a second later.
- **The boot**: use `systemd-analyze`, `systemd-analyze critical-chain <unit>`, and `journalctl -b -o short-iso-precise`. The journal's first line is the kernel start in wall-clock time, which lines the boot up with the platform timeline. While a oneshot unit is still running, `systemd-analyze` only prints `Bootup is not yet finished`, but the journal still works.
- **The learner's first action**: if it depends on an app with a loading state, read that app's status endpoint and logs from inside the playground.

A `noSSH` machine has no `labctl ssh`. Read its journals through the API instead:

```sh
timeout 30s labctl playground machine journal <play-id> <machine> -u <unit> -n 5000
```

The command follows the log until it is interrupted, so always cap it with `timeout`.
The timestamp at the start of each line has one-second resolution. The examiner's messages also have their own `time=` field with milliseconds, so use that field to time the init tasks.

When a long init task prints nothing for each step, don't edit the content. Instead, start an instance from an edited copy of the manifest (`labctl playground start <playground-name> -f <copy> ...`) whose init tasks trace themselves. Use `set -x`, `PS4='+ $(date +%T.%3N) '`, and a `BASH_XTRACEFD` that points to a file. Then the task's stdout stays unchanged for other tasks that read it through `x(.needs.<task>.stdout)`.

The manifest has only the playground's own init tasks. For a challenge, tutorial, or lesson, first merge the init tasks from its `index.md` (the `tasks:` entries with `init: true`) into `playground.initTasks` of the copy, along with any `machines:` and `startupFiles:` that its `playground:` section sets.

Follow the SSH tunnel discipline from the `labs-playgrounds` skill.
Then destroy the instance and repeat steps 2 and 3 on a second fresh one.
If the playground pulls a custom image and both runs were warm (or both cold), start up to two more. Stop after four runs in total, even if they are all alike, and say in the report which kind you didn't observe.

## 4. Find the critical path

Merge the sources into one timeline, in seconds from `createdAt`. Cover every machine and every init task before you choose any findings, and don't stop at the first large gap that explains part of the wait. The timeline has these phases:

- The queue
- The pulls (name the slowest machine)
- The VM preparation
- The boot and the boot services
- Each init task, with its `needs:` waits
- Ready
- The learner's first action

Start from the last init task to complete and walk back. Ask what it waited for, then what that waited for, and so on, until you reach `createdAt`. Only the steps on this path can shorten the ready time.
Walk back the same way from the learner's first action when it comes later.

Look for:

- **Idle time on the path**, such as sleeps, poll intervals, retry delays, timeouts, and waits for another machine. A gap of a round number of seconds is usually a timer.
- **Work that the learner's first step doesn't need,** but that still runs before the last init task completes.
- **Serial work that could overlap,** and `needs:` entries that aren't real dependencies.
- **Saturated resources.** When a phase is slow without an obvious cause, check the utilization, saturation, and errors of each resource (CPU, memory, disk, network). On small VMs, services that start together slow each other down, and parallel imports don't help when the disk is saturated.
- **Races.** An author-side phase that is much slower on one run than on the others usually points to a race. So do errors that services log in their first seconds. A race is a finding even when it costs no time, if it leaves the learner with a wrong state.

To estimate what removing image bytes would save, use a cold run's pull rate (bytes fetched divided by pull time), and mark the saving as estimated.
Most savings come from the author's own code (init tasks and the image's boot path).
Then take a second look. Check that the findings cover both phases and every machine. Go back to any large phase that has no findings, and look for wins there before you accept that there are none.

## 5. Report

```markdown
# Startup: <Playground or Content Title>

**Ready after <N> s cold and <M> s warm** (<K> fresh instances). <The learner can act after <L> s, if that is later.>

| Phase | Run 1 (cold) | Run 2 (warm) |
| --- | --- | --- |
| Pulls | ... | ... |
| ... | ... | ... |
| **Ready** | ... | ... |

| # | Finding | Evidence | Fix | Saving | Trade-offs |
| --- | --- | --- | --- | --- | --- |
| 1 | ... | ... | ... | ~X s (measured) | ... |
```

- If every run was warm, write "no cold run observed" in place of the cold time, and drop the cold column. Do the same for warm when every run was cold.
- Sort the findings by saving, largest first, and say whether each saving is measured (a fresh instance showed it) or estimated. Name the task, unit, script, or Dockerfile step involved.
- In the evidence, give the interval, the run, and the timestamps or log lines. Say whether the finding matters, why, and how much.
- In the trade-offs, list any side effects that a learner or the author would notice. A fix must keep everything that the content teaches and checks. Removing or disabling a component that the learner uses doesn't count as a speedup.
- After the table, list any races or wrong states that save no time.
- Under "Measured and ruled out:", list the hypotheses that the numbers refuted, with those numbers.
- Under "To measure next:", list the hypotheses you didn't test, and say how to test them.
- List the runs, with the play ID, cold or warm, the ready time, and anything unusual.
- Ask the user which fixes to apply. Don't apply any before they answer.

## 6. Clean up

Destroy every playground that you started with `labctl playground destroy <play-id>`.
End a challenge, tutorial, or lesson with `labctl challenge stop <name>`, `labctl tutorial stop <name>`, or `labctl course stop <course> <lesson>`, and destroy its playground if it lingers.
**Never use `labctl playground stop`** - it only suspends the playground.
