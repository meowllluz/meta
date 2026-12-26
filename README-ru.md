# meta — рецепты для Meow Linux

`meta` — слой рецептов Meow Linux: сборка и установка пакетов, которых нет в
репозиториях Void, по TOML-рецептам. По духу AUR, но на TOML и без сборочного сервера.

```
meta sync                  # клонировать/обновить репозитории рецептов из META_REPOS
meta search <query>        # найти рецепт
meta info <pkg>            # метаданные (версия, репо, коммит, зависимости)
meta show <pkg>            # напечатать рецепт как есть (то же, что install --show)
meta install <pkg>         # собрать и установить
meta remove <pkg>          # удалить (через meow remove)
meta upgrade               # пересобрать установленные, если в рецепте версия новее
meta list                  # что установлено через meta
```

Флаги: `-y` (без подтверждения), `--keep` (оставить каталог сборки в /tmp),
`--autoremove` (заодно удалить сирот через `meow remove --orphans`), `--show`
(показать рецепт и выйти).

`meta --root <path> <cmd>` работает по alt-root, как у meow.

## Настройка

Общий с meow конфиг: `/etc/meow/pm.conf`

```
META_REPOS=https://github.com/meowllluz/meta-base,https://example.org/other-recipes
```

Репозитории клонируются в `/var/db/meta/repos/<имя>/`. Рецепты ищутся сначала в
`/etc/meow/recipes/*.toml` (локальные, git не нужен), затем в каждом репозитории
из `META_REPOS` по порядку.

## Как это работает

1. **deps** — `deps.build` и `deps.run` ставятся первыми: через другой рецепт meta,
   если он есть, иначе через `meow install --dep` (пакет помечается как зависимость,
   чтобы `--autoremove` / `meow remove --orphans` потом его подчистили).
2. **pre → clone → build → post** — shell-команды из рецепта во временном каталоге.
   После clone есть `$SRCDIR`; файлы рецепт кладёт в `$DESTDIR`.
3. **install** — meta обходит `$DESTDIR`, переносит файлы в `/` и пишет пакет в базу
   meow (`/var/db/meow`) с пометками `origin: meta`, `meta_repo`, `meta_commit`.
   Существующие отличающиеся файлы в `/etc` не перезаписываются: новый ложится как
   `*.meow-new` (как у meow).
4. Замок `/var/db/meow/lock` берётся только на запись в базу, поэтому внутри
   рецепта можно звать `meow` без дедлока.

`meta remove` делегирует удаление файлов `meow remove` — чистка, `.meow-save` и
сервисы работают одинаково.

Состояние (версия, репо, коммит) лежит в `/var/db/meta/installed.json`.

## Формат рецепта (TOML)

```toml
[pkg]
name = "hello"            # должно совпадать с именем файла (recipes/hello.toml)
version = "0.1.0"
description = "…"
license = "MIT"
homepage = "https://…"
maintainer = "…"
type = "pkg"              # pkg | dots

[deps]
build = ["gcc"]           # ставятся до сборки
run = []                  # записываются в run_depends

[clone]
repo = "https://github.com/…/hello"
ref = "v0.1.0"            # тег, ветка или коммит
subdir = ""               # подкаталог с исходниками, если не корень

[pre]
commands = []

[build]
commands = ["make"]

[post]
commands = ['install -Dm755 hello "$DESTDIR/usr/bin/hello"']
```

Стадии — массивы shell-команд (`sh -ec`, ошибка останавливает стадию).
Переменные: `$DESTDIR` (стейджинг), `$SRCDIR` / `$BUILDDIR` (рабочий каталог),
`$PKG`, `$VER`, `$META_TMP`, `$USER_HOME` (дом обычного пользователя, не `/root`,
даже под doas — удобно для дотсов).

## О проекте

Проект одного человека. Большую часть Go-кода пишет ИИ-агент по текстовому описанию
того, как всё должно работать. GPL-2.0.

*by AI agent
