package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const helloRecipe = `
[pkg]
name = "hello"
version = "0.1.0"
description = "test recipe"
license = "MIT"
type = "dots"

[post]
commands = [
  'mkdir -p "$DESTDIR/usr/share/hello" && echo hi > "$DESTDIR/usr/share/hello/hello.txt"',
]
`

func writeRecipe(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "recipes"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "recipes", name+".toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func setupRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	old := rootDir
	rootDir = root
	initPaths()
	t.Cleanup(func() { rootDir = old; initPaths() })
	return root
}

func TestParseRecipe(t *testing.T) {
	r, err := parseRecipe([]byte(helloRecipe), "hello", "local", "hello.toml")
	if err != nil {
		t.Fatal(err)
	}
	if r.Pkg.Name != "hello" || r.Pkg.Version != "0.1.0" || r.Pkg.Type != "dots" {
		t.Fatalf("unexpected: %+v", r.Pkg)
	}
	if len(r.Post.Commands) != 1 {
		t.Fatalf("post commands: %v", r.Post.Commands)
	}

	if _, err := parseRecipe([]byte(helloRecipe), "other", "local", "x.toml"); err == nil {
		t.Fatal("name mismatch must fail")
	}
	if _, err := parseRecipe([]byte("[pkg]\nname=\"x\"\n"), "x", "local", "x.toml"); err == nil {
		t.Fatal("missing version must fail")
	}
	if _, err := parseRecipe([]byte("[pkg]\nversion=\"1\"\ntypo=1\n"), "x", "local", "x.toml"); err == nil {
		t.Fatal("unknown field must fail")
	}
}

func TestInstallFlow(t *testing.T) {
	root := setupRoot(t)
	cfg := &Config{Arch: "x86_64"}
	writeRecipe(t, confDir, "hello", helloRecipe)

	if err := installRecipe(cfg, "hello", installOpts{seen: map[string]bool{}}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "usr/share/hello/hello.txt"))
	if err != nil || strings.TrimSpace(string(got)) != "hi" {
		t.Fatalf("file not installed: %v %q", err, got)
	}
	pkg, err := readPkg("hello")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Origin != "meta" || pkg.MetaRepo != "local" || pkg.Version != "0.1.0" {
		t.Fatalf("pkg fields: %+v", pkg)
	}
	if _, ok := pkg.Files["/usr/share/hello/hello.txt"]; !ok {
		t.Fatalf("files: %v", pkg.Files)
	}
	st, err := readState()
	if err != nil || st.Installed["hello"].Version != "0.1.0" {
		t.Fatalf("state: %+v %v", st, err)
	}
	// повторная установка — отказ
	if err := installRecipe(cfg, "hello", installOpts{seen: map[string]bool{}}); err == nil {
		t.Fatal("reinstall must fail")
	}
}

func TestEtcConflict(t *testing.T) {
	root := setupRoot(t)
	cfg := &Config{Arch: "x86_64"}
	writeRecipe(t, confDir, "conf", `
[pkg]
version = "1"
[post]
commands = ['mkdir -p "$DESTDIR/etc" && echo new > "$DESTDIR/etc/app.conf"']
`)
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc/app.conf"), []byte("user\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := installRecipe(cfg, "conf", installOpts{seen: map[string]bool{}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "etc/app.conf")); strings.TrimSpace(string(got)) != "user" {
		t.Fatalf("user file overwritten: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "etc/app.conf.meow-new")); strings.TrimSpace(string(got)) != "new" {
		t.Fatalf("no .meow-new: %q", got)
	}
}

func TestLocalOverridesRepo(t *testing.T) {
	root := setupRoot(t)
	cfg := &Config{MetaRepos: []string{"https://example.org/meta-base.git"}, Arch: "x86_64"}
	// репо-клон лежит в /var/db/meta/repos/meta-base
	writeRecipe(t, filepath.Join(root, "var/db/meta/repos/meta-base"), "x", "[pkg]\nversion = \"1.0\"\n")
	writeRecipe(t, confDir, "x", "[pkg]\nversion = \"2.0\"\n")

	r, err := findRecipe(cfg, "x")
	if err != nil {
		t.Fatal(err)
	}
	if r.Pkg.Version != "2.0" || r.Repo != "local" {
		t.Fatalf("local must win: %+v %s", r.Pkg, r.Repo)
	}
	// а то, чего локально нет, берётся из репо
	writeRecipe(t, filepath.Join(root, "var/db/meta/repos/meta-base"), "y", "[pkg]\nversion = \"1.5\"\n")
	r, err = findRecipe(cfg, "y")
	if err != nil {
		t.Fatal(err)
	}
	if r.Repo != "meta-base" || r.Pkg.Version != "1.5" {
		t.Fatalf("repo recipe: %+v %s", r.Pkg, r.Repo)
	}
}

func TestRepoName(t *testing.T) {
	cases := map[string]string{
		"https://github.com/meowllluz/meta-base":     "meta-base",
		"https://github.com/meowllluz/meta-base.git": "meta-base",
		"https://github.com/meowllluz/meta-base/":    "meta-base",
		"/home/llluz/src/meta-base":                  "meta-base",
	}
	for in, want := range cases {
		if got := repoName(in); got != want {
			t.Errorf("repoName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConfigParse(t *testing.T) {
	root := setupRoot(t)
	conf := filepath.Join(root, "etc/meow/pm.conf")
	os.MkdirAll(filepath.Dir(conf), 0755)
	os.WriteFile(conf, []byte(`# comment
REPO_MAIN=https://repo.example
META_REPOS=https://github.com/meowllluz/meta-base, https://github.com/other/meta-extra.git
ESCALATOR=doas
ARCH=x86_64
`), 0644)
	cfg, err := loadConfig(conf)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.MetaRepos) != 2 || repoName(cfg.MetaRepos[1]) != "meta-extra" {
		t.Fatalf("repos: %v", cfg.MetaRepos)
	}
}
