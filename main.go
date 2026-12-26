package main

import (
	"errors"
	"fmt"
	"os"
)

const metaVersion = "0.3.0"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		return
	}
	var cmd string
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--root" {
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "meta: --root requires a path")
				os.Exit(1)
			}
			rootDir = args[i+1]
			i++
			continue
		}
		if cmd == "" {
			cmd = a
		} else {
			rest = append(rest, a)
		}
	}
	if cmd == "" || cmd == "-h" || cmd == "--help" || cmd == "help" {
		usage()
		return
	}
	initPaths()
	cfg, err := loadConfig(configPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "meta:", err)
		os.Exit(1)
	}
	if err := dispatch(cfg, cmd, rest); err != nil {
		if errors.Is(err, errSilent) {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "meta:", err)
		os.Exit(1)
	}
}

var errSilent = errors.New("silent")

func dispatch(cfg *Config, cmd string, args []string) error {
	switch cmd {
	case "sync":
		return cmdSync(cfg)
	case "search":
		return cmdSearch(cfg, args)
	case "info":
		return cmdInfo(cfg, args)
	case "show":
		return cmdShow(cfg, args)
	case "install":
		return cmdInstall(cfg, args)
	case "remove":
		return cmdRemove(cfg, args)
	case "upgrade":
		return cmdUpgrade(cfg, args)
	case "list":
		return cmdList(cfg)
	case "version":
		fmt.Println("meta " + metaVersion)
		return nil
	}
	return fmt.Errorf("unknown command: %s", cmd)
}

func usage() {
	fmt.Print(`usage:
	meta [--root <path>] <command> [args]

	commands:
	sync                     clone/update recipe repositories (META_REPOS in pm.conf)
	search <query>           search recipes by name or description
	info <pkg>               show recipe metadata
	show <pkg>               print the recipe (same as install --show)
	install [оpts] <pkg>     build and install a recipe
	    -y                   no confirmation
	    --show               print the recipe and exit
	    --keep               keep the build dir in /tmp after a failure
	    --autoremove         remove orphaned dependencies after install
	remove [opts] <pkg>      remove a meta package (via meow)
	    -y
	    --autoremove         remove orphaned dependencies
	upgrade [opts] [pkg...]  rebuild installed meta packages with newer recipe versions
	    -y
	list                     list installed meta packages
	version                  print version

	--root <path>  operate on an alt-root (for tests)

recipes are looked up in /etc/meow/recipes first, then in each repository
from META_REPOS (pm.conf), in order.
`)
}
