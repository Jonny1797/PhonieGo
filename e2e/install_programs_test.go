package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// installVersion runs install_programs of the install script for the release
// `version` against the program folder of b. The command link and the service
// go to temporary folders, and a fake systemctl keeps the real one out.
// extraPath is a folder of fake commands that come first.
func (b *updateBox) installVersion(version, extraPath string) (string, error) {
	b.t.Helper()
	dir := b.t.TempDir()
	writeFile(b.t, filepath.Join(dir, "files", "phoniego-"+version+"_linux_arm64"), mustRead(b.t, binary), 0o755)
	writeFile(b.t, filepath.Join(dir, "work", "mpd", "mpd"), fakeMPD(b.t), 0o755)
	writeFile(b.t, filepath.Join(dir, "work", "phoniego.service"), "[Unit]\n", 0o644)
	writeFile(b.t, filepath.Join(dir, "bin", "systemctl"), "#!/bin/sh\n", 0o755)
	script := "source ../install/install.sh\n" +
		"app=" + b.root + "\nunits=" + filepath.Join(dir, "units") + "\ncommand_link=" + filepath.Join(dir, "command") + "\n" +
		"phoniego=" + filepath.Join(dir, "files", "phoniego-"+version+"_linux_arm64") + "\ntmp=" + filepath.Join(dir, "work") + "\n" +
		"new_service() { :; }\ninstall_programs\n"
	if err := os.MkdirAll(filepath.Join(dir, "units"), 0o755); err != nil {
		b.t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", script)
	path := filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")
	if extraPath != "" {
		path = extraPath + ":" + path
	}
	cmd.Env = append(os.Environ(), "PHONIEGO_LIB=1", "PATH="+path)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	d, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(d)
}

func (b *updateBox) mustInstall(version string) {
	b.t.Helper()
	if out, err := b.installVersion(version, ""); err != nil {
		b.t.Fatalf("installing %s: %v\n%s", version, err, out)
	}
}

func (b *updateBox) mustRollback() {
	b.t.Helper()
	if out, err := b.run("rollback"); err != nil {
		b.t.Fatalf("rollback: %v\n%s", err, out)
	}
}

func TestUpgradeWithTheInstallScriptMakesTheOldVersionThePreviousOne(t *testing.T) {
	b := installedBox(t)
	b.mustInstall("v2")
	if got := b.link("current"); got != "releases/v2" {
		t.Fatalf("current = %q", got)
	}
	if got := b.link("previous"); got != "releases/v1" {
		t.Fatalf("previous = %q", got)
	}
	b.mustRollback()
	if got := b.link("current"); got != "releases/v1" {
		t.Errorf("rollback went to %q, want v1", got)
	}
	b.mustRollback()
	if got := b.link("current"); got != "releases/v2" {
		t.Errorf("rolling back again went to %q, want v2", got)
	}
}

func TestUpgradeAgainKeepsTheVersionBeforeTheLastOne(t *testing.T) {
	b := installedBox(t)
	b.mustInstall("v2")
	b.mustInstall("v3")
	if b.link("current") != "releases/v3" || b.link("previous") != "releases/v2" {
		t.Errorf("current %q, previous %q", b.link("current"), b.link("previous"))
	}
}

func TestInstallingTheRunningVersionKeepsThePrevious(t *testing.T) {
	b := installedBox(t)
	b.mustInstall("v2")
	b.mustInstall("v2")
	if b.link("current") != "releases/v2" || b.link("previous") != "releases/v1" {
		t.Errorf("current %q, previous %q", b.link("current"), b.link("previous"))
	}
}

func TestInstallingThePreviousVersionSwapsTheTwo(t *testing.T) {
	b := installedBox(t)
	b.mustInstall("v2")
	b.mustInstall("v1")
	if b.link("current") != "releases/v1" || b.link("previous") != "releases/v2" {
		t.Errorf("current %q, previous %q", b.link("current"), b.link("previous"))
	}
}

func TestFirstInstallationHasNoPreviousVersion(t *testing.T) {
	b := &updateBox{t: t, root: filepath.Join(t.TempDir(), "opt")}
	b.mustInstall("v1")
	if got := b.link("current"); got != "releases/v1" {
		t.Errorf("current = %q", got)
	}
	if _, err := os.Lstat(filepath.Join(b.root, "previous")); err == nil {
		t.Error("a first installation made a previous link")
	}
}

func TestInstallingOverACurrentLinkWithoutItsFolderPointsPreviousNowhere(t *testing.T) {
	b := &updateBox{t: t, root: filepath.Join(t.TempDir(), "opt")}
	if err := os.MkdirAll(b.root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("releases/v0", filepath.Join(b.root, "current")); err != nil {
		t.Fatal(err)
	}
	b.mustInstall("v1")
	if got := b.link("current"); got != "releases/v1" {
		t.Errorf("current = %q", got)
	}
	if _, err := os.Lstat(filepath.Join(b.root, "previous")); err == nil {
		t.Errorf("previous points to %q, which doesn't exist", b.link("previous"))
	}
}

func TestInstallStoppedBetweenTheLinksLeavesAVersionThatStartsAndTheNextRunCompletes(t *testing.T) {
	b := installedBox(t)
	// A power cut at the worst moment: switching "current" fails.
	fake := t.TempDir()
	real, _ := exec.LookPath("mv")
	writeFile(t, filepath.Join(fake, "mv"), "#!/bin/sh\ncase \"$*\" in *'/current.new '*) exit 1;; esac\nexec "+real+" \"$@\"\n", 0o755)
	if _, err := b.installVersion("v2", fake); err == nil {
		t.Fatal("the fake power cut didn't stop the script")
	}
	cur := b.link("current")
	if _, err := os.Stat(filepath.Join(b.root, cur, "phoniego")); err != nil {
		t.Fatalf("current %q doesn't lead to a complete version: %v", cur, err)
	}
	if strings.Contains(b.link("previous"), "v2") {
		t.Errorf("previous = %q", b.link("previous"))
	}
	b.mustInstall("v2")
	if b.link("current") != "releases/v2" || b.link("previous") != "releases/v1" {
		t.Errorf("after running again: current %q, previous %q", b.link("current"), b.link("previous"))
	}
}

func TestInstallSwitchesPreviousBeforeCurrent(t *testing.T) {
	// A power cut at either link must leave the running version in place. At
	// "current", "previous" already leads to it: the same order as an update.
	for cut, wantPrevious := range map[string]string{"previous": "releases/v1", "current": "releases/v2"} {
		t.Run("power cut at "+cut, func(t *testing.T) {
			b := installedBox(t)
			b.mustInstall("v2")
			if b.link("current") != "releases/v2" || b.link("previous") != "releases/v1" {
				t.Fatalf("before: current %q, previous %q", b.link("current"), b.link("previous"))
			}
			fake := t.TempDir()
			mv, err := exec.LookPath("mv")
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(fake, "mv"), "#!/bin/sh\ncase \"$*\" in *'/"+cut+".new '*) exit 1;; esac\nexec "+mv+" \"$@\"\n", 0o755)
			if _, err := b.installVersion("v3", fake); err == nil {
				t.Fatal("the fake power cut didn't stop the script")
			}
			if got := b.link("current"); got != "releases/v2" {
				t.Errorf("current = %q, want the version that ran", got)
			}
			if got := b.link("previous"); got != wantPrevious {
				t.Errorf("previous = %q, want %q", got, wantPrevious)
			}
		})
	}
}
