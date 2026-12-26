package main

import (
	"bufio"
	"os"
	"strings"
)

// Config — то, что meta берёт из /etc/meow/pm.conf (общий конфиг с meow).
// Формат как у meow: KEY=VALUE, комментарии #, списки через запятую.
type Config struct {
	MetaRepos []string
	Escalator string
	Arch      string
}

func loadConfig(path string) (*Config, error) {
	c := &Config{Escalator: "doas", Arch: "x86_64"}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil // без pm.conf просто нет репозиториев
		}
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "META_REPOS":
			for _, r := range strings.Split(v, ",") {
				if r = strings.TrimSpace(r); r != "" {
					c.MetaRepos = append(c.MetaRepos, r)
				}
			}
		case "ESCALATOR":
			c.Escalator = v
		case "ARCH":
			if v != "" {
				c.Arch = v
			}
		}
	}
	return c, sc.Err()
}
