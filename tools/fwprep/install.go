// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	apfs "github.com/blacktop/go-apfs"
	"github.com/blacktop/go-apfs/types"
	"github.com/blacktop/go-plist"
)

// The IPSW and the members of it the app downloads, with their sizes unpacked: as in
// FirmwareDownload.java, which changes with them (it has the device tree's packed size).
const (
	ipswSize       = 11435790353
	systemImage    = "141-10327-223.dmg.aea"
	systemSize     = 8388608000
	cryptexImage   = "141-09773-235.dmg.aea"
	cryptexSize    = 2415919104
	deviceTree     = "DeviceTree.d27ap.im4p"
	deviceTreeDir  = "Firmware/all_flash/" // in the IPSW; the download keeps the base name
	deviceTreeSize = 51568
)

// The App cryptex (Cryptex1,AppOS in the IPSW's BuildManifest): Safari's settings pane and
// its daemons. The iPad's IPSW has the same image.
const (
	appCryptexImage = "141-08824-252.dmg"
	appCryptexSize  = 16777216
)

// A device's firmware: its IPSW and the members of it install reads. A watch has no OS
// cryptex: its shared cache is on the System volume.
type firmwareSet struct {
	ipswSize        int64
	systemImage     string
	systemSize      uint64
	cryptexImage    string // "" when the firmware has none
	cryptexSize     uint64
	appCryptexImage string // "" when the firmware has none (Safari's App cryptex)
	appCryptexSize  uint64
	deviceTree      string
	deviceTreeSize  uint64
}

const (
	phoneDevice = "iPhone14,7"
	macDevice   = "MacBookAir10,1"
)

// The firmwares install knows, by device. Device.java lists the same IPSW members.
var firmwares = map[string]firmwareSet{
	phoneDevice: {ipswSize, systemImage, systemSize, cryptexImage, cryptexSize, appCryptexImage, appCryptexSize, deviceTree, deviceTreeSize},
	"Watch7,1":  {5578255034, "141-08453-168.dmg.aea", 5033164800, "", 0, "", 0, "DeviceTree.n207sap.im4p", 39613},
	// MacBook Air (M1): macOS 27.2.1 (26B131).
	macDevice: {25595954706, "141-12228-174.dmg.aea", 11274289152, "141-12293-176.dmg.aea", 2415919104, "141-12233-179.dmg", 54525952, "DeviceTree.j313ap.im4p", 43208},
	// iPad mini (6th generation), Wi-Fi: iPadOS 27.2.1 (24B156), laid out as the phone's.
	"iPad14,1": {11076975641, "141-10472-224.dmg.aea", 8053063680, "141-09336-234.dmg.aea", 2415919104, appCryptexImage, appCryptexSize, "DeviceTree.j310ap.im4p", 40079},
}

// members are what install reads of the firmware's IPSW, the device tree first; the
// large AEA images are read in place, so they must be stored, not compressed.
func (f firmwareSet) members() []ipswMember {
	m := []ipswMember{{deviceTreeDir + f.deviceTree, f.deviceTreeSize, false}}
	if f.appCryptexImage != "" {
		m = append(m, ipswMember{f.appCryptexImage, f.appCryptexSize, false})
	}
	if f.cryptexImage != "" {
		m = append(m, ipswMember{f.cryptexImage, f.cryptexSize, true})
	}
	return append(m, ipswMember{f.systemImage, f.systemSize, true})
}

const (
	iosCacheDir = "System/Library/Caches/com.apple.dyld"
	macCacheDir = "System/Library/dyld"
)

// Only filter the volume that holds the cache. On the phone, writing the symbols
// just to remove them in prepareCache would cost another 1.25 GB.
func installEntries(system bool, cacheDir string) entryFilter {
	return func(dir string, entries []apfs.Entry) []apfs.Entry {
		if system && dir == "" {
			// The APFS driver's placeholder does not belong in the root.
			return slices.DeleteFunc(entries, func(e apfs.Entry) bool { return e.Name == ".file" })
		}
		if cacheDir == "" || dir != cacheDir {
			return entries
		}
		entries = slices.DeleteFunc(entries, func(e apfs.Entry) bool {
			return e.Type == uint16(types.DT_REG) && discardCacheFile(e.Name)
		})
		// The largest subcache sorts last by name. Start it alongside the others.
		for i, e := range entries {
			if strings.HasSuffix(e.Name, ".dyldlinkedit") {
				entries[0], entries[i] = entries[i], entries[0]
				break
			}
		}
		return entries
	}
}

