# plugin-init

The kind `init`: the init system that runs the services of a container or of a machine.

## What it provides

- `kind:init` — the form of the service units an init system reads, the directory it reads them from, and
  the command that starts it.

## Use it

The kind is built into charly, so a repository's `charly.yml` names it directly. An `os` names two such
entries: `container` for its containers and `system` for its machines.

```yaml
supervisord:
  init:
    description: supervisord runs the services of a container.
    format: supervisord
    unit_dir: /etc/supervisord.d
    entrypoint: [/usr/bin/supervisord, -n]

systemd:
  init:
    description: systemd runs the services of a machine.
    format: systemd

arch:
  os:
    description: Arch Linux, rolling.
    family: arch
    package_manager: pacman
    init: {container: supervisord, system: systemd}
```

- `description` and `format` are required; `format` is `supervisord` or `systemd`.
- `unit_dir`, optional, is the absolute path of the directory the units are in.
- `entrypoint`, optional, is the command that starts the init system, as a list: the program, then each
  argument.

A candy never names an init system: its services get the one of the `os` they run on. Run
`charly box validate` in the repository's root to check the entry.

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-init/plugin-init/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
