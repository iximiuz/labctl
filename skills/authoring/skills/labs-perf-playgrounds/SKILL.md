---
name: labs-perf-playgrounds
description: Measures how long an iximiuz Labs playground takes to become ready on fresh instances - the platform's side (image pulls, VM preparation) and the author's side (boot services, setup scripts, init tasks, their order, and their readiness checks) - builds a timeline up to the learner's first possible action, finds the critical path and the bottlenecks, and only then recommends changes. Works for a playground and for the playground of a challenge, tutorial, or course lesson. Use when asked why a playground starts slowly, how to make it start faster, or to audit its startup before publishing, and after changing a playground's image or init tasks to check that it doesn't start slower.
argument-hint: "<playground-name> | challenge <name> | tutorial <name> | course <course> <lesson>"
---

Measure how long `$ARGUMENTS` takes to start, and report where the time goes and what would shorten it.

The deliverable is the report (step 7).
**Make no recommendation until step 5 has a timeline for at least two fresh instances.**
Reading the source gives hypotheses. A hypothesis becomes a finding only when a measured interval on the critical path backs it, and a fix counts as a saving only when a fresh instance shows it.
Plausible ideas often fail this test. For example, one lab measured a planned optimization (pre-warming each learner's Kibana space before handing it over) and found that it saved nothing, so it was never built.
Don't change the content, the images, or the manifest unless the user asks. After a change, measure fresh instances again and report the numbers before and after.

The learner's wait has two parts:

- **The platform side** runs from the start request until the VMs boot. The platform pulls every machine's rootfs image (`drives[].source`) and prepares the VMs. The author controls it only through the images (their size, their layers, how often they change) and the machines.
- **The author side** runs from the kernel start until the last init task completes: the image's boot services, the setup scripts, the init tasks with their order and `needs:`, and the way their readiness checks poll.

The platform reports the playground as ready when its last init task completes.
If the content's app still shows a loading screen or keeps its controls disabled after that, the learner's wait lasts until the first action is possible. Measure that moment too.

## 1. Read the source and list hypotheses

Find the content folder (see the `labs-content` skill) and the playground manifest (`labctl playground manifest <playground-name>`).
A challenge, tutorial, or lesson names its playground in the `playground:` section of `index.md`, and its `tasks:` add init tasks to the playground's own.
If the user has the image sources locally, read them too: the Dockerfile and the build and publish scripts, the systemd units, the compose files, and the setup scripts.

For each machine, note:

- its image and its CPU and RAM;
- its init tasks with their `machine:`, `user:`, `needs:`, and `timeout_seconds:`;
- what each init task waits for, how often it checks, and what retries, sleeps, or timeouts it has;
- the services that the image starts at boot, their ordering (`After=`, `Wants=`, `depends_on:`), and their healthchecks;
- everything that is downloaded, installed, built, imported, or generated at boot;
- what the learner's first step uses (a tab, an app's start screen, a service), and whether that app has a loading state of its own;
- any other milestone that the author tracks, such as a CI run that has to be green or a target time in the project's docs.

Write down the hypotheses, using the checklist in step 6 as a guide. Don't report them yet.
Reading files locally is fine, but never run the content's scripts or builds on your machine (see the `iximiuz-labs` rule).

## 2. Size the images

The platform pulls every machine's image before it boots any machine.
The pulls run at the same time, so the total size of the distinct layers across all the images sets a floor for a cold start. Count a layer that several images share once.
For each distinct image, find its compressed size, its largest layers, and the bytes it adds on top of its base image (the `FROM` line).
Those added bytes are what each publish changes and what a host that already holds the base still has to fetch.
For public images on `ghcr.io`, the registry API needs no login:

```sh
repo=<owner>/<image> ref=<tag-or-sha256:digest>
acc='Accept: application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json'
tok=$(curl -fsS "https://ghcr.io/token?scope=repository:$repo:pull" | jq -r .token)
curl -fsS -H "Authorization: Bearer $tok" -H "$acc" "https://ghcr.io/v2/$repo/manifests/$ref" > manifest.json
jq -r '.layers[]? | "\(.size)\t\(.digest)"' manifest.json
```

