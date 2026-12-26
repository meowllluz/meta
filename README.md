# meta — recipes for Meow Linux

`meta` is the recipe layer of Meow Linux: build and install packages that are
not in the Void repos, straight from TOML recipes. AUR-like, but TOML and without
a build server.

```
meta sync                  # clone/update recipe repositories listed in META_REPOS
meta search <query>        # find a recipe
meta info <pkg>            # metadata (version, repo, commit, deps)
meta show <pkg>            # print the recipe verbatim (same as install --show)
meta install <pkg>         # build and install
meta remove <pkg>          # remove (delegates to meow remove)
meta upgrade               # rebuild installed recipes with newer versions
meta list                  # what was installed through meta
```

Flags: `-y` (no prompt), `--keep` (keep the build dir in /tmp), `--autoremove`
(also remove orphaned dependencies via `meow remove --orphans`), `--show`
(print the recipe and exit).

`meta --root <path> <cmd>` works on an alt-root, like meow.

## Configuration

Shared with meow: `/etc/meow/pm.conf`

```
META_REPOS=https://github.com/meowllluz/meta-base,https://example.org/other-recipes
```

Repositories are cloned into `/var/db/meta/repos/<name>/`. Recipes are looked up
in `/etc/meow/recipes/*.toml` first (local overrides, no git needed), then in each
repository in `META_REPOS` order.

## How it works

1. **deps** — `deps.build` and `deps.run` are installed first: through another meta
   recipe if one exists, otherwise through `meow install --dep` (marked as a
   dependency, so `--autoremove` / `meow remove --orphans` can clean them up later).
2. **pre → clone → build → post** — shell commands from the recipe, in a temp dir.
   The clone gives `$SRCDIR`; the recipe puts files into `$DESTDIR`.
3. **install** — meta walks `$DESTDIR`, moves files into `/`, and writes the package
   into meow's database (`/var/db/meow`) with `origin: meta`, `meta_repo`, `meta_commit`.
   Existing different `/etc` files are never overwritten: the new one lands as
   `*.meow-new` (same as meow).
4. The shared `/var/db/meow/lock` is taken only around the database write, so
   `meow` can be called inside a recipe without deadlocking.

`meta remove` delegates file removal to `meow remove`, so cleanup, `.meow-save` and
service handling are the same.

Recipe state (version, repo, commit) lives in `/var/db/meta/installed.json`.

## Recipe format (TOML)

```toml
[pkg]
name = "hello"            # must match the file name (recipes/hello.toml)
version = "0.1.0"
description = "…"
license = "MIT"
homepage = "https://…"
maintainer = "…"
type = "pkg"              # pkg | dots

[deps]
build = ["gcc"]           # installed before the build
run = []                  # recorded as run_depends

[clone]
repo = "https://github.com/…/hello"
ref = "v0.1.0"            # tag, branch or commit
subdir = ""               # sources are here if not at repo root

[pre]
commands = []

[build]
commands = ["make"]

[post]
commands = ['install -Dm755 hello "$DESTDIR/usr/bin/hello"']
```

Stages are arrays of shell commands (`sh -ec`, so a failing command stops the stage).
Environment: `$DESTDIR` (staging root), `$SRCDIR` / `$BUILDDIR` (working dir),
`$PKG`, `$VER`, `$META_TMP`, `$USER_HOME` (the invoking user's home, not `/root`,
even under doas — handy for dotfile recipes).

## About

One person's project. Most of the Go code is written by an AI agent from a text
description of the intended behaviour. GPL-2.0.

*by AI agent
