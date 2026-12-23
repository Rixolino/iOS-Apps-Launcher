// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

// hidPluginsCmd restores the firmware's HID service plugins to an existing
// reduced installation so backboardd can open the touchscreen and button
// IOHIDEventService nodes. Only System/Library/HIDPlugins/ServicePlugins is
// read from the system volume so any host-installed ServiceFilters stay intact.
func hidPluginsCmd(args []string) error {
	fl := flag.NewFlagSet("hidplugins", flag.ContinueOnError)
	root := fl.String("root", "", "existing guest root")
	device := fl.String("device", phoneDevice, "firmware model")
	url := fl.String("remote-ipsw", "", "firmware IPSW URL")
	if err := fl.Parse(args); err != nil {
		return err
	}
	fw, ok := firmwares[*device]
	if !ok || (*device != phoneDevice && *device != "iPad14,1") || *root == "" || *url == "" {
		return fmt.Errorf("hidplugins requires an iPhone or iPad root and its IPSW URL")
	}
	parent := filepath.Join(*root, "System/Library/HIDPlugins")
	target := filepath.Join(parent, "ServicePlugins")
	if hidPluginsPresent(parent) {
		return nil
	}
	if _, err := os.Stat(filepath.Join(*root, "System/Library/xpc")); err != nil {
		return fmt.Errorf("not a prepared guest root: %w", err)
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return fmt.Errorf("incomplete HID service plugins at %s", target)
	}
	workers = 2
	src, err := openRangeIPSW(*url)
	if err != nil {
		return err
	}
	if src.size != fw.ipswSize {
		return fmt.Errorf("wrong IPSW size: %d", src.size)
	}
	archive, err := parseLocalIPSW(src, src.size, []ipswMember{{fw.systemImage, fw.systemSize, true}})
	if err != nil {
		return err
	}
	reader, size, err := archive.section(fw.systemImage)
	if err != nil {
		return err
	}
	img, err := openImageSource(fw.systemImage, reader, size)
	if err != nil {
		return err
	}
	defer img.Close()
	stage, err := os.MkdirTemp(parent, ".idroid-hidplugins-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	fmt.Println("step hidplugins")
	if err := extract(img, "System/Library/HIDPlugins/ServicePlugins", stage, extractOptions{}, nil); err != nil {
		return fmt.Errorf("extract HID service plugins: %w", err)
	}
	entries, err := os.ReadDir(stage)
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("firmware HID service plugins are incomplete")
	}
	if err := os.Rename(stage, target); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "fwprep: restored HID service plugins, fetched %d bytes\n", src.fetchedBytes())
	return nil
}

func hidPluginsPresent(hidDir string) bool {
	servicePlugins := filepath.Join(hidDir, "ServicePlugins")
	info, err := os.Stat(servicePlugins)
	if err != nil || !info.IsDir() {
		return false
	}
	entries, err := os.ReadDir(servicePlugins)
	return err == nil && len(entries) > 0
}
