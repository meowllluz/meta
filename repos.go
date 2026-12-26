package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// source — откуда берутся рецепты. Пакетный вид: каталог с recipes/*.toml.
type source struct {
	name string // "local" | имя репо
	dir  string
}

// sources в порядке приоритета: сначала локальные рецепты из /etc/meow/recipes
// (они перекрывают репо), затем репозитории из META_REPOS в порядке pm.conf.
func sources(cfg *Config) []source {
	out := []source{{name: "local", dir: confDir}}
	seen := map[string]bool{}
	for _, url := range cfg.MetaRepos {
		n := repoName(url)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, source{name: n, dir: filepath.Join(reposDir(), n)})
	}
	return out
}

func repoName(url string) string {
	u := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(url), "/"), ".git")
	if i := strings.LastIndexAny(u, "/:"); i >= 0 {
		u = u[i+1:]
	}
	return u
}

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func repoCommit(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return ""
	}
	out, err := git("-C", dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

// cmdSync клонирует/обновляет все репозитории из META_REPOS в /var/db/meta/repos.
func cmdSync(cfg *Config) error {
	if err := requireRoot(cfg); err != nil {
		return err
	}
	if len(cfg.MetaRepos) == 0 {
		fmt.Println("META_REPOS is empty in " + configPath())
		return nil
	}
	if err := ensureGit(cfg); err != nil {
		return err
	}
	if err := os.MkdirAll(reposDir(), 0755); err != nil {
		return err
	}
	for _, url := range cfg.MetaRepos {
		name := repoName(url)
		if name == "" {
			fmt.Fprintf(os.Stderr, "meta: skipping %q: cannot derive repo name\n", url)
			continue
		}
		dir := filepath.Join(reposDir(), name)
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			if out, err := git("-C", dir, "pull", "--ff-only", "--quiet"); err != nil {
				fmt.Fprintf(os.Stderr, "meta: %s: pull failed: %v\n%s\n", name, err, out)
				continue
			}
		} else if out, err := git("clone", "--depth", "1", "--quiet", url, dir); err != nil {
			fmt.Fprintf(os.Stderr, "meta: %s: clone failed: %v\n%s\n", name, err, out)
			continue
		} else {
			// успешно
		}
		n := len(recipeNamesIn(dir))
		fmt.Printf("%s: %d recipes (%s)\n", name, n, repoCommit(dir))
	}
	return nil
}

// findRecipe ищет рецепт по имени: local, затем репо из pm.conf по порядку.
func findRecipe(cfg *Config, name string) (*Recipe, error) {
	if strings.ContainsAny(name, "/\\") {
		return nil, fmt.Errorf("bad recipe name: %q", name)
	}
	for _, s := range sources(cfg) {
		p := filepath.Join(s.dir, "recipes", name+".toml")
		if _, err := os.Stat(p); err != nil {
			continue
		}
		r, err := loadRecipeFile(p, name, s.name)
		if err != nil {
			return nil, err
		}
		if s.name != "local" {
			r.Commit = repoCommit(s.dir)
		}
		return r, nil
	}
	return nil, fmt.Errorf("recipe %s not found (run 'meta sync'?)", name)
}

// allRecipes — все видимые рецепты с учётом приоритета (local > репо по порядку).
func allRecipes(cfg *Config) ([]*Recipe, error) {
	var out []*Recipe
	seen := map[string]bool{}
	for _, s := range sources(cfg) {
		for _, n := range recipeNamesIn(s.dir) {
			if seen[n] {
				continue
			}
			seen[n] = true
			p := filepath.Join(s.dir, "recipes", n+".toml")
			r, err := loadRecipeFile(p, n, s.name)
			if err != nil {
				fmt.Fprintf(os.Stderr, "meta: %v\n", err)
				continue
			}
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func cmdSearch(cfg *Config, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: meta search <query>")
	}
	q := strings.ToLower(args[0])
	rs, err := allRecipes(cfg)
	if err != nil {
		return err
	}
	for _, r := range rs {
		if strings.Contains(strings.ToLower(r.Name), q) ||
			strings.Contains(strings.ToLower(r.Pkg.Description), q) {
			fmt.Printf("%s %s [%s] — %s\n", r.Name, r.Pkg.Version, r.Repo, r.Pkg.Description)
		}
	}
	return nil
}

func cmdInfo(cfg *Config, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: meta info <pkg>")
	}
	r, err := findRecipe(cfg, args[0])
	if err != nil {
		return err
	}
	if v := installedMeta(); v != nil {
		if e, ok := v[r.Name]; ok {
			fmt.Printf("installed: %s (%s, %s@%s)\n", e.Version, e.Repo, e.Commit, e.Date)
		}
	}
	fmt.Printf("name: %s\nversion: %s\ntype: %s\nrepo: %s\ncommit: %s\ndescription: %s\nlicense: %s\nhomepage: %s\nmaintainer: %s\n",
		r.Name, r.Pkg.Version, r.Pkg.Type, r.Repo, r.Commit,
		r.Pkg.Description, r.Pkg.License, r.Pkg.Homepage, r.Pkg.Maintainer)
	if len(r.Deps.Build) > 0 {
		fmt.Printf("build deps: %s\n", strings.Join(r.Deps.Build, ", "))
	}
	if len(r.Deps.Run) > 0 {
		fmt.Printf("run deps: %s\n", strings.Join(r.Deps.Run, ", "))
	}
	if r.Clone.Repo != "" {
		fmt.Printf("source: %s @ %s\n", r.Clone.Repo, r.Clone.Ref)
	}
	return nil
}

func cmdShow(cfg *Config, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: meta show <pkg>")
	}
	return showRecipe(cfg, args)
}

func showRecipe(cfg *Config, names []string) error {
	for _, n := range names {
		r, err := findRecipe(cfg, n)
		if err != nil {
			return err
		}
		fmt.Printf("# %s (%s)\n", r.Name, r.Repo)
		os.Stdout.Write(r.Raw)
		if len(r.Raw) > 0 && r.Raw[len(r.Raw)-1] != '\n' {
			fmt.Println()
		}
	}
	return nil
}
