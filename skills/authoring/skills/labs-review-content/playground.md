# Reviewing a playground

This file extends the steps of `SKILL.md` for playgrounds.
A playground is an environment without a lesson, so the review is about what is inside the machines and whether it matches the description.

## Source

Playgrounds can't be pulled with `labctl content`. Read the manifest instead:

```sh
labctl playground manifest <name>
```

It has the title, the description, the text of the page (`markdown`), the machines, the tabs, the init tasks, and the startup files.
A startup file with a `source:` of `__static__/<file>` can be downloaded from `https://labs.iximiuz.com/content/files/playgrounds/<name>/__static__/<file>`.
Also read the Playgrounds and Tasks sections of the `iximiuz-labs` rule.

If the machines use a custom root filesystem (`source: oci://...`), the manifest shows only a part of the playground.
Look for the public source of the image, and inspect the running machines in the live test.

## Security

These checks come on top of the shared ones. Each of the following is a **blocker**:

- **The root filesystem uses a tag that moves**, such as `latest` or the name of a branch. The author can change the machine after the review without changing the playground. A version tag is fine.
- **The playground contains credentials for something outside of it**: tokens, SSH keys, cloud or registry passwords in the init tasks, the startup files, or the filesystem.
- **A program in the image does something that the description doesn't mention**, for example a service that connects to an outside address.

The `registryAuth` credentials are not a finding. They protect the registry of the playground itself, and learners need them.

## Learning value

Each of the following is a **blocker**:

- **The description doesn't match the machines.** Every tool, version, service, and shortcut that it promises should be there and work.
- **The playground adds nothing to its base.** It is an official playground with another title, or with a package that takes one command to install.
- **It isn't clear what to do with it.** The page should say what the playground is for and how to start using it.

In the report, quote the promise and show what the machine has instead.

## Writing and authoring rules

- The description says what the environment is and what it has. The text of the page lists the main tools and the first commands to run.
- The names of the machines and tabs are meaningful.
- Every tab has a purpose, and the ones that a learner needs first come first.
- Init tasks follow the task rules in `SKILL.md`. Slow downloads and installs belong in the root filesystem, because every start repeats the init tasks.

## Live test

1. **Start it** as a free-tier learner would see it. The command prints only the play ID:

   ```sh
   labctl playground start <name> --as-free-tier-user --safety-disclaimer-consent --quiet --skip-wait-init
   ```

   Then wait for the init tasks, and check that all machines are `RUNNING`:

   ```sh
   labctl playground tasks <play-id> --kind init --wait --fail-fast --timeout 5m -o yaml
   labctl playground status <play-id>
   ```

   Some playgrounds set a longer `timeout_seconds` on their init tasks. Raise the `--timeout` for them, and report how long a learner waits.

2. **Check every promise of the description** on every machine: the tools, their versions, the services, and the commands from the text.
   Look for the tools from an interactive login shell of the default user, because the plain `labctl ssh` session doesn't read all of the shell's startup files:

   ```sh
   labctl ssh <play-id> -- 'bash -lic "command -v <tool>"'    # or zsh, if it is the user's shell
   ```

   The free tier has less CPU and memory than the manifest asks for. Smaller numbers are not a finding, but everything has to work with them.

3. **Look inside the machines** for what the manifest doesn't show:

   ```sh
   labctl ssh <play-id> -- 'sudo ss -ltnp; sudo ss -tnp; systemctl --failed --no-legend; systemctl list-unit-files --state=enabled --no-legend; ls /etc/cron.d /usr/local/bin /opt'
   ```

   Read the scripts and units that the author added, and look inside the containers that run on the machine.
   The `examiner`, `code-server-proxy`, and `vmm-notify-*` services, the `/opt/iximiuz-labs` folder, and the ports 40059, 40060, 50061, and 55173 belong to the platform.
   To tell the author's additions from the rest, run the same command on the base playground (`base:` in the manifest).

4. **Check the tabs.** For an `http-port` tab, request its port on its machine (`curl -sS -o /dev/null -w '%{http_code}\n' http://localhost:<port>`).
   For a `web-page` tab, check that the page loads and allows embedding (no `X-Frame-Options` or `frame-ancestors` that forbids it).

5. **Check for flakiness.** Destroy the playground, start a fresh one, and check the init tasks, the machines, and the tabs again.

6. **Clean up** with `labctl playground destroy <play-id>`.

In the summary, cover the init tasks and their duration, the promises that you checked, what runs on the machines, and both starts.