If the answer is an index (it has `.manifests` instead of `.layers`), request the manifest of its `amd64` entry by digest.
List the base image's layers the same way and subtract the shared digests.
To match the layers to the Dockerfile steps that created them, read the image config. Its `history` entries without `empty_layer` line up with `.layers` in order:

```sh
curl -fsSL -H "Authorization: Bearer $tok" "https://ghcr.io/v2/$repo/blobs/$(jq -r .config.digest manifest.json)" \
  | jq -r '.history[] | select(.empty_layer != true) | .created_by[0:100]'
```

Then look for:

- **Dead weight:** a layer whose files a later step deletes or replaces, such as an `ADD` of an archive or a package that the next `RUN` unpacks and removes.
- **Duplicates:** the same content in several images under different digests. A host fetches each digest separately.
- **Optional content:** files that only some learners use, such as checkpoints for later chapters or the data for an optional step.
- **Churn:** list the layers of the previous version (use its tag as `ref`) and add up the bytes that the current version doesn't share with it. A host that ran the previous version fetches those bytes after the publish.

## 3. Start a fresh instance

Every measurement needs a new instance. A running or restarted one has its init tasks done and its caches filled.
Start it without waiting, so that nothing on your side blocks or polls in the meantime:

```sh
labctl playground start <playground-name> --quiet --skip-wait-running --skip-wait-ready --skip-wait-init --safety-disclaimer-consent
labctl challenge start <name> --no-open --no-ssh --skip-wait-init --safety-disclaimer-consent
labctl tutorial start <name> --no-open --no-ssh --skip-wait-init --safety-disclaimer-consent
labctl course start <course> <lesson> --quiet --no-open --no-ssh --skip-wait-init --safety-disclaimer-consent
```

Add `--as-free-tier-user` when free-tier learners can start the content.
The commands with `--quiet` print the play ID, and the others print `(play ID: ...)`.
All times below come from server and VM timestamps and count from the play's `createdAt`, so it doesn't matter when the start command returns.

Leave the instance alone while it initializes.
Follow its progress with `labctl playground status <play-id>` every few seconds. It reads from the API and needs no SSH tunnel.
Avoid SSH sessions until the init tasks are done: on a machine with one or two vCPUs, even a short session competes with the setup.
If you also time later milestones (step 4), wait until they are past, too.

## 4. Collect the timings

Once every init task is `completed` or `failed`, and any later milestone is past, collect these sources.

**The platform phases.** The play object holds the state changes and each machine's preparation steps:

```sh
labctl api /plays/<play-id> > play.json
jq -r 'def ts: capture("^(?<s>[^.Z]+)(\\.(?<f>[0-9]+))?Z$") | (.s + "Z" | fromdateiso8601) + ("0." + (.f // "0") | tonumber);
  (.createdAt | ts) as $t0
  | [(.status.stateEvents[] | {at: (.at | ts), who: "play", what: .state}),
     (.status.machines[] as $m | $m.conditions[] | {at: (.lastTransitionAt | ts), who: $m.name, what: "\(.name)=\(.status)"})]
  | sort_by(.at)[] | "\(((.at - $t0) * 10 | round) / 10)s\t\(.who)\t\(.what)"' play.json
```

- From `WARMING_UP` to `WARMED_UP`, the platform pulls the images and prepares the VMs. A machine's `DriveSourcePulled=True` ends its pull. It takes 0 to 3 s when the host has the image already, and tens of seconds or minutes when it doesn't. With several machines, the order in which the pulls finish can change from run to run, so use the last one. A machine on a stock drive (such as `docker` or `ubuntu-24-04`) has no pull, and its VM runs about a second after the start.
- `RootfsBaked` and `SandboxStarted` follow on all machines at once, within a second or two of the slowest pull.
- Read the conditions only after the play is `RUNNING`. Their timestamps can still move while pulls are in progress.

**The task runs.** Every task's last run:

```sh
labctl playground tasks <play-id> -o json | jq -r '.[] | select(.init) | [.name, .machine, .status, .lastRunAt, .lastDurationMs] | @tsv'
```

