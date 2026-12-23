// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

// lifecycleCmd restores the firmware's launch policies to an existing reduced
// installation. Only this directory is read from the system volume.
func lifecycleCmd(args []string) error {
	fl := flag.NewFlagSet("lifecycle", flag.ContinueOnError)
	root := fl.String("root", "", "existing guest root")
	device := fl.String("device", phoneDevice, "firmware model")
	url := fl.String("remote-ipsw", "", "firmware IPSW URL")
	if err := fl.Parse(args); err != nil {
		return err
	}
	fw, ok := firmwares[*device]
	if !ok || (*device != phoneDevice && *device != "iPad14,1") || *root == "" || *url == "" {
		return fmt.Errorf("lifecycle requires an iPhone or iPad root and its IPSW URL")
	}
	parent := filepath.Join(*root, "System/Library")
	target := filepath.Join(parent, "LifecyclePolicy")
	if lifecyclePresent(target) {
		return nil
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return fmt.Errorf("incomplete lifecycle policy at %s", target)
	}
	if _, err := os.Stat(filepath.Join(parent, "xpc")); err != nil {
		return fmt.Errorf("not a prepared guest root: %w", err)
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
	stage, err := os.MkdirTemp(parent, ".idroid-lifecycle-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	fmt.Println("step lifecycle")
	if err := extract(img, "System/Library/LifecyclePolicy", stage, extractOptions{}, nil); err != nil {
		return fmt.Errorf("extract lifecycle policy: %w", err)
	}
	if !lifecyclePresent(stage) {
		return fmt.Errorf("firmware lifecycle policy is incomplete")
	}
	if err := os.Rename(stage, target); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "fwprep: restored lifecycle policy, fetched %d bytes\n", src.fetchedBytes())
	return nil
}

func lifecyclePresent(path string) bool {
	domains, err := os.Stat(filepath.Join(path, "domains.plist"))
	if err != nil || !domains.Mode().IsRegular() {
		return false
	}
	attributes, err := os.Stat(filepath.Join(path, "DomainAttributes"))
	return err == nil && attributes.IsDir()
}
