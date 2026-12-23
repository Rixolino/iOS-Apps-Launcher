// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReducedProfilesKeepDictationServices(t *testing.T) {
	for _, profile := range []int{jobProfileSlim, jobProfileDisplay} {
		jobs := map[string]any{}
		for _, label := range []string{"com.apple.assistantd", "com.apple.corespeechd"} {
			jobs[label] = map[string]any{"Label": label, "RunAtLoad": true, "KeepAlive": true}
		}
		doc := map[string]any{"LaunchDaemons": jobs}
		pruneLaunchdDocWith(doc, false, true, profile)
		for _, label := range []string{"com.apple.assistantd", "com.apple.corespeechd"} {
			job, ok := jobs[label].(map[string]any)
			if !ok || job["RunAtLoad"] != true || job["KeepAlive"] != true {
				t.Fatalf("profile %d did not preserve %s", profile, label)
			}
		}
	}
}

// Slim keeps the essential and Android-backed daemons, drops the rest (SpringBoard
// included), and clears AppExtensions; the normal prune leaves SpringBoard in place.
func TestSlimPruneKeepsAndroidBackedOnly(t *testing.T) {
	job := func(label string) map[string]any {
		return map[string]any{"Label": label, "Program": "/usr/libexec/" + label}
	}
	doc := map[string]any{
		"LaunchDaemons": map[string]any{
			"/a": job("com.apple.backboardd"),
			"/b": job("com.apple.locationd"),
			"/c": job("com.apple.mediaserverd"),
			"/g": job("com.apple.sandboxd"),
			"/h": job("com.apple.amfid"),
			"/i": job("com.apple.mobile.installd"),
			"/d": job("com.apple.SpringBoard"),
			"/e": job("com.apple.telephonyutilities.telephonyutilities"),
			"/f": job("com.apple.weatherd"),
		},
		"AppExtensions": map[string]any{"/w": job("com.apple.weather.widget")},
	}
	pruneLaunchdDocWith(doc, false, true, jobProfileSlim)
	jobs := doc["LaunchDaemons"].(map[string]any)
	// SpringBoard stays in slim too: it hosts frontboard.systemappservices, without
	// which backboardd never creates an app's scene (the Apple-logo hang on device).
	for _, keep := range []string{"/a", "/b", "/c", "/d", "/g", "/h", "/i"} {
		if _, ok := jobs[keep]; !ok {
			t.Fatalf("slim dropped %s", keep)
		}
	}
	for _, drop := range []string{"/e", "/f"} {
		if _, ok := jobs[drop]; ok {
			t.Fatalf("slim kept %s", drop)
		}
	}
	if got := len(doc["AppExtensions"].(map[string]any)); got != 0 {
		t.Fatalf("slim kept %d AppExtensions", got)
	}

	normal := map[string]any{
		"LaunchDaemons": map[string]any{"/d": job("com.apple.SpringBoard")},
	}
	pruneLaunchdDocWith(normal, false, true, jobProfileFull)
	if _, ok := normal["LaunchDaemons"].(map[string]any)["/d"]; !ok {
		t.Fatal("normal prune dropped SpringBoard")
	}
	if got := launchdPruneStampMode(t.TempDir(), true); !strings.HasSuffix(got, "-slim\n") {
		t.Fatalf("slim stamp = %q", got)
	}
	if got := launchdPruneStampProfile(t.TempDir(), jobProfileDisplay); !strings.HasSuffix(got, "-display\n") {
		t.Fatalf("display stamp = %q", got)
	}

	// Display-only: backboardd, SpringBoard (frontboard.systemappservices) and
	// essentials stay; slim's Android-backed extras (location, media) go.
	display := map[string]any{
		"LaunchDaemons": map[string]any{
			"/a": job("com.apple.backboardd"),
			"/b": job("com.apple.locationd"),
			"/c": job("com.apple.mediaserverd"),
			"/d": job("com.apple.SpringBoard"),
			"/g": job("com.apple.sandboxd"),
			"/j": job("com.apple.seld"),
			"/k": job("com.apple.containermanagerd.system"),
			"/l": job("com.apple.mobilegestalt.xpc"),
			"/m": job("com.apple.chronod"),
			"/n": job("com.apple.bulletinboardd"),
			"/o": job("com.apple.mobile.lockdown"),
			"/p": job("com.apple.weatherd"),
			"/q": job("com.apple.managedconfigurationd"),
			"/r": job("com.apple.splashboard"),
		},
		"AppExtensions": map[string]any{"/w": job("com.apple.weather.widget")},
	}
	pruneLaunchdDocWith(display, false, true, jobProfileDisplay)
	djobs := display["LaunchDaemons"].(map[string]any)
	for _, keep := range []string{"/a", "/b", "/c", "/d", "/g", "/j", "/k", "/l", "/m", "/n", "/o", "/q", "/r"} {
		if _, ok := djobs[keep]; !ok {
			t.Fatalf("display dropped %s", keep)
		}
	}
	for _, drop := range []string{"/p"} {
		if _, ok := djobs[drop]; ok {
			t.Fatalf("display kept %s", drop)
		}
	}
	if got := len(display["AppExtensions"].(map[string]any)); got != 0 {
		t.Fatalf("display kept %d AppExtensions", got)
	}
}

