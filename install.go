package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
)

type installOpts struct {
	keep  bool
	asDep bool
	seen  map[string]bool
}

func cmdInstall(cfg *Config, args []string) error {
	auto := false
	autoremove := false
	keep := false
	show := false
	var names []string
	for _, a := range args {
		switch a {
		case "-y":
			auto = true
		case "--autoremove":
			autoremove = true
		case "--keep":
			keep = true
		case "--show":
			show = true
		default:
			names = append(names, a)
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("usage: meta install [-y] [--autoremove] [--keep] [--show] <pkg>...")
	}
	if show {
		return showRecipe(cfg, names)
	}
	if err := requireRoot(cfg); err != nil {
		return err
	}
	if !auto {
		if !confirm("installed", names) {
			fmt.Println("aborted")
			return nil
		}
	}
	seen := map[string]bool{}
	for _, n := range names {
		if err := installRecipe(cfg, n, installOpts{keep: keep, seen: seen}); err != nil {
			return err
		}
	}
	if autoremove {
		return runMeow(cfg, "remove", "-y", "--orphans")
	}
	return nil
}

func requireRoot(cfg *Config) error {
	if os.Geteuid() == 0 || rootDir != "" {
		return nil
	}
	return fmt.Errorf("нужен root: %s meta ...", cfg.Escalator)
}

func confirm(action string, items []string) bool {
	fmt.Fprintf(os.Stderr, "meta will %s:\n", action)
	for _, s := range items {
		fmt.Fprintf(os.Stderr, "  %s\n", s)
	}
	fmt.Fprintf(os.Stderr, "total: %d. proceed? [Y/n] ", len(items))
	var line string
	fmt.Fscanln(os.Stdin, &line)
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "" || line == "y" || line == "yes"
}

// installRecipe — весь конвейер: deps → pre → clone → build → файлы → база → post.
func installRecipe(cfg *Config, name string, o installOpts) error {
	if o.seen[name] {
		return nil
	}
	o.seen[name] = true

	r, err := findRecipe(cfg, name)
	if err != nil {
		return err
	}
	update := false
	if cur, ok := installedVersion(name); ok {
		if CompareVersions(r.Pkg.Version, cur) <= 0 {
			if o.asDep {
				return nil
			}
			return fmt.Errorf("%s уже установлен (%s)", name, cur)
		}
		update = true
		fmt.Printf("%s: обновление %s → %s\n", name, cur, r.Pkg.Version)
	}

	// Зависимости: сначала рецепт (meta), потом meow (репозиторий Void).
	for _, d := range r.Deps.Build {
		if err := ensureDep(cfg, d, o); err != nil {
			return fmt.Errorf("%s: build-зависимость %s: %w", name, d, err)
		}
	}
	for _, d := range r.Deps.Run {
		if err := ensureDep(cfg, d, o); err != nil {
			return fmt.Errorf("%s: зависимость %s: %w", name, d, err)
		}
	}

	tmp, err := os.MkdirTemp("", "meta-"+name+"-")
	if err != nil {
		return err
	}
	if o.keep {
		fmt.Printf("tmp остаётся: %s\n", tmp)
	} else {
		defer os.RemoveAll(tmp)
	}
	src := filepath.Join(tmp, "src")
	dest := filepath.Join(tmp, "dest")
	if err := os.MkdirAll(src, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	srcdir := src
	env := stageEnv(r, tmp, srcdir, dest)

	var logf *os.File
	if f, err := os.OpenFile(logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
		logf = f
		defer logf.Close()
	}
	fmt.Fprintf(logfOr(os.Stderr, logf), "=== meta install %s %s (%s)\n", name, r.Pkg.Version, nowRfc())

	if err := runStage(r, "pre", r.Pre.Commands, env, tmp, logf); err != nil {
		return err
	}

	if r.Clone.Repo != "" {
		if err := ensureGit(cfg); err != nil {
			return err
		}
		if err := cloneSource(r, src); err != nil {
			return err
		}
		if r.Clone.Subdir != "" {
			srcdir = filepath.Join(src, r.Clone.Subdir)
		}
		if r.Commit == "" {
			r.Commit = repoCommit(src)
		}
		env = stageEnv(r, tmp, srcdir, dest)
	}
	if st, err := os.Stat(srcdir); err != nil || !st.IsDir() {
		srcdir = tmp
		env = stageEnv(r, tmp, srcdir, dest)
	}

	if err := runStage(r, "build", r.Build.Commands, env, srcdir, logf); err != nil {
		return err
	}

	// post — последняя стадия рецепта: он раскладывает $DESTDIR (как ему
	// удобно), дальше meta сама переносит содержимое в корень.
	if err := runStage(r, "post", r.Post.Commands, env, srcdir, logf); err != nil {
		return err
	}

	placed, err := installDest(dest, logf)
	if err != nil {
		return err
	}
	if len(placed) == 0 {
		fmt.Fprintln(os.Stderr, "warning: рецепт ничего не положил в $DESTDIR")
	}

	pkg := &Pkg{
		Pkgname:      name,
		Version:      r.Pkg.Version,
		Architecture: cfg.Arch,
		ShortDesc:    r.Pkg.Description,
		RunDepends:   r.Deps.Run,
		Files:        placed,
		InstallDate:  nowRfc(),
		Status:       "installed",
		Auto:         o.asDep,
		Origin:       "meta",
		MetaRepo:     r.Repo,
		MetaCommit:   r.Commit,
	}
	for path := range placed {
		if strings.HasPrefix(path, "/etc/") {
			pkg.EtcFiles = append(pkg.EtcFiles, path)
		}
	}
	if update {
		if old, err := readPkg(name); err == nil {
			pkg.Auto = old.Auto
			for oldPath, fi := range old.Files {
				if _, ok := placed[oldPath]; ok {
					continue
				}
				if strings.HasPrefix(oldPath, "/etc/") && fi.SHA256 != "" {
					continue
				}
				_ = os.Remove(rootJoin(oldPath))
			}
		}
	}

	// Замок — только на запись в базу (общий с meow).
	lock, err := acquireLock()
	if err != nil {
		return err
	}
	err = writePkg(pkg)
	if err == nil {
		err = updateInstalledList(pkg)
	}
	if err == nil {
		var st *MetaState
		st, err = readState()
		if err == nil {
			st.Installed[name] = MetaEntry{
				Version: pkg.Version, Repo: r.Repo, Commit: r.Commit,
				Date: pkg.InstallDate, Type: r.Pkg.Type,
			}
			err = writeState(st)
		}
	}
	lock.Release()
	if err != nil {
		return err
	}
	recordHooks(pkg)

	fmt.Printf("%s %s установлен (%s)\n", name, r.Pkg.Version, r.Repo)
	return nil
}

func ensureDep(cfg *Config, dep string, o installOpts) error {
	if dep == "" {
		return nil
	}
	if _, ok := installedVersion(dep); ok {
		return nil
	}
	if _, err := findRecipe(cfg, dep); err == nil {
		sub := o
		sub.asDep = true
		return installRecipe(cfg, dep, sub)
	}
	fmt.Printf("deps: %s → meow install --dep\n", dep)
	return runMeow(cfg, "install", "-y", "--dep", dep)
}

func runMeow(cfg *Config, args ...string) error {
	bin := os.Getenv("META_MEOW_BIN")
	if bin == "" {
		b, err := exec.LookPath("meow")
		if err != nil {
			return fmt.Errorf("meow не найден в PATH: %w", err)
		}
		bin = b
	}
	var full []string
	if rootDir != "" {
		full = append(full, "--root", rootDir)
	}
	full = append(full, args...)
	cmd := exec.Command(bin, full...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	return cmd.Run()
}

func haveGit() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

// ensureGit: без git не склонировать ни репо рецептов, ни исходники. Если его
// нет — предлагаем поставить через meow (пакет git есть в репозитории Void).
func ensureGit(cfg *Config) error {
	if haveGit() {
		return nil
	}
	fmt.Fprintln(os.Stderr, "meta: git не установлен, а он нужен для клонирования.")
	if !askYesNo("поставить git через meow install git?") {
		return fmt.Errorf("без git не обойтись: %s meow install git", cfg.Escalator)
	}
	if err := runMeow(cfg, "install", "-y", "git"); err != nil {
		return fmt.Errorf("установка git через meow: %w", err)
	}
	if !haveGit() {
		return fmt.Errorf("git установлен, но его всё ещё нет в PATH")
	}
	return nil
}

func askYesNo(q string) bool {
	fmt.Fprintf(os.Stderr, "%s [Y/n] ", q)
	var line string
	fmt.Fscanln(os.Stdin, &line)
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "" || line == "y" || line == "yes"
}

func cloneSource(r *Recipe, src string) error {
	ref := r.Clone.Ref
	if ref == "" {
		if out, err := git("clone", "--depth", "1", "--quiet", r.Clone.Repo, src); err != nil {
			return fmt.Errorf("clone %s: %w\n%s", r.Clone.Repo, err, out)
		}
		return nil
	}
	if _, err := git("clone", "--depth", "1", "--branch", ref, "--quiet", r.Clone.Repo, src); err == nil {
		return nil
	}
	// ref не тег и не ветка (например sha коммита) — полный клон + checkout.
	os.RemoveAll(src)
	if out, err := git("clone", "--quiet", r.Clone.Repo, src); err != nil {
		return fmt.Errorf("clone %s: %w\n%s", r.Clone.Repo, err, out)
	}
	if out, err := git("-C", src, "checkout", "--quiet", ref); err != nil {
		return fmt.Errorf("checkout %s@%s: %w\n%s", r.Clone.Repo, ref, err, out)
	}
	return nil
}

func stageEnv(r *Recipe, tmp, srcdir, dest string) []string {
	return append(os.Environ(),
		"PKG="+r.Pkg.Name,
		"VER="+r.Pkg.Version,
		"SRCDIR="+srcdir,
		"BUILDDIR="+srcdir,
		"DESTDIR="+dest,
		"META_TMP="+tmp,
		"USER_HOME="+userHome(),
	)
}

// userHome — домашняя папка обычного пользователя, а не /root, даже если meta
// запущена через doas/sudo (рецептам дотсов это нужно).
func userHome() string {
	for _, v := range []string{"DOAS_USER", "SUDO_USER"} {
		if u := os.Getenv(v); u != "" && u != "root" {
			if usr, err := user.Lookup(u); err == nil && usr.HomeDir != "" {
				return usr.HomeDir
			}
		}
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	return "/root"
}

func runStage(r *Recipe, name string, cmds []string, env []string, cwd string, logf *os.File) error {
	for i, c := range cmds {
		fmt.Fprintf(os.Stderr, "[%s %d/%d] %s\n", name, i+1, len(cmds), c)
		cmd := exec.Command("sh", "-ec", c)
		cmd.Dir = cwd
		cmd.Env = env
		cmd.Stdout = logfOr(os.Stdout, logf)
		cmd.Stderr = logfOr(os.Stderr, logf)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("стадия %s: %q: %w", name, c, err)
		}
	}
	return nil
}

func logfOr(w io.Writer, logf *os.File) io.Writer {
	if logf == nil {
		return w
	}
	return io.MultiWriter(w, logf)
}

// installDest переносит всё из $DESTDIR в корень (с --root — в alt-root).
// Конфликтующие /etc-файлы не перезаписываются: новый кладётся как .meow-new.
func installDest(dest string, logf *os.File) (map[string]FileInfo, error) {
	out := map[string]FileInfo{}
	err := filepath.Walk(dest, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == dest {
			return nil
		}
		rel, err := filepath.Rel(dest, path)
		if err != nil {
			return err
		}
		target := "/" + filepath.ToSlash(rel)
		dst := rootJoin(target)
		isRegular := info.Mode().IsRegular()

		if isRegular && strings.HasPrefix(target, "/etc/") {
			if _, err := os.Lstat(dst); err == nil {
				if old, want := sha256File(dst), sha256File(path); old != want {
					nf := dst + ".meow-new"
					if err := place(path, nf); err != nil {
						return err
					}
					if logf != nil {
						fmt.Fprintf(logf, "warning: %s differs, saved as .meow-new\n", target)
					}
					out[target+".meow-new"] = FileInfo{Mode: modeString(info.Mode()), SHA256: sha256File(nf)}
					return nil
				}
			}
		}
		if err := place(path, dst); err != nil {
			return err
		}
		fi := FileInfo{Mode: modeString(info.Mode())}
		if isRegular && strings.HasPrefix(target, "/etc/") {
			fi.SHA256 = sha256File(dst)
		}
		out[target] = fi
		return nil
	})
	return out, err
}

func place(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	mode := permBits(info.Mode())
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		os.Remove(dst)
		return os.Symlink(target, dst)
	case info.IsDir():
		if err := os.MkdirAll(dst, mode.Perm()); err != nil {
			return err
		}
		return os.Chmod(dst, mode)
	default:
		os.Remove(dst)
		return copyFile(src, dst, mode)
	}
}

func permBits(m os.FileMode) os.FileMode {
	return m & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

var errNotFound = errors.New("not found")
