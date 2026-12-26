package main

import (
	"fmt"
	"os"
)

func cmdRemove(cfg *Config, args []string) error {
	auto := false
	autoremove := false
	var names []string
	for _, a := range args {
		switch a {
		case "-y":
			auto = true
		case "--autoremove":
			autoremove = true
		default:
			names = append(names, a)
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("usage: meta remove [-y] [--autoremove] <pkg>...")
	}
	if err := requireRoot(cfg); err != nil {
		return err
	}
	st, err := readState()
	if err != nil {
		return err
	}
	for _, n := range names {
		if _, ok := st.Installed[n]; !ok {
			return fmt.Errorf("%s не установлен через meta", n)
		}
	}
	if !auto && !confirm("removed", names) {
		fmt.Println("aborted")
		return nil
	}
	for _, n := range names {
		if err := runMeow(cfg, "remove", "-y", n); err != nil {
			return fmt.Errorf("meow remove %s: %w", n, err)
		}
		delete(st.Installed, n)
	}
	if err := writeState(st); err != nil {
		return err
	}
	if autoremove {
		return runMeow(cfg, "remove", "-y", "--orphans")
	}
	return nil
}

func cmdUpgrade(cfg *Config, args []string) error {
	auto := false
	var only []string
	for _, a := range args {
		if a == "-y" {
			auto = true
		} else {
			only = append(only, a)
		}
	}
	if err := requireRoot(cfg); err != nil {
		return err
	}
	st, err := readState()
	if err != nil {
		return err
	}
	var todo []string
	for name, e := range st.Installed {
		if len(only) > 0 && !containsStr(only, name) {
			continue
		}
		r, err := findRecipe(cfg, name)
		if err != nil {
			fmt.Fprintf(os.Stderr, "meta: %s: %v\n", name, err)
			continue
		}
		if CompareVersions(r.Pkg.Version, e.Version) > 0 {
			fmt.Printf("%s: %s → %s\n", name, e.Version, r.Pkg.Version)
			todo = append(todo, name)
		}
	}
	if len(todo) == 0 {
		fmt.Println("nothing to upgrade")
		return nil
	}
	sortStrings(todo)
	if !auto && !confirm("upgraded", todo) {
		fmt.Println("aborted")
		return nil
	}
	seen := map[string]bool{}
	for _, n := range todo {
		if err := installRecipe(cfg, n, installOpts{seen: seen}); err != nil {
			return err
		}
	}
	return nil
}

func containsStr(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