// slimKeepEntry decides which entries of a volume a slim install extracts: only what
// ikernel needs to boot a program and run one app — the dyld shared cache and its
// directory, the framework bundles, CoreServices (SystemVersion, launchd's job cache
// under xpc), the launch daemon/agent tables, sandbox profiles, fonts, TextInput (the
// software keyboard's resources, which UIKit loads for text fields), Filesystems (the
// /sbin tools are symlinks into apfs.fs & friends: newfs_apfs formats the Data disk at
// install time), BackBoard (backboardd aborts at boot without its
// EventProcessorConfiguration.plist), the runtime libraries and libexec daemons under
// usr, and the Data skeleton under private/var.
// Everything Apple ships beyond that (personalization assets, the preference
// bundles UI, linguistic data, ...) is not extracted at all; the built-in apps stay
// (SpringBoard enumerates them to finish startup). Nothing extracted is modified:
// the cache patching afterwards is the same one a full install does. A slim root is
// one-way: without the built-in apps (SpringBoard among them) only a slim boot fits
// it; the full system needs a full install again.
func slimKeepEntry(dir, name string) bool {
	switch dir {
	case "":
		switch name {
		case "System", "usr", "Library", "private", "etc", "bin", "sbin", "var", "tmp", "Applications":
			return true
		}
		return false
	case "System":
		// Applications stays: SpringBoard enumerates the built-in apps from there to
		// finish startup (without them it hangs on the boot logo in slim/display).
		return name == "Library" || name == "Cryptexes" || name == "Applications"
	case "System/Library":
		switch name {
		case "Caches", "CoreServices", "Frameworks", "PrivateFrameworks", "xpc", "LifecyclePolicy", "HIDPlugins",
			"LaunchDaemons", "LaunchAgents", "Sandbox", "Fonts", "TextInput", "Filesystems", "BackBoard":
			return true
		}
		return false
	case "System/Library/Caches":
		return name == "com.apple.dyld"
	case "usr":
		// sbin included: distnoted (kept in slim/display) lives in /usr/sbin, and a
		// slim boot without it logs "No such file or directory" for the job forever.
		// bin included: /usr/bin/log is how a stuck boot is diagnosed on device.
		switch name {
		case "lib", "libexec", "sbin", "share", "bin":
			return true
		}
		return false
	case "private":
		// etc holds passwd/group: launchd aborts ("unable to resolve 'mobile'") at boot
		// without them. var is the Data skeleton prepareData builds on.
		return name == "var" || name == "etc"
	case "Library":
		return name == "Apple"
	}
	return true
}

func slimEntryFilter(base entryFilter) entryFilter {
	return func(dir string, entries []apfs.Entry) []apfs.Entry {
		entries = base(dir, entries)
		return slices.DeleteFunc(entries, func(e apfs.Entry) bool {
			return !slimKeepEntry(dir, e.Name)
		})
	}
}

// Rebase and rewrite each subcache while its pages are still hot. Waiting for the
// entire volume to be written can cost a second read of several GB on a phone.
func installOptions(dest string, system bool, cacheDir string, slim bool) extractOptions {
	filter := installEntries(system, cacheDir)
	if slim {
		filter = slimEntryFilter(filter)
	}
	opts := extractOptions{filter: filter}
	if cacheDir != "" {
		prefix := filepath.Join(dest, cacheDir) + "/"
		host := HostOptions()
		opts.afterWrite = func(path string) error {
			if name, ok := strings.CutPrefix(path, prefix); ok && cacheFileName.MatchString(name) {
				return prepareCacheFile(path, host, false)
			}
			return nil
		}
	}
	return opts
}