// The stale run state a killed boot leaves behind (bound sockets in var/run, the asl
// store) is cleared before the next boot; everything else in var stays.
func TestClearStaleRunState(t *testing.T) {
	root := t.TempDir()
	stale := []string{
		"private/var/run/syslog",
		"private/var/run/launchd.sock",
		"private/var/log/asl/store.db",
		"private/var/log/asl.db-wal",
		"private/var/db/asl/store.db",
	}
	for _, rel := range stale {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	keep := filepath.Join(root, "private/var/db/com.apple.xpc.launchd/disabled.plist")
	if err := os.MkdirAll(filepath.Dir(keep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	clearStaleRunState(root)
	for _, rel := range stale {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s survived clearStaleRunState (err=%v)", rel, err)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("disabled.plist was cleared: %v", err)
	}
	// Idempotent on an empty/absent tree.
	clearStaleRunState(t.TempDir())
}

// The slim install filter keeps the runtime a booted app needs and drops the rest of
// the firmware (built-in apps first).
func TestSlimKeepEntry(t *testing.T) {
	keep := [][2]string{
		{"", "System"}, {"", "usr"}, {"", "private"}, {"", "Applications"}, {"System", "Applications"},
		{"System", "Library"}, {"System", "Cryptexes"},
		{"System/Library", "Frameworks"}, {"System/Library", "PrivateFrameworks"},
		{"System/Library", "CoreServices"}, {"System/Library", "xpc"},
		{"System/Library", "LifecyclePolicy"}, {"System/Library/LifecyclePolicy", "DomainAttributes"},
		{"System/Library", "HIDPlugins"}, {"System/Library/HIDPlugins", "ServicePlugins"},
		{"System/Library", "LaunchDaemons"}, {"System/Library", "Sandbox"},
		{"System/Library", "TextInput"}, {"System/Library", "Filesystems"}, {"System/Library", "BackBoard"},
		{"System/Library/Caches", "com.apple.dyld"},
		{"usr", "libexec"}, {"usr", "lib"}, {"usr", "sbin"}, {"usr", "bin"}, {"private", "var"}, {"private", "etc"}, {"", "tmp"}, {"Library", "Apple"},
		{"System/Library/Frameworks", "Foundation.framework"},
	}
	for _, tc := range keep {
		if !slimKeepEntry(tc[0], tc[1]) {
			t.Fatalf("slim dropped %s/%s", tc[0], tc[1])
		}
	}
	drop := [][2]string{
		{"System/Library", "Personalization"},
		{"System/Library", "PreferenceBundles"},
		{"System/Library/Caches", "com.apple.Spotlight"},
		{"usr", "local"},
		{"private", "preboot"},
	}
	for _, tc := range drop {
		if slimKeepEntry(tc[0], tc[1]) {
			t.Fatalf("slim kept %s/%s", tc[0], tc[1])
		}
	}
}
