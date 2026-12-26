package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// --- Общая с meow база пакетов (/var/db/meow) ---
// Формат один в один с meowpm: installed.list + <pkg>.json + файлы. Плюс три
// поля-пометки происхождения (meow их сохраняет при перезаписи).

type FileInfo struct {
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256,omitempty"`
}

type Pkg struct {
	Pkgname      string              `json:"pkgname"`
	Version      string              `json:"version"`
	Architecture string              `json:"architecture"`
	ShortDesc    string              `json:"short_desc"`
	RunDepends   []string            `json:"run_depends"`
	Provides     []string            `json:"provides"`
	Conflicts    []string            `json:"conflicts"`
	Files        map[string]FileInfo `json:"files"`
	EtcFiles     []string            `json:"etc_files"`
	InstallDate  string              `json:"install_date"`
	Auto         bool                `json:"auto"`
	Status       string              `json:"status"`
	Origin       string              `json:"origin,omitempty"`
	MetaRepo     string              `json:"meta_repo,omitempty"`
	MetaCommit   string              `json:"meta_commit,omitempty"`
}

type Installed struct {
	Name    string
	Version string
	Date    string
	Auto    bool
}

func readInstalled() ([]Installed, error) {
	f, err := os.Open(filepath.Join(meowDb, "installed.list"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []Installed
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "|")
		if len(p) == 4 {
			out = append(out, Installed{p[0], p[1], p[2], p[3] == "1"})
		}
	}
	return out, sc.Err()
}

func writeInstalled(es []Installed) error {
	var b strings.Builder
	for _, e := range es {
		a := "0"
		if e.Auto {
			a = "1"
		}
		b.WriteString(e.Name + "|" + e.Version + "|" + e.Date + "|" + a + "\n")
	}
	return atomicWrite(filepath.Join(meowDb, "installed.list"), []byte(b.String()))
}

func installedVersion(name string) (string, bool) {
	list, err := readInstalled()
	if err != nil {
		return "", false
	}
	for _, e := range list {
		if e.Name == name {
			return e.Version, true
		}
	}
	return "", false
}

func updateInstalledList(pkg *Pkg) error {
	list, err := readInstalled()
	if err != nil {
		return err
	}
	found := false
	for i := range list {
		if list[i].Name == pkg.Pkgname {
			list[i].Version = pkg.Version
			list[i].Date = pkg.InstallDate
			list[i].Auto = pkg.Auto
			found = true
			break
		}
	}
	if !found {
		list = append(list, Installed{pkg.Pkgname, pkg.Version, pkg.InstallDate, pkg.Auto})
	}
	return writeInstalled(list)
}

func readPkg(name string) (*Pkg, error) {
	data, err := os.ReadFile(filepath.Join(meowDb, name+".json"))
	if err != nil {
		return nil, err
	}
	var p Pkg
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func writePkg(p *Pkg) error {
	if p.Files == nil {
		p.Files = map[string]FileInfo{}
	}
	if p.RunDepends == nil {
		p.RunDepends = []string{}
	}
	if p.Provides == nil {
		p.Provides = []string{}
	}
	if p.Conflicts == nil {
		p.Conflicts = []string{}
	}
	if p.EtcFiles == nil {
		p.EtcFiles = []string{}
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(meowDb, p.Pkgname+".json"), data)
}

// --- Состояние meta: что и из какого коммита поставили ---

type MetaEntry struct {
	Version string `json:"version"`
	Repo    string `json:"repo,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Date    string `json:"date"`
	Type    string `json:"type,omitempty"`
}

type MetaState struct {
	Installed map[string]MetaEntry `json:"installed"`
}

func readState() (*MetaState, error) {
	st := &MetaState{Installed: map[string]MetaEntry{}}
	data, err := os.ReadFile(statePath())
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, err
	}
	if st.Installed == nil {
		st.Installed = map[string]MetaEntry{}
	}
	return st, nil
}

func writeState(st *MetaState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(statePath(), data)
}

func installedMeta() map[string]MetaEntry {
	st, err := readState()
	if err != nil {
		return nil
	}
	return st.Installed
}

func cmdList(cfg *Config) error {
	st, err := readState()
	if err != nil {
		return err
	}
	if len(st.Installed) == 0 {
		fmt.Println("nothing installed from meta")
		return nil
	}
	var names []string
	for n := range st.Installed {
		names = append(names, n)
	}
	sortStrings(names)
	for _, n := range names {
		e := st.Installed[n]
		fmt.Printf("%s %s (%s %s)\n", n, e.Version, e.Repo, e.Commit)
	}
	return nil
}

func atomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func sha256File(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 64*1024)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func modeString(m os.FileMode) string {
	b := uint32(m.Perm())
	if m&os.ModeSetuid != 0 {
		b |= 04000
	}
	if m&os.ModeSetgid != 0 {
		b |= 02000
	}
	if m&os.ModeSticky != 0 {
		b |= 01000
	}
	return fmt.Sprintf("%04o", b)
}

func nowRfc() string { return time.Now().UTC().Format(time.RFC3339) }

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
