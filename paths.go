package main

import (
	"path/filepath"
)

// Пути. rootDir пуст — реальная система; иначе alt-root (--root <path>),
// как у meow: удобно тестировать установку, не трогая хост.
var (
	rootDir  string
	dbDir    string // /var/db/meta   — состояние meta
	meowDb   string // /var/db/meow   — общая с meow база пакетов
	confDir  string // /etc/meow      — pm.conf и локальные рецепты
	cacheDir string // /var/cache/meta
)

func initPaths() {
	prefix := func(p string) string {
		if rootDir == "" {
			return p
		}
		return filepath.Join(rootDir, p)
	}
	dbDir = prefix("/var/db/meta")
	meowDb = prefix("/var/db/meow")
	confDir = prefix("/etc/meow")
	cacheDir = prefix("/var/cache/meta")
}

// rootJoin подставляет rootDir к логическому пути («/usr/bin/x» → «<root>/usr/bin/x»).
func rootJoin(p string) string {
	if rootDir == "" {
		return p
	}
	return filepath.Join(rootDir, p)
}

func reposDir() string        { return filepath.Join(dbDir, "repos") }
func localRecipesDir() string { return filepath.Join(confDir, "recipes") }
func statePath() string       { return filepath.Join(dbDir, "installed.json") }
func configPath() string      { return filepath.Join(confDir, "pm.conf") }
func logPath() string         { return rootJoin("/var/log/meta.log") }
