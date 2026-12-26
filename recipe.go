package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Recipe — рецепт из meta-base: как собрать и поставить пакет.
// Стадии идут по порядку: pre → clone → build → (meta ставит $DESTDIR) → post.
type Recipe struct {
	Pkg   RecipePkg   `toml:"pkg"`
	Deps  RecipeDeps  `toml:"deps"`
	Clone RecipeClone `toml:"clone"`
	Pre   RecipeStage `toml:"pre"`
	Build RecipeStage `toml:"build"`
	Post  RecipeStage `toml:"post"`

	// служебное, не из файла
	Name   string `toml:"-"`
	Repo   string `toml:"-"` // имя источника: "local" или имя репо
	Path   string `toml:"-"`
	Raw    []byte `toml:"-"`
	Commit string `toml:"-"`
}

type RecipePkg struct {
	Name        string `toml:"name"`
	Version     string `toml:"version"`
	Description string `toml:"description"`
	License     string `toml:"license"`
	Homepage    string `toml:"homepage"`
	Maintainer  string `toml:"maintainer"`
	Type        string `toml:"type"` // pkg (по умолчанию) | dots
}

type RecipeDeps struct {
	Build []string `toml:"build"`
	Run   []string `toml:"run"`
}

type RecipeClone struct {
	Repo   string `toml:"repo"`
	Ref    string `toml:"ref"`    // тег, ветка или коммит; пусто = ветка по умолчанию
	Subdir string `toml:"subdir"` // подкаталог внутри репо, если исходники не в корне
}

type RecipeStage struct {
	Commands []string `toml:"commands"`
}

func parseRecipe(data []byte, name, repo, path string) (*Recipe, error) {
	var r Recipe
	d := toml.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if r.Pkg.Name == "" {
		r.Pkg.Name = name
	}
	if r.Pkg.Name != name {
		return nil, fmt.Errorf("%s: pkg.name=%q не совпадает с именем файла %q", path, r.Pkg.Name, name)
	}
	if r.Pkg.Version == "" {
		return nil, fmt.Errorf("%s: нет pkg.version", path)
	}
	if r.Pkg.Type == "" {
		r.Pkg.Type = "pkg"
	}
	switch r.Pkg.Type {
	case "pkg", "dots":
	default:
		return nil, fmt.Errorf("%s: неизвестный pkg.type %q (pkg | dots)", path, r.Pkg.Type)
	}
	r.Name, r.Repo, r.Path, r.Raw = name, repo, path, data
	return &r, nil
}

func loadRecipeFile(path, name, repo string) (*Recipe, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseRecipe(data, name, repo, path)
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// recipeNamesIn перечисляет имена рецептов в каталоге <dir>/recipes.
func recipeNamesIn(dir string) []string {
	ents, err := os.ReadDir(filepath.Join(dir, "recipes"))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".toml") || strings.HasPrefix(n, "_") {
			continue
		}
		names = append(names, strings.TrimSuffix(n, ".toml"))
	}
	return names
}
