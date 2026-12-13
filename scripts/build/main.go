// Command build builds the app for distribution, into dist/<os>-<arch>/.
//
//	go run ./scripts/build                    # the app and every package mygo.json names
//	go run ./scripts/build --format deb       # the Debian package alone
//	go run ./scripts/build --format deb,rpm   # the Debian and the RPM package
//	go run ./scripts/build --format arch      # the Arch Linux package (*.pkg.tar.zst)
//	go run ./scripts/build --installer        # with the Windows installer (on Windows)
//
// It is the one way to build a release: mygo build is run from here, with
// the version of the CLI that go.mod's library has, and is not run by hand.
//
// The formats are those of Linux. The app itself and its archive with
// install.sh are always built: the packages are made of them.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// mygoVersion is the version of github.com/egoist/mygo in go.mod: the CLI
// that builds must be the library's.
const mygoVersion = "v0.10.0"

// root finds the project's folder, the one with mygo.json, from the working
// folder up.
func root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "mygo.json")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("mygo.json not found: run from the project's folder")
		}
		dir = parent
	}
}

// run runs a command in dir with env added to the environment, its output
// going to the terminal.
func run(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// mygoBuild builds the app with mygo build, for the system in env or the
// one this runs on. The CLI is run at the library's version whether one is
// installed or not: an installed one may be of another.
//
// The Windows installer is left out unless installer is set: making it
// takes NSIS, which mygo build downloads when it is not installed.
func mygoBuild(dir string, env []string, installer bool) error {
	args := []string{"run", "github.com/egoist/mygo/cmd/mygo@" + mygoVersion, "build"}
	if !installer {
		args = append(args, "-skip-installer")
	}
	return run(dir, env, "go", args...)
}

// formats are the packages --format takes.
var formats = []string{"deb", "rpm", "arch"}

// parseFormats reads the value of --format: the packages to build, each
// named once.
func parseFormats(value string) (map[string]bool, error) {
	want := map[string]bool{}
	for _, name := range strings.Split(value, ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		if !slices.Contains(formats, name) {
			return nil, fmt.Errorf("--format: unknown format %q (of %s)", name, strings.Join(formats, ", "))
		}
		want[name] = true
	}
	if len(want) == 0 {
		return nil, errors.New("--format: no format named (of " + strings.Join(formats, ", ") + ")")
	}
	return want, nil
}

// remove removes the files in dir that match the patterns.
func remove(dir string, patterns ...string) error {
	for _, pattern := range patterns {
		found, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, p := range found {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// archPackage makes the Arch Linux package of the Linux build in dist:
// mygo build writes the PKGBUILD and the archive it packages, but not the
// package itself, which makepkg makes of them.
func archPackage(dist string) error {
	if _, err := os.Stat(filepath.Join(dist, "PKGBUILD")); err != nil {
		return fmt.Errorf("mygo build wrote no PKGBUILD (is pkgbuild among linux.formats of mygo.json?): %w", err)
	}
	// makepkg works in its own folders, which are not part of the build.
	work, err := os.MkdirTemp("", "ovr-booter-pkg-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	// -d: the app is built already, so packaging it takes none of what it
	// runs with. pacman installs the dependencies as it installs the package.
	env := []string{"BUILDDIR=" + work, "SRCDEST=" + work, "PKGDEST=" + dist}
	if err := run(dist, env, "makepkg", "-f", "-d"); err != nil {
		return err
	}
	if made, _ := filepath.Glob(filepath.Join(dist, "*.pkg.tar.zst")); len(made) == 0 {
		return errors.New("makepkg made no package")
	}
	return nil
}

// list prints the packages and the archive in dist.
func list(dir, dist string) {
	for _, pattern := range []string{"*.tar.gz", "*.deb", "*.rpm", "*.pkg.tar.zst"} {
		found, _ := filepath.Glob(filepath.Join(dist, pattern))
		for _, p := range found {
			if info, err := os.Stat(p); err == nil {
				rel, _ := filepath.Rel(dir, p)
				fmt.Printf("  %-58s %5.1f MB\n", rel, float64(info.Size())/(1<<20))
			}
		}
	}
}

// build builds the app. want names the packages to leave in dist, nil for
// what mygo build writes by itself. installer adds the Windows installer.
func build(want map[string]bool, installer bool) error {
	if want != nil && runtime.GOOS != "linux" {
		return errors.New("--format: the packages are those of Linux, and are built there")
	}
	if installer && runtime.GOOS != "windows" {
		return errors.New("--installer: the installer is that of Windows, and is built there")
	}
	if want["arch"] {
		if _, err := exec.LookPath("makepkg"); err != nil {
			return errors.New("--format arch: makepkg not found")
		}
	}
	dir, err := root()
	if err != nil {
		return err
	}

	var env []string
	if want != nil {
		// The packages are of this build, wherever the variables point.
		env = []string{"GOOS=linux", "GOARCH=amd64"}
	}
	dist := filepath.Join(dir, "dist", "linux-amd64")
	if want != nil {
		// Packages built before are not this build's.
		if err := remove(dist, "*.deb", "*.rpm", "*.pkg.tar.zst"); err != nil {
			return err
		}
	}
	if err := mygoBuild(dir, env, installer); err != nil {
		return err
	}
	if want == nil {
		return nil
	}

	// mygo build writes the packages mygo.json names, and has no flag to
	// choose among them: those not asked for are taken out again.
	if want["arch"] {
		if err := archPackage(dist); err != nil {
			return err
		}
	}
	var drop []string
	if !want["deb"] {
		drop = append(drop, "*.deb")
	}
	if !want["rpm"] {
		drop = append(drop, "*.rpm")
	}
	// The PKGBUILD and its icons were only there for makepkg.
	drop = append(drop, "PKGBUILD", "*-256x256.png", "*-512x512.png")
	if err := remove(dist, drop...); err != nil {
		return err
	}
	fmt.Println()
	list(dir, dist)
	return nil
}

func main() {
	format := flag.String("format", "", "the Linux packages to build, comma separated: "+strings.Join(formats, ", ")+" (default: those of mygo.json)")
	installer := flag.Bool("installer", false, "also build the Windows installer (<name>-setup-<version>-<arch>.exe), on Windows")
	flag.Parse()
	var want map[string]bool
	if *format != "" {
		var err error
		if want, err = parseFormats(*format); err != nil {
			fmt.Fprintln(os.Stderr, "build:", err)
			os.Exit(2)
		}
	}
	if err := build(want, *installer); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
}