The `lastRunAt` field has a resolution of one second and covers only the last run of a task that was retried.
Don't use the moment when `labctl playground tasks --wait` returns as the ready time, because it polls with a backoff of up to 10 s.

**The examiner's log** on each machine with init tasks. It has millisecond timestamps for every run of every task:

```sh
timeout 20s labctl playground machine journal <play-id> <machine> -u examiner.service -n 5000 > examiner-<machine>.log
grep -E 'starting task|exited with code|completed successfully|no longer blocked|postponing' examiner-<machine>.log
```

- The `journal` command follows the log until it is interrupted, so cap it with `timeout` and write to a file. It works on `noSSH` machines too.
- The line `depends on non-completed task ... postponing` marks a `needs:` wait, and `no longer blocked` marks its end.
- A failing run logs `exited with code N - will retry in 1s`. The examiner reruns a failing task about once a second, so a single check in `run:` already polls at that rate.
- **The ready time** is the latest `completed successfully` of an init task, minus `createdAt`.

**The boot and the author's services** on each machine:

```sh
labctl ssh <play-id> --machine <machine> -- 'sudo systemd-analyze; sudo systemd-analyze blame | head -15'
labctl ssh <play-id> --machine <machine> -- sudo systemd-analyze critical-chain <unit>
labctl ssh <play-id> --machine <machine> -- sudo journalctl -b -o short-iso-precise --no-pager -u <unit>
```

- The first line of `journalctl -b -o short-iso-precise` is the kernel start in wall-clock time, which lines the boot up with the platform timeline.
- While a oneshot unit of the boot is still running, `systemd-analyze` only says `Bootup is not yet finished`. The journal works anyway.
- The `-o short-iso-precise` output adds a microsecond timestamp to every line that a setup script prints. Scripts that log their own phases (`START <phase>` and `DONE <phase> (<n>s)`) are the easiest to attribute.
- On a `noSSH` machine, read the same units with `timeout 20s labctl playground machine journal <play-id> <machine> -u <unit> -n 5000 > <file>`. Its lines have wall-clock timestamps to the second only. For finer times, use the timestamps that the services write in their own messages, as the examiner does.

**The learner's first action and other milestones.** If the learner's first step depends on an app with a loading state of its own, find out when that state ends.
Read the app's status endpoint or page from another machine (`labctl ssh <play-id> --machine <machine> -- curl -fsS <url>`), and read its log for the moment each part became ready.
When a milestone is a job that a service in the playground runs (a CI pipeline, a batch job), read each job's start and end from that service's API. The runner's log may not record when a job ends.

**Black boxes.** When a long init task prints nothing per step, trace a copy of the manifest and leave the content untouched.
Start a fresh instance from the copy, with every init task traced to a file:

```sh
labctl playground manifest <playground-name> > manifest.yaml
yq '.playground.initTasks |= with_entries(.value.run = "exec 9>>/var/tmp/perf-" + .key + ".trace; BASH_XTRACEFD=9; PS4='"'"'+ $(date +%T.%3N) [" + .key + "] '"'"'; set -x\n" + .value.run)' \
  < manifest.yaml > manifest-traced.yaml
labctl playground start <playground-name> -f manifest-traced.yaml --quiet --skip-wait-running --skip-wait-ready --skip-wait-init --safety-disclaimer-consent
```

After the init tasks finish, read the traces with `labctl ssh <play-id> --machine <machine> -- 'sort -k2 /var/tmp/perf-*.trace'`.
Every traced command gets a line with a millisecond timestamp, and a retried task appends every attempt.
The trace goes to its own file descriptor, so the task's stdout (which other tasks may read through `x(.needs.<task>.stdout)`) stays unchanged.
The tasks of a challenge or tutorial live in its `index.md`. To trace them, add them to the copy's `initTasks:` the same way.

Follow the SSH tunnel discipline from the `labs-playgrounds` skill: one foreground `labctl ssh` call at a time.

## 5. Build the timeline and find the critical path

Merge the sources into one timeline in seconds from `createdAt`, with a row per machine where they differ, and fill in this table:

