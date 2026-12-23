// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHidPluginsPresent(t *testing.T) {
	dir := t.TempDir()
	if hidPluginsPresent(dir) {
		t.Fatal("empty HIDPlugins accepted")
	}
	sp := filepath.Join(dir, "ServicePlugins")
	if err := os.Mkdir(sp, 0700); err != nil {
		t.Fatal(err)
	}
	if hidPluginsPresent(dir) {
		t.Fatal("empty ServicePlugins accepted")
	}
	if err := os.WriteFile(filepath.Join(sp, "stub"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if !hidPluginsPresent(dir) {
		t.Fatal("populated ServicePlugins rejected")
	}
}
