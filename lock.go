package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Один замок на двоих с meow: /var/db/meow/lock. meta держит его только
// на время записи в базу (коротко), чтобы не блокировать вызовы meow внутри
// установки (deps, autoremove).
type Lock struct{ f *os.File }

func acquireLock() (*Lock, error) {
	if err := os.MkdirAll(meowDb, 0755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(meowDb, "lock"), os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another meow/meta process is running")
	}
	return &Lock{f: f}, nil
}

func (l *Lock) Release() {
	if l == nil || l.f == nil {
		return
	}
	_ = syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
	l.f.Close()
}