| Phase | From - to |
| --- | --- |
| Queue | `createdAt` - `WARMING_UP` |
| Image pulls | `WARMING_UP` - the last `DriveSourcePulled=True` (name the slowest machine) |
| VM preparation | the last pull - `RUNNING` |
| Boot | `RUNNING` - the examiner starts (its first journal line) |
| Boot services and setup | the kernel start - the state that the last init task checks |
| Init tasks | each task's first run - its `completed successfully`, with its `needs:` waits |
| Detection lag | the state is ready - the task notices it (its poll interval) |
| **Ready** | `createdAt` - the last init task completed |
| Learner can act | `createdAt` - the learner's first step is possible (when later than Ready) |
| Other milestones | `createdAt` - each milestone that the author tracks |

Then work out:

- **The critical path.** Start from the last init task to complete and walk back. Ask what it waited for, what that waited for, and so on, until you reach `createdAt`. These steps add up to the ready time, and only they can shorten it. Name the longest ones. Walk back the same way from the learner's first action and from every milestone that ends later than the ready time, because their critical paths can differ.
- **Idle time on the critical path.** These are gaps in which the critical machine only waits on a sleep, a poll interval, a retry delay, a timeout, or another machine. A gap of a round number of seconds (1, 5, 10, 15) is usually a timer.
- **Work that the learner's first step doesn't need,** but that still runs before the last init task completes.

Repeat steps 3 and 4 on a second fresh instance (destroy the first one before you start the next).

- **Label every run cold or warm** by its pull time. A host that ran the image before keeps it in its cache, and the same playground can take 46 s to pull on one start and 0-3 s on the next. Learners get a cold start after every new image version and on every host that hasn't run it yet, so report both numbers. If no run was cold, say so.
- **Estimate the pull rate** of each cold run: the distinct bytes it fetched (step 2) divided by its pull phase. Use it to estimate what removing image bytes would save, and report those savings as estimated.
- **Compare the author-side phases between the runs.** They are usually stable to within a few seconds. A step that is much slower on one run points to a race, and a race that costs 15 s on one start out of several is a finding, too.
- **Read the errors and warnings** that the services log in the first seconds after boot. A service that uses something a boot step is still preparing (an image import, a data load) can fail the same way on every start and keep the failure. That costs no time on the timeline, but it leaves the learner with a wrong state.

## 6. Bottleneck checklist

Compare the timeline with these patterns. Each one names its signal in the timeline and the fixes that worked in published playgrounds.

**Platform side, through the images**

- **Large images.** The pulls take most of a cold start. Four images of 8.8 GB in total kept a four-VM playground in `WARMING_UP` for 139 s, and its init tasks then took 4 s. Remove build tools, caches, and package lists in the same step that creates them. Use multi-stage builds, and ship only the parts of large bundles and artifacts (image tarballs, datasets, toolchains) that the scenario uses. Content that only some learners use (checkpoints for later chapters, the data for an optional step) can be fetched when the learner chooses that path, which moves its download there.
- **Dead weight in earlier layers.** A file that a later step deletes still ships in the layer that added it. An `ADD` of an archive or a package, followed by a `RUN` that unpacks or installs it and then removes it, ships the archive anyway (751 MB across two images in one playground). Download and unpack in the same `RUN`, install a package from `RUN --mount=type=bind,from=<stage>,...`, or unpack it in a separate stage and `COPY --from=` the result.
- **Layer churn.** A large layer that changes with every publish makes every host pull it again. A `COPY` of a directory that holds a 690 MB image tarball next to small scripts re-ships the tarball whenever a script changes. Order the layers from the largest and least often changed to the smallest and most often changed, and copy the large artifacts in their own steps. With that order, a publish that changed only the lab's own tool uploaded about 20 MB. When layers that don't depend on the content (package installs, downloaded tools) also change with every publish, the build cache isn't kept between publishes. Keep it, or push the stable stages as a pinned intermediate image and build from that.
- **Many distinct images.** The machines' pulls run at the same time and share the host's bandwidth, and no machine boots until the last one finishes, so every distinct layer adds to the wait. When machines can share an image (one image for five VMs, with the role chosen at boot by `ConditionHost=` or the hostname), every host pulls it once. When they can't, build them on a common base. Content that several images need belongs in a common stage that they build from: the same file copied in separate steps of two images can get two different digests and be fetched twice.
- **A custom base.** Images built on an official `ghcr.io/iximiuz/labs/rootfs:*` image share its layers with other playgrounds, so a host may hold them already. Pin the base by its release tag or digest, so that every rebuild reuses the same layers.

