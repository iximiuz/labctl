# iximiuz Labs control - Start Remote microVM Playgrounds From The Command Line

This is a command-line client for [iximiuz Labs](https://labs.iximiuz.com).
You can use it to start and access Linux, Docker, Kubernetes, networking, and other types of DevOps playgrounds.
Playgrounds are ephemeral, disposable, and secure enough for most learning, experimentation, and research use cases.

Some popular playgrounds:

- [ubuntu](https://labs.iximiuz.com/playgrounds/ubuntu) - A vanilla Ubuntu server.
- [k3s](https://labs.iximiuz.com/playgrounds/k3s) - A multi-node K3s cluster with a load balancer, Helm, and more.
- [docker](https://labs.iximiuz.com/playgrounds/docker) - A Linux server with Docker engine pre-installed.
- [podman](https://labs.iximiuz.com/playgrounds/podman) - A Linux server with Podman, a daemonless Docker alternative.
- [mini-lan-ubuntu](https://labs.iximiuz.com/playgrounds/mini-lan-ubuntu) - Four refined Ubuntu VMs connected into a single network.
- [k8s-client-go](https://labs.iximiuz.com/playgrounds/k8s-client-go) - Mini-programs demonstrating Kubernetes client-go usage.
- [golang](https://labs.iximiuz.com/playgrounds/golang) - A fresh Go version and a loaded VS Code (or Vim) is all you need.

See the full list of playgrounds at [labs.iximiuz.com/playgrounds](https://labs.iximiuz.com/playgrounds).

## 🎬 Getting started

Check out this short recording on YouTube to get started:

<div align="center">
  <a target="_blank" href="https://youtu.be/7JOY9YpF8f0"><img src="https://img.youtube.com/vi/7JOY9YpF8f0/0.jpg" alt="Getting started with labctl"></a>
</div>

## Installation

The command below will download the latest release to `~/.iximiuz/labctl/bin`, adding it to your PATH.

```sh
curl -sf https://labs.iximiuz.com/cli/install.sh | sh
```

`labctl` is also available via Homebrew on macOS and Linux:

```sh
brew install labctl
```

Or via [mise](https://mise.jdx.dev/) (installs the binary from GitHub releases):

```sh
mise use -g github:iximiuz/labctl
```

## Usage

### Authentication

First, you need to authenticate the CLI session with iximiuz Labs.
The command below will open a browser page with a one-time use URL.

```sh
labctl auth login
```

If you need to connect an AI tool to the [Labs MCP server](https://labs.iximiuz.com/labs-mcp)
from a remote VM or sandbox (where the browser-based OAuth flow isn't an option),
mint a long-lived access token instead:

```sh
labctl auth token
```

The token is printed once and can be revoked at any time in Account -> Connected apps.
Use `labctl auth token -q` to print just the token (handy for command substitution),
`--scope` to narrow down the granted permissions, and `--expires-in` to set the lifetime in days.

### Reading feedback on authored content

Pass the content kind and name or URL to read all of its feedback threads and messages:

```sh
labctl content feedback challenge graphql-vuln-lab-ca696b14
labctl content feedback challenge 'https://labs.iximiuz.com/challenges/graphql-vuln-lab-ca696b14?feedback' --output json
```

The default output is YAML. The command uses your authenticated CLI session and requires author access to the content.

### Starting playgrounds

Once you have authenticated, you can start a new playground with a simple:

```sh
labctl playground start docker
```

You can also automatically **open the playground in a browser** with:

```sh
labctl playground start k3s --open
```

...or **SSH into the playground's machine** with:

```sh
labctl playground start ubuntu-24-04 --ssh
```

### Opening a playground in a browser

Any playground run, running or stopped, can be opened in a browser by its ID or title with:

```sh
labctl playground open <playground-id|title>
```

The command also prints the playground URL to stdout (use `-q` to print only the URL),
and if it can't open the browser automatically, it warns you and shows the URL to open manually.

### SSH into a playground

Once you have started a playground, you can access it with:

```sh
labctl ssh <playground-id>
```

...or run a one-off command with:

```sh
labctl ssh <playground-id> -- ls -la /
```

### Using IDE (VS Code, Cursor, Windsurf, JetBrains) to access playgrounds

The `labctl ide` command opens a playground directly in your local IDE:

```sh
# Start a playground and open it in Cursor
PLAY_ID=$(labctl playground start golang)
labctl ide cursor $PLAY_ID
```

You can also clone one or more Git repositories into the playground:

```sh
labctl ide code $PLAY_ID --repo https://github.com/user/repo

# or

labctl ide code $PLAY_ID --workdir projects --repo https://github.com/foo/bar --repo https://github.com/baz/qux
```

[**INSECURE**] For private repositories, use `--forward-agent` to forward your local SSH keys:

```sh
labctl ide code $PLAY_ID --forward-agent --repo git@github.com:user/private-repo
```

To open a playground in a JetBrains IDE (IntelliJ IDEA, GoLand, PyCharm, and others),
install [JetBrains Toolbox](https://www.jetbrains.com/toolbox-app/) and use `jetbrains`:

```sh
labctl ide jetbrains $PLAY_ID
```

The command opens a Toolbox link. Confirm the connection in Toolbox.
The first time you connect to a playground, no IDE is installed on it yet:
choose one under **Install a tool**, and Toolbox installs the IDE backend on the playground.
Your local IDE then connects to it as a client.
The backend needs at least 4 vCPUs and 8 GB of RAM, so use a playground that is large enough (for example, `golang`).

> [!NOTE]
> In testing with IntelliJ IDEA 2026.3, the first remote session reset the local IDE theme and editor color scheme.
> If this happens, restore them in **Settings | Appearance & Behavior | Appearance** and **Settings | Editor | Color Scheme**.

Alternatively, you can use `labctl ssh-proxy` to start a raw SSH proxy and connect manually:

```sh
labctl ssh-proxy <playground-id>
```

After adding the suggested SSH config entries to your `~/.ssh/config`,
you'll be able to develop right on the playground machine using the [Visual Studio Code Remote - SSH extension](https://code.visualstudio.com/docs/remote/ssh) or its JetBrains counterpart.
Check out this [short recording on YouTube](https://youtu.be/wah_yLoYk0M) demonstrating the use case.

### Sharing the playground access with a web terminal

You can share the playground access with others by sending them a URL to an exposed web terminal session:

```sh
labctl expose shell <playground-id> --public
```

### Exposing HTTP(s) services running in the playground

You can expose HTTP(s) services running in the playground to the public internet with:

```sh
labctl expose port <playground-id> <port>
```

Example:

```sh
# Start a new Docker playground
PLAYGROUND_ID=$(labctl playground start -q docker)

# Run a container that listens on port 8080
labctl ssh $PLAYGROUND_ID -- docker run -p 8080:80 -d nginx:alpine

# Expose port 8080 to the internet
labctl expose port $PLAYGROUND_ID 8080 --open
```

The `labctl expose port` command supports a number of options to enable/disable HTTPS,
set the Host header and path overrides, and control the URL access.

### Port forwarding

You can securely expose any service (HTTP, TCP, UDP, etc) running in the playground to your local machine with:

```sh
labctl port-forward <playground-id> -L <local-port>:<remote-port>
```

You can also expose locally running services to the playground using **remote port forwarding** (via SSH):

```sh
labctl ssh-proxy --address <local-proxy-address> <playground-id>

ssh -i ~/.ssh/iximiuz_labs_user \
  -R <remote-host>:<remote-port>:<local-host>:<local-port> \
  ssh://root@<local-proxy-address>
```

### Listing, stopping, restarting, and destroying playgrounds

You can list recent playgrounds with:

```sh
labctl playground list
```

And stop a running playground with:

```sh
labctl playground stop <playground-id>
```

Stopping a playground shuts down its virtual machines, preserving the playground state and the VM disks in a remote storage.
You can restart a stopped playground later on using the following command:

```sh
labctl playground restart <playground-id>
```

To dispose of a running or stopped playground, completely erasing its data, use the `labctl destroy` command:

```sh
labctl playground destroy <playground-id>
```

### Bare VMs

A bare VM is a firmware-booted VM with nothing of the platform inside: you install an OS from an ISO or boot a ready system disk image, and get to it through its serial console (or SSH, once it runs a server).

```sh
labctl vm images                       # the installers and system disk images to choose from
labctl vm create debian-13 --disk-size 40GiB
labctl vm start <vm-id>                # prints the ID of the VM's run - a playground run
labctl console <playground-id>         # attach to the VM's serial console (Ctrl+] detaches)
labctl playground machine start-installer <playground-id> vm-01
labctl playground machine start-installer <playground-id> vm-01 --reboot \
  --kernel-args "auto=true priority=critical url=http://<host>/preseed.cfg"   # an unattended installation
labctl vm stop <vm-id>
labctl vm list
```

Once the VM's system runs an SSH server, `labctl ssh`, `labctl ssh-proxy`, and `labctl port-forward` work with it, too.
The SSH keys of a bare VM are yours to manage: authorize a public key in the guest, and pass its private half with `-i`
(the default is labctl's own key, `~/.ssh/iximiuz_labs_user` - with it authorized in the VM, `labctl cp` and `labctl ide` work as well):

```sh
labctl ssh <playground-id> -u root -i ~/.ssh/id_ed25519
labctl ssh-proxy <playground-id> --user root -i ~/.ssh/id_ed25519
labctl port-forward <playground-id> -L 8080:80   # to a port the VM listens on at its own address
labctl port-forward <playground-id> -u root -i ~/.ssh/id_ed25519 -R 9090:127.0.0.1:3000   # through the VM's SSH server
```

### Skills for AI agents

`labctl` ships skills and rules that teach AI agents to use `labctl`:
to start, inspect, and destroy playgrounds, and to create, push, and debug content (challenges, tutorials, courses, skill paths, and Shell Gyms).
Install them into the current project for the agents you use:

```sh
labctl skills install --agent claude
```

The skills go to `.claude/skills/` (Claude Code) and `.agents/skills/` (the other agents).
The rules are written in each agent's own format - `.claude/rules/`, `.cursor/rules/`, `.github/instructions/`, or `.agents/rules/` -
and for the agents that read only `AGENTS.md` (or `GEMINI.md`), `labctl` adds a section to that file that lists the rules.

The authoring bundle assumes a content repository with the `challenges/`, `tutorials/`, `courses/`, `skill-paths/`, and `shell-gyms/` folders at its root.
To get only the playground skills for all your projects, install them into your home directory:

```sh
labctl skills install playgrounds --user --agent codex
```

The skills are versioned with `labctl` - run `labctl skills install` again after upgrading `labctl` to update them.

Use `labctl skills list` to see what is installed, `labctl skills show <name>` to print a skill or a rule, and `labctl skills uninstall` to remove them (all of them, some bundles, or `--agent <name>`).
The sources live in the [skills/](skills/) folder.

### Signing out and deleting the CLI

You can sign out and delete the CLI session with:

```sh
labctl auth logout
```

To uninstall the CLI, just remove the `~/.iximiuz/labctl` directory.

## License

APACHE-2.0
