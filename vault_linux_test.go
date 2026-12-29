//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxRememberOptIn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	path := filepath.Join(home, localApp, "vault.key")
	if _, err := protectLocal(sealedPrefix+"invalid", false); err == nil {
		t.Fatal("empty configuration accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("implicit key creation")
	}
	value := "fixture-for-linux"
	first, err := protectLocal(value, true)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0600 || fi.Size() != 32 {
		t.Fatal("key file")
	}
	other, err := protectLocal(value, true)
	if err != nil || other == first || other == value {
		t.Fatal("encrypted storage")
	}
	if got, e := protectLocal(first, false); e != nil || got != value {
		t.Fatal("reopen")
	}
	if err = os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = protectLocal(first, false); err == nil {
		t.Fatal("unsafe mode accepted")
	}
	if err = os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if _, err = protectLocal(first, false); err == nil {
		t.Fatal("missing key accepted")
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("missing key replaced")
	}
	if err = os.Symlink(path+".old", path); err != nil {
		t.Fatal(err)
	}
	if _, err = protectLocal(value, true); err == nil {
		t.Fatal("symbolic link accepted")
	}
	if _, err = protectLocal(first, false); err == nil {
		t.Fatal("symbolic link accepted for reading")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err = protectLocal(value, true); err != nil {
		t.Fatal(err)
	}
	if _, err = protectLocal(first, false); err == nil {
		t.Fatal("different user key accepted")
	}
}