// install makes a root ikernel boots out of the downloaded members, in `root`, which must
// not exist yet or be what an interrupted install left (it is started over).
func install(args []string) error {
	fl := flag.NewFlagSet("install", flag.ExitOnError)
	firmware := fl.String("firmware", "", "directory of the downloaded members")
	root := fl.String("root", "", "the root to make")
	ikernel := fl.String("ikernel", "", "ikernel, which runs the firmware's newfs_apfs for the disk")
	local := fl.Bool("local-ipsw", false, "read a seekable IPSW on stdin or a passed descriptor")
	socket := fl.String("local-ipsw-socket", "", "private Unix socket for IPSW descriptor")
	keep := fl.Bool("keep", false, "keep the images afterwards")
	slim := fl.Bool("slim", false, "install only the files ikernel needs to boot one app (no built-in apps, no App cryptex)")
	remote := fl.String("remote-ipsw", "", "URL of the IPSW to read by HTTP ranges (with -slim, only the kept paths' blocks are fetched)")
	device := fl.String("device", phoneDevice, "the device the firmware is for")
	fl.Parse(args)
	if *firmware == "" || *root == "" || *ikernel == "" {
		usage()
	}
	fw, ok := firmwares[*device]
	if !ok {
		return fmt.Errorf("no firmware known for %s", *device)
	}
	if *slim && (fw.cryptexImage == "" || *device == macDevice) {
		return fmt.Errorf("slim install is for the iPhone and iPad firmware (the phone's layout)")
	}
	if *local && *remote != "" {
		usage()
	}
	img := func(name string) string { return filepath.Join(*firmware, name) }
	open := func(name string) (*image, error) { return openImage(img(name)) }
	var remoteSrc *rangeIPSW
	if *local || *remote != "" {
		if err := os.MkdirAll(*firmware, 0700); err != nil {
			return err
		}
		source := os.Stdin
		if *socket != "" {
			var err error
			source, err = receiveFirmwareFD(*socket)
			if err != nil {
				return err
			}
			defer source.Close()
		}
		var archive *localIPSW
		if *remote != "" {
			// Fewer extract workers over the wire: parallel random access thrashes
			// the AEA segment cache and refetches the same segments repeatedly.
			workers = 2
			src, err := openRangeIPSW(*remote)
			if err != nil {
				return err
			}
			remoteSrc = src
			archive, err = parseLocalIPSW(src, src.size, fw.members())
			if err != nil {
				return err
			}
		} else {
			var err error
			archive, err = openLocalIPSW(source, fw)
			if err != nil {
				return err
			}
		}
		tree, err := archive.tree()
		if err != nil {
			return err
		}
		// Keep the tiny device tree separate; large AEA members are never copied.
		if err := os.WriteFile(img(fw.deviceTree)+".local", tree, 0600); err != nil {
			return err
		}
		defer os.Remove(img(fw.deviceTree) + ".local")
		open = func(name string) (*image, error) {
			if !archive.isStored(name) {
				tmp := img(name) + ".local"
				if err := archive.extractFile(name, tmp); err != nil {
					return nil, err
				}
				im, err := openImage(tmp)
				os.Remove(tmp)
				return im, err
			}
			r, size, err := archive.section(name)
			if err != nil {
				return nil, err
			}
			return openImageSource(img(name), r, size)
		}
	}
	if err := os.RemoveAll(*root); err != nil {
		return err
	}

	// CI and the app's fwprep.log both capture stderr. Keep the progress
	// protocol on stdout independent of the timings.
	var current string
	var started time.Time
	step := func(name string) {
		if current != "" {
			fmt.Fprintf(os.Stderr, "fwprep: %s took %s\n", current, time.Since(started).Round(time.Millisecond))
		}
		current, started = name, time.Now()
		fmt.Println("step", name)
	}

	// The System volume, with what restore leaves of the Data volume under private/var.
	step("system")
	im, err := open(fw.systemImage)
	if err != nil {
		return err
	}
	systemCache := ""
	if fw.cryptexImage == "" {
		systemCache = iosCacheDir
	}
	err = extract(im, "", *root, installOptions(*root, true, systemCache, *slim), progressBytes)
	im.Close()
	if err != nil {
		return fmt.Errorf("system volume: %w", err)
	}

	// The OS cryptex, where the System volume's System/Cryptexes/OS points, and the shared
	// cache in it; without one the cache is on the System volume.
	cacheDir := filepath.Join(*root, systemCache)
	if fw.cryptexImage != "" {
		step("cryptex")
		im, err = open(fw.cryptexImage)
		if err != nil {
			return err
		}
		cryptexRoot := filepath.Join(*root, "private/preboot/Cryptexes/OS")
		cryptexCache := iosCacheDir
		if *device == macDevice {
			cryptexRoot = filepath.Join(*root, "System/Volumes/Preboot/Cryptexes/OS")
			cryptexCache = macCacheDir
		}
		err = extract(im, "", cryptexRoot, installOptions(cryptexRoot, false, cryptexCache, *slim), progressBytes)
		im.Close()
		if err != nil {
			return fmt.Errorf("OS cryptex: %w", err)
		}
		cacheDir = filepath.Join(cryptexRoot, cryptexCache)
		if *device == macDevice {
			linkDir := filepath.Join(*root, "System/Cryptexes")
			if err := os.MkdirAll(linkDir, 0o755); err != nil {
				return err
			}
			link := filepath.Join(linkDir, "OS")
			if _, lerr := os.Lstat(link); os.IsNotExist(lerr) {
				if err := os.Symlink("../Volumes/Preboot/Cryptexes/OS", link); err != nil {
					return err
				}
			}
		}
		// Slim skips the App cryptex: its daemons are not in the slim set, and the job
		// prune already omits jobs backed by it when it is absent.
		if fw.appCryptexImage != "" && !*slim {
			im, err = open(fw.appCryptexImage)
			if err != nil {
				return err
			}
			// Where the System volume's System/Cryptexes/App points: on the phone and the
			// iPad a link the volume has, which without this dangles, and with it
			// System/Library/PreferenceBundles/MobileSafariSettings.bundle (issue #3163).
			appCryptexRoot := filepath.Join(*root, "private/preboot/Cryptexes/App")
			if *device == macDevice {
				appCryptexRoot = filepath.Join(*root, "System/Volumes/Preboot/Cryptexes/App")
			}
			// No progress of its own: it is in the cryptex step, whose count the OS cryptex
			// has just brought to its end, and a second count from zero would take the
			// app's bar back. The image is small beside it.
			err = extract(im, "", appCryptexRoot, extractOptions{}, nil)
			im.Close()
			if err != nil {
				return fmt.Errorf("App cryptex: %w", err)
			}
			if *device == macDevice {
				linkDir := filepath.Join(*root, "System/Cryptexes")
				if err := os.MkdirAll(linkDir, 0o755); err != nil {
					return err
				}
				link := filepath.Join(linkDir, "App")
				if _, lerr := os.Lstat(link); os.IsNotExist(lerr) {
					if err := os.Symlink("../Volumes/Preboot/Cryptexes/App", link); err != nil {
						return err
					}
				}
			}
		}
	}

	step("cache")
	if err := patchCache(cacheDir); err != nil {
		return fmt.Errorf("shared cache: %w", err)
	}

	step("registry")
	if _, err := ensureDeviceIdentity(*root); err != nil {
		return fmt.Errorf("device identity: %w", err)
	}
	treePath := img(fw.deviceTree)
	if *local || *remote != "" {
		treePath += ".local"
	}
	if err := installRegistry(*root, treePath); err != nil {
		return fmt.Errorf("registry: %w", err)
	}

	step("data")
	if *device == macDevice {
		if err := prepareMacOSData(*root); err != nil {
			return fmt.Errorf("macOS data volume: %w", err)
		}
	} else {
		if err := prepareData(*root, *ikernel, false, "no", *slim); err != nil {
			return fmt.Errorf("data volume: %w", err)
		}
	}

	// What scripts/demo.sh marks a root it installed with.
	for _, f := range []string{".system-volume", "private/var/.data-volume"} {
		if err := os.WriteFile(filepath.Join(*root, f), nil, 0o644); err != nil {
			return err
		}
	}
	if remoteSrc != nil {
		fmt.Fprintf(os.Stderr, "fwprep: remote IPSW fetched %d of %d bytes\n", remoteSrc.fetchedBytes(), remoteSrc.size)
	}
	if !*keep && !*local && *remote == "" {
		for _, name := range []string{fw.systemImage, fw.cryptexImage, fw.appCryptexImage} {
			if name == "" {
				continue
			}
			os.Remove(img(name))
			os.Remove(img(name) + ".key")
		}
	}
	step("done")
	return nil
}

func progressBytes(files, bytes int64) { fmt.Printf("progress %d %d\n", bytes, files) }

func writePlist(path string, v any) error {
	b, err := plist.Marshal(v, plist.BinaryFormat)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func lastLines(b []byte, n int) string {
	lines := bytes.Split(bytes.TrimSpace(b), []byte("\n"))
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return string(bytes.Join(lines, []byte("\n")))
}