**Boot**

- **Units that wait for more than they need.** A service with systemd's default dependencies waits for `basic.target`, and one with `After=network-online.target` waits for the whole network setup. A setup unit that needs neither can use `DefaultDependencies=no` with an explicit `After=local-fs.target` (plus `Conflicts=` and `Before=shutdown.target`). In one playground, that started the first service 0.9 s earlier.
- **Waiting for a service's "started" signal.** A setup unit with `After=k3s.service` waits until k3s reports to systemd, a second or more after its API server answers. Start the setup alongside the service (`Wants=` without `After=`) and poll the service's own API.
- **Late kernel modules and missing D-Bus.** Modules that the first unit loads on demand cost time on the critical path, so list them in `/etc/modules-load.d/`. A `systemd-run --wait` or `systemctl` call before D-Bus is up fails or hangs. One such call cost 15 s on one start of several. Wait for `dbus.service` first.
- **Unused components.** k3s starts Traefik, ServiceLB, local-storage, the Helm controller, and the network policy controller by default, and its controller manager's default client limit (20 requests/s) cost 5 s at boot. Disable what the scenario doesn't use, and raise `kube-api-qps`/`kube-api-burst`.

**Setup scripts and init tasks**

- **Downloads and builds at boot.** A `git clone`, `apt-get install`, `pip install`, `curl ... | sh`, `docker pull`, or `docker compose build` during init puts the network and the build on the critical path, and an outage of the source breaks every start. One playground on a stock image had its VM running after 1 s and was ready after 127 s: its init tasks spent 78 s on `docker compose pull`, 17 s on `docker compose build`, and 30 s on starting the stack. Network steps also vary between runs (its `git clone` took 4.8 s on one start and 1.4 s on the next). Do these steps at image build time, and keep only per-instance work (keys, random names, timestamps) for boot. Also look for software that downloads in the background at every start, such as plugin installers and update checkers. It loads the network and the CPU during the boot even when it fails, and a setting usually turns it off.
- **Importing everything before starting anything.** A setup that imports a whole image tarball before it deploys anything holds every deployment for the import (15 s for one k3s playground). Import first only the images that the scenario needs, start each service as soon as its image is in, and import the rest after the init tasks complete. Parallel imports don't help when the disk is the limit (four tarballs loaded in parallel took 47 s, as long as one after another), but each import can overlap with the start of the services whose images are already in. k3s imports images without unpacking them, so unpack the first ones ahead (`k3s ctr -n k8s.io images mount`) instead of letting the first container do it. A `docker load` of an image archive in a boot unit took 13-16 s per GB on 2-4 vCPUs, and the largest layer of such an image is often a warmed package cache. When a service needs that image for its first job, the load is on that service's critical path, so shrink the image to what the jobs use.
- **Serial work that could overlap.** Independent steps run one after another, or an init task `needs:` a task that it doesn't depend on. Run independent tracks in the background and `wait` for them where their results meet. Split work across init tasks per machine, so that machines work in parallel. Every step that leaves the critical path saves its full duration.
- **Coarse polling.** A `sleep 5` loop, a compose healthcheck with `interval: 10s`, or a readiness loop that sleeps before its first check adds up to a full interval after every step it gates. In a chain of `depends_on: condition: service_healthy`, every link adds its own interval. Check first, then poll every 0.1-0.2 s for the first seconds and back off after that. Compose healthchecks accept `start_interval: 1s` for their `start_period:` (Docker Engine 25 or later), and a service that retries its dependency on its own can use `condition: service_started`. In tight loops on small VMs, `curl` against an API costs a fraction of the CPU of `kubectl`.
- **Penalties for acting too early.** Some steps fail when they run too soon, and the retry comes after a fixed delay. Pods created before the CNI has written its config get no sandbox, and the kubelet retries them 10 to 14 s later. A peer that asks for a bootstrap before the other side answers waits for a 5 s RPC timeout, and Kubernetes restarts a crash-looping container after 10, 20, then 40 s. The signal is a fixed-size gap followed by sudden progress. Wait for the precondition itself (for example, the CNI's subnet file) before the step. Some services keep the failure instead of retrying: one that runs a container before a boot unit has loaded its image falls back to a registry pull, fails, and keeps that result. Have the service wait for the precondition (a state file, the image's presence) in its own code. Ordering the whole service after the slow unit would delay everything else it serves.
- **Waiting for what the learner doesn't need yet.** The playground counts as initialized only when its init tasks complete, so make them wait only for what the learner's first step needs. Start the other components afterwards: log shippers, controllers needed only for a later step, dashboards. Lower their CPU priority (`Nice=`, `CPUWeight=`) while the critical services start. Check that no verification task depends on a component that now starts later.
- **Readiness checks that pass too early.** An init task that only checks that an app's port answers can pass while the app still shows a loading screen or keeps its controls disabled. The platform then reports the playground as ready before the learner can act, and the report should give the learner's real wait. Have the init task check the app's own ready state (a status endpoint or field), so that the two times match.
- **First-run work that can be baked into the image.** Database migrations, rendered templates, generated data, and pre-built caches can be prepared at image build time. So can state that an app rebuilds at every start (a replay, an index, a warmed cache) when its inputs at launch are always the same. Grafana's first start ran 832 migrations on one vCPU, and baking its data directory took them off the boot. Never bake secrets or per-instance keys. Generate those at boot.
- **Application-level waits.** Look for settings that trade start time for durability or production safety: index refresh intervals, `refresh=wait_for`, sync-to-disk options, minimum schedule intervals. A lab VM is disposable, so settings that would be wrong in production are often fine here.
- **CPU and memory contention.** On machines with one or two vCPUs, two heavy services that start together slow each other down. Measure before you reorder them: sometimes the overlap costs nothing.
- **Init task timeouts.** Set `timeout_seconds:` from the cold measurement, with a margin. A timeout tuned on warm starts fails cold ones.

