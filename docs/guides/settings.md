---
title: Change settings
---

# Change settings

Set a value with `lazyaria config set`:

```sh
lazyaria config set downloads.dir ~/Videos
```

```text
downloads.dir saved; it takes effect after the daemon restarts
```

The value is saved in lazyaria's database. A setting marked **now** in
[Settings](../reference/settings.md) takes effect right away; one marked
**restart** waits until the daemon starts again. The command tells you
which it is.

## Look at settings

```sh
lazyaria config list            # every key, its value and where it came from
lazyaria config get downloads.dir
lazyaria config keys            # the key names only
lazyaria config list --json     # the same, with types, defaults and help text
```

## Go back to the default

```sh
lazyaria config reset downloads.dir
```

This removes the value you saved with `config set`. The setting then comes
from the config file, or from the default.

## Edit the file

`lazyaria config path` prints where the config file is. `lazyaria config
edit` opens it in your editor, checks it when you close the editor, and
tells a running daemon to read it again. Each section is a TOML table:

```toml
version = 1

[downloads]
dir = "~/Videos"
```

Key bindings and colours can only be changed in the file.

## Environment variables

Any setting can come from an environment variable: `LAZYARIA_` and the key
in capitals, with dots as underscores. `downloads.dir` is
`LAZYARIA_DOWNLOADS_DIR`.

## Which value wins

From weakest to strongest: the default, the config file, an environment
variable, a value saved with `config set`, and a command-line flag such as
`lazyaria daemon --mode`. `config list` shows where each value came from.

## The settings screen

In the [terminal interface](terminal-interface.md#the-settings-screen),
press `,` to see every setting in tabs, change one and see the reason
when a value is refused. It saves like `config set` does.

## Proxies

`network.all_proxy` and `network.no_proxy` set a proxy for every download
and the hosts that skip it. `downloads.user_agent` changes the user agent
lazyaria sends. All are in [Settings](../reference/settings.md).
