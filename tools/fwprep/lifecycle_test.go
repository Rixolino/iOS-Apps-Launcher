// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLifecyclePresent(t *testing.T) {
	dir := t.TempDir()
	if lifecyclePresent(dir) {
		t.Fatal("empty policy accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "domains.plist"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if lifecyclePresent(dir) {
		t.Fatal("policy without attributes accepted")
	}
	if err := os.Mkdir(filepath.Join(dir, "DomainAttributes"), 0700); err != nil {
		t.Fatal(err)
	}
	if !lifecyclePresent(dir) {
		t.Fatal("complete policy rejected")
	}
}