The checklist isn't complete. Report any other step that takes a large share of the critical path, even when no pattern above names it.

## 7. Report

Report the results in this format (in the conversation, or in a file if the user asks for one):

```markdown
# Startup: <Playground or Content Title>

**Ready after <N> s on a cold start and <M> s on a warm start** (<K> fresh instances)

| Phase | Run 1 (cold) | Run 2 (warm) |
| --- | --- | --- |
| Image pulls | ... | ... |
| ... | ... | ... |
| **Ready** | ... | ... |
| Learner can act | ... | ... |

<findings>
```

- **If the learner can act later than the ready time,** say so in the line under the title, with both times. Add a table row for every other milestone you measured.
- **Start with the findings right after the table.** Order them by measured saving, the largest first. Each finding starts with a **bold one-sentence claim**, followed by the evidence (the interval, the run, and the timestamps or log lines), a concrete fix, the expected saving (say whether it is measured or estimated), and any side effects that a learner could notice.
- **A race or a wrong state** that the timeline reveals is a finding even when fixing it saves no time. Put it after the findings that do.
- **List refuted hypotheses** under a line like "Measured and ruled out:", with the numbers that refuted them. They save the author from trying them.
- **List open questions** under a line like "To measure next:" when a hypothesis needs a test that you didn't run, and say how to run it.
- Keep the bullets concrete and factual: name the task, unit, script, or Dockerfile step in backticks.
- Follow the general style guides: simple International English, hyphens (never em dashes), no hooks or filler.

After the report, list the runs: the play ID, cold or warm, the ready time, and anything unusual.

## 8. Clean up

Destroy every playground that you started with `labctl playground destroy <play-id>`.
End a challenge attempt, a tutorial, or a lesson with `labctl challenge stop <name>`, `labctl tutorial stop <name>`, or `labctl course stop <course> <lesson>`, and destroy the playground if it lingers.
**Never use `labctl playground stop`** - it only suspends the playground.
