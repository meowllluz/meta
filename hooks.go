package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Долги по кешам — тот же формат и тот же файл, что у meow:
// /var/db/meow/hooks.pending. meta только складывает список, гасит его
// пользователь (`meow autorun`).

type hookState struct {
	Hooks []string `json:"hooks"`
	Kvers []string `json:"kvers,omitempty"`
	Since string   `json:"since,omitempty"`
}

var hookOrder = []string{"ldconfig", "dracut", "ca", "fonts", "udev", "desktop", "gschema", "icons", "mime"}

func hookStatePath() string { return filepath.Join(meowDb, "hooks.pending") }

func appendUnique(list []string, v string) []string {
	for _, s := range list {
		if s == v {
			return list
		}
	}
	return append(list, v)
}

func detectHooks(pkg *Pkg) []string {
	var hooks []string
	add := func(k string) { hooks = appendUnique(hooks, k) }
	switch {
	case strings.HasPrefix(pkg.Pkgname, "font-"),
		strings.HasPrefix(pkg.Pkgname, "ttf-"),
		strings.Contains(pkg.Pkgname, "-font-"):
		add("fonts")
	}
	for path := range pkg.Files {
		switch {
		case strings.HasPrefix(path, "/usr/lib/") && strings.Contains(filepath.Base(path), ".so"):
			add("ldconfig")
		case strings.HasPrefix(path, "/etc/ssl/certs"):
			add("ca")
		case strings.HasPrefix(path, "/usr/lib/udev/rules.d/") && strings.HasSuffix(path, ".rules"):
			add("udev")
		case strings.HasSuffix(path, ".desktop"):
			add("desktop")
		case strings.HasSuffix(path, ".gschema.xml"):
			add("gschema")
		case strings.HasPrefix(path, "/usr/share/icons/"):
			add("icons")
		case strings.HasSuffix(path, ".mime.xml"):
			add("mime")
		}
	}
	return hooks
}

func recordHooks(pkg *Pkg) {
	hooks := detectHooks(pkg)
	if len(hooks) == 0 {
		return
	}
	st := &hookState{}
	if data, err := os.ReadFile(hookStatePath()); err == nil {
		_ = json.Unmarshal(data, st)
	}
	for _, h := range hooks {
		st.Hooks = appendUnique(st.Hooks, h)
	}
	if st.Since == "" {
		st.Since = nowRfc()
	}
	var ordered []string
	for _, k := range hookOrder {
		for _, h := range st.Hooks {
			if h == k {
				ordered = append(ordered, h)
				break
			}
		}
	}
	st.Hooks = ordered
	if data, err := json.MarshalIndent(st, "", "  "); err == nil {
		_ = atomicWrite(hookStatePath(), data)
	}
}
