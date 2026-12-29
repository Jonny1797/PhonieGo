// Package update installs a new release of PhonieGo and MPD next to the
// previous one, switches to it and goes back if it doesn't start properly.
//
// Layout of the program folder (/opt/phoniego on a box):
//
//	releases/<version>/phoniego, mpd
//	current  -> releases/<version>   what the service runs
//	previous -> releases/<version>   what "rollback" returns to
//
// Every step is a rename or a symlink swap, so a power cut leaves either the
// old or the new version, never half of one. Only one update or rollback runs at
// a time, and each records what it does in the status folder.
package update

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// DefaultBase is where the latest release is downloaded from.
const DefaultBase = "https://github.com/Jonny1797/PhonieGo/releases"

// Config says where things are. Everything but Dir has a default.
type Config struct {
	Dir        string        // program folder
	Version    string        // release tag, default: the latest
	BaseURL    string        // default: DefaultBase
	Service    string        // systemd service, default: phoniego
	Systemctl  string        // default: systemctl
	HealthURL  string        // must answer 200 when the program runs, default: http://127.0.0.1/
	HealthWait time.Duration // how long the new version may take to start, default 20 s
	Stable     time.Duration // how long it must keep running, default 5 s
	OSUpdates  bool          // also run the OS updates
	Apt        string        // default: apt-get
	Mount      string        // default: mount
	ProcMounts string        // default: /proc/mounts
	StatusDir  string        // where progress is recorded, default: DefaultStatusDir
	Request    string        // names the request of the web UI that started the run
	Out        io.Writer

	status Status
}

func (c *Config) defaults() {
	set := func(s *string, v string) {
		if *s == "" {
			*s = v
		}
	}
	set(&c.BaseURL, DefaultBase)
	set(&c.Service, "phoniego")
	set(&c.Systemctl, "systemctl")
	set(&c.HealthURL, "http://127.0.0.1/")
	set(&c.Apt, "apt-get")
	set(&c.Mount, "mount")
	set(&c.ProcMounts, "/proc/mounts")
	set(&c.StatusDir, DefaultStatusDir)
	if c.HealthWait == 0 {
		c.HealthWait = 20 * time.Second
	}
	if c.Stable == 0 {
		c.Stable = 5 * time.Second
	}
	if c.Out == nil {
		c.Out = io.Discard
	}
}

func (c *Config) say(format string, a ...any) { fmt.Fprintf(c.Out, format+"\n", a...) }

// Update installs the release and restarts. If the new version doesn't run
// properly, the old one is restored and an error is returned.
func Update(c Config) error { return c.run(OpUpdate, c.update) }

func (c *Config) update() error {
	if _, err := target(c.Dir, "current"); err != nil {
		return fmt.Errorf("no installed version found in %s: %w", c.Dir, err)
	}
	// The download goes into the program folder, so it must be writable first.
	if err := c.makeWritable("/"); err != nil {
		return err
	}
	tmp := filepath.Join(c.Dir, "download")
	os.RemoveAll(tmp) // leftovers of an earlier try
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	version, binary, mpdArchive, err := c.download(tmp)
	if err != nil {
		return err
	}
	old, _ := target(c.Dir, "current")
	if old == version {
		c.say("Already running %s, nothing to do.", version)
		c.status.Result = ResultAlreadyRunning
		return nil
	}
	c.phase(PhaseInstalling)
	if err := c.unpack(tmp, mpdArchive); err != nil {
		return err
	}
	c.say("Installing %s", version)
	if err := c.stage(tmp, binary, version); err != nil {
		return err
	}
	if c.OSUpdates {
		c.say("Running the OS updates. They cannot be undone, not even by going back.")
		for _, args := range [][]string{{"update"}, {"-y", "upgrade"}} {
			if err := c.runApt(tmp, args...); err != nil {
				os.RemoveAll(c.release(version))
				return fmt.Errorf("the OS updates failed, PhonieGo was not changed: %w", err)
			}
		}
	}
	oldPrevious, _ := target(c.Dir, "previous")
	if err := c.switchTo(version, old); err != nil {
		return err
	}
	c.phase(PhaseRestarting)
	if err := c.restartAndCheck(); err != nil {
		c.say("The new version doesn't start properly: %v", err)
		c.say("Going back to %s", old)
		c.phase(PhaseGoingBack)
		if e := c.switchTo(old, oldPrevious); e != nil {
			return fmt.Errorf("going back failed: %w (after: %v)", e, err)
		}
		if e := c.restartAndCheck(); e != nil {
			return fmt.Errorf("going back to %s failed too: %w (after: %v)", old, e, err)
		}
		os.RemoveAll(c.release(version))
		c.prune()
		return resultError{ResultStartFailed, fmt.Errorf("%s doesn't start properly, %s runs again: %w", version, old, err)}
	}
	c.status.Result = ResultUpdated
	c.prune()
	c.say("Now running %s. Go back with: sudo phoniego rollback", version)
	return nil
}

// Rollback goes back to the previous version.
func Rollback(c Config) error { return c.run(OpRollback, c.rollback) }

func (c *Config) rollback() error {
	cur, err := target(c.Dir, "current")
	if err != nil {
		return fmt.Errorf("no installed version found in %s: %w", c.Dir, err)
	}
	prev, err := target(c.Dir, "previous")
	if err != nil {
		return errors.New("there is no previous version to go back to")
	}
	if err := c.makeWritable("/"); err != nil {
		return err
	}
	c.say("Going back to %s", prev)
	// The two swap places, so that going back again returns to this version.
	if err := c.switchTo(prev, cur); err != nil {
		return err
	}
	c.phase(PhaseRestarting)
	if err := c.restartAndCheck(); err != nil {
		c.say("%s doesn't start properly: %v", prev, err)
		c.phase(PhaseGoingBack)
		if e := c.switchTo(cur, prev); e != nil {
			return fmt.Errorf("undoing failed: %w (after: %v)", e, err)
		}
		if e := c.restartAndCheck(); e != nil {
			return fmt.Errorf("%s doesn't start either: %w (after: %v)", cur, e, err)
		}
		return resultError{ResultStartFailed, fmt.Errorf("%s doesn't start properly, %s runs again: %w", prev, cur, err)}
	}
	c.status.Result = ResultRolledBack
	c.say("Now running %s.", prev)
	return nil
}

func (c *Config) release(version string) string {
	return filepath.Join(c.Dir, "releases", version)
}

// target returns the version a link points to.
func target(dir, link string) (string, error) {
	t, err := os.Readlink(filepath.Join(dir, link))
	if err != nil {
		return "", err
	}
	v := filepath.Base(t)
	if _, err := os.Stat(filepath.Join(dir, "releases", v)); err != nil {
		return "", err
	}
	return v, nil
}

// download fetches the checksums and the files into tmp and verifies them.
func (c *Config) download(tmp string) (version, binary, mpdArchive string, err error) {
	base := filesURL(c.BaseURL, c.Version)
	c.say("Downloading the release from %s", base)
	c.phase(PhaseDownloading)
	_, err = fetch(base+"/SHA256SUMS", filepath.Join(tmp, "SHA256SUMS"))
	if err != nil {
		return "", "", "", fmt.Errorf("can't download the release: %w", err)
	}
	f, err := os.Open(filepath.Join(tmp, "SHA256SUMS"))
	if err != nil {
		return "", "", "", err
	}
	defer f.Close()
	want := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if strings.Contains(name, "/") {
			continue
		}
		v, isPhoniego := versionOf(name)
		switch {
		case isPhoniego:
			binary, version = name, v
		case strings.HasPrefix(name, "mpd-") && strings.HasSuffix(name, "_linux_arm64.tar.xz"):
			mpdArchive = name
		default:
			continue
		}
		want[name] = fields[0]
	}
	if binary == "" || mpdArchive == "" || version == "" || strings.ContainsAny(version, "/\\") || strings.HasPrefix(version, ".") {
		return "", "", "", errors.New("the release has no PhonieGo or no MPD for this system")
	}
	c.status.To = version
	c.record()
	for _, name := range []string{binary, mpdArchive} {
		sum, err := fetch(base+"/"+name, filepath.Join(tmp, name))
		if err != nil {
			return "", "", "", fmt.Errorf("can't download %s: %w", name, err)
		}
		if !strings.EqualFold(sum, want[name]) {
			return "", "", "", resultError{ResultDamaged, fmt.Errorf("%s is damaged or incomplete (checksum mismatch), nothing was changed", name)}
		}
	}
	return version, binary, mpdArchive, nil
}

// fetch downloads url into path and returns the SHA-256 of what arrived. A
// download that ends early is an error.
func fetch(url, path string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", resultError{ResultNoConnection, err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	out, err := os.Create(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	// The HTTP client returns an error if the body is shorter than announced.
	_, err = io.Copy(io.MultiWriter(out, h), resp.Body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		var disk *fs.PathError // writing failed, not the download
		if !errors.As(err, &disk) {
			err = resultError{ResultDamaged, err}
		}
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (c *Config) unpack(tmp, archive string) error {
	dir := filepath.Join(tmp, "mpd")
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	if out, err := exec.Command("tar", "xJf", filepath.Join(tmp, archive), "-C", dir, "--no-same-owner").CombinedOutput(); err != nil {
		return fmt.Errorf("can't unpack %s: %v: %s", archive, err, strings.TrimSpace(string(out)))
	}
	if st, err := os.Stat(filepath.Join(dir, "mpd")); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("%s contains no mpd", archive)
	}
	return nil
}

// stage puts the new version in place as a complete folder.
func (c *Config) stage(tmp, binary, version string) error {
	releases := filepath.Join(c.Dir, "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		return err
	}
	staging := c.release(version) + ".new"
	os.RemoveAll(staging)
	if err := os.Mkdir(staging, 0o755); err != nil {
		return err
	}
	for src, dst := range map[string]string{
		filepath.Join(tmp, binary):       "phoniego",
		filepath.Join(tmp, "mpd", "mpd"): "mpd",
	} {
		if err := copyFile(src, filepath.Join(staging, dst), 0o755); err != nil {
			os.RemoveAll(staging)
			return err
		}
	}
	// Libraries MPD needs and the system doesn't have yet.
	if out, err := exec.Command("ldd", filepath.Join(staging, "mpd")).CombinedOutput(); err == nil && strings.Contains(string(out), "not found") {
		if err := c.installPackages(tmp); err != nil {
			os.RemoveAll(staging)
			return err
		}
	}
	syncDir(staging)
	final := c.release(version)
	if cur, _ := target(c.Dir, "current"); cur == version {
		return errors.New("internal: replacing the running version")
	}
	os.RemoveAll(final) // an older copy of the same version
	if err := os.Rename(staging, final); err != nil {
		return err
	}
	syncDir(releases)
	return nil
}

func (c *Config) installPackages(tmp string) error {
	b, err := os.ReadFile(filepath.Join(tmp, "mpd", "runtime-packages.txt"))
	if err != nil {
		return errors.New("MPD needs libraries that are missing, and the release doesn't say which packages")
	}
	args := append([]string{"-y", "install", "--no-install-recommends"}, strings.Fields(string(b))...)
	if err := c.runApt(tmp, args...); err != nil {
		return fmt.Errorf("can't install the packages MPD needs: %w", err)
	}
	return nil
}

// runApt runs apt with its temporary files in tmp: building the initramfs of a
// new kernel needs more space than a box has in memory, where /var/tmp is. The
// boot partition is writable meanwhile.
func (c *Config) runApt(tmp string, args ...string) error {
	dir := filepath.Join(tmp, "apt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Like /tmp, because apt downloads as a user of its own.
	if err := os.Chmod(dir, 0o777|os.ModeSticky); err != nil {
		return err
	}
	if err := c.makeWritable(bootDir); err != nil {
		return err
	}
	defer c.restoreReadOnly(bootDir)
	cmd := exec.Command(c.Apt, args...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "TMPDIR="+dir)
	return c.runLogged(cmd)
}

// runLogged runs cmd with its output going where the updater's goes.
func (c *Config) runLogged(cmd *exec.Cmd) error {
	cmd.Stdout, cmd.Stderr = c.Out, c.Out
	// A package may leave a program running that keeps the output open.
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Run(); !errors.Is(err, exec.ErrWaitDelay) {
		return err
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func syncDir(path string) {
	if d, err := os.Open(path); err == nil {
		d.Sync()
		d.Close()
	}
}

// link points name at releases/version in one step.
func (c *Config) link(name, version string) error {
	tmp := filepath.Join(c.Dir, "."+name+".new")
	os.Remove(tmp)
	if err := os.Symlink(filepath.Join("releases", version), tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(c.Dir, name)); err != nil {
		return err
	}
	syncDir(c.Dir)
	return nil
}

// switchTo makes version current and previous the one to go back to. A power
// cut between the two links leaves a version that starts.
func (c *Config) switchTo(version, previous string) error {
	if previous != "" {
		if err := c.link("previous", previous); err != nil {
			return err
		}
	} else {
		os.Remove(filepath.Join(c.Dir, "previous"))
	}
	return c.link("current", version)
}

// prune removes every version but the current and the previous one.
func (c *Config) prune() {
	keep := map[string]bool{}
	for _, l := range []string{"current", "previous"} {
		if v, err := target(c.Dir, l); err == nil {
			keep[v] = true
		}
	}
	entries, _ := os.ReadDir(filepath.Join(c.Dir, "releases"))
	for _, e := range entries {
		if !keep[e.Name()] {
			os.RemoveAll(filepath.Join(c.Dir, "releases", e.Name()))
		}
	}
}

// bootDir is where the boot partition is mounted. Packages write kernels and initramfs to it.
const bootDir = "/boot/firmware"

// madeWritableFile in the status folder lists the mount points that an updater
// made writable and hasn't put back yet, one per line, maybe because it was
// killed.
const madeWritableFile = "made_writable"

func (c *Config) madeWritable() []string {
	b, _ := os.ReadFile(filepath.Join(c.StatusDir, madeWritableFile))
	return strings.Fields(string(b))
}

func (c *Config) noteWritable(mountPoints []string) error {
	path := filepath.Join(c.StatusDir, madeWritableFile)
	if len(mountPoints) == 0 {
		return os.Remove(path)
	}
	return writeReplacing(path, []byte(strings.Join(mountPoints, "\n")+"\n"))
}

// makeWritable remounts a mount point read-write if it is read-only.
// restoreReadOnly puts it back.
func (c *Config) makeWritable(mountPoint string) error {
	if !c.readOnly(mountPoint) {
		return nil
	}
	// Noted first: a run that is killed right after the remount leaves it too.
	before := c.madeWritable()
	if !slices.Contains(before, mountPoint) {
		if err := c.noteWritable(append(slices.Clone(before), mountPoint)); err != nil {
			c.say("Can't note that %s is made writable: %v", mountPoint, err)
		}
	}
	if err := c.remount("rw", mountPoint); err != nil {
		c.noteWritable(before)
		return fmt.Errorf("can't make %s writable: %w", mountPoint, err)
	}
	return nil
}

// restoreReadOnly makes the mount points read-only again that this run or a
// killed one made writable.
func (c *Config) restoreReadOnly(mountPoints ...string) {
	for _, m := range mountPoints {
		noted := c.madeWritable()
		if !slices.Contains(noted, m) {
			continue
		}
		exec.Command("sync").Run()
		if err := c.remount("ro", m); err != nil {
			c.say("%s is still writable: %v", m, err)
			c.say("Restart the box to make it read-only again: sudo reboot")
			continue
		}
		c.noteWritable(slices.DeleteFunc(noted, func(n string) bool { return n == m }))
	}
}

func (c *Config) remount(mode, mountPoint string) error {
	if out, err := exec.Command(c.Mount, "-o", "remount,"+mode, mountPoint).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (c *Config) readOnly(mountPoint string) bool {
	b, _ := os.ReadFile(c.ProcMounts)
	ro := false
	for _, line := range strings.Split(string(b), "\n") {
		// The last mount on a mount point is the visible one.
		if f := strings.Fields(line); len(f) >= 4 && f[1] == mountPoint {
			ro = slices.Contains(strings.Split(f[3], ","), "ro")
		}
	}
	return ro
}

func (c *Config) active() bool {
	return exec.Command(c.Systemctl, "is-active", "--quiet", c.Service).Run() == nil
}

func (c *Config) healthy() error {
	if !c.active() {
		return errors.New("the service isn't running")
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(c.HealthURL)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("the web server answers %s", resp.Status)
	}
	return nil
}

// restartAndCheck restarts the service and waits until it runs properly and
// keeps running for a while.
func (c *Config) restartAndCheck() error {
	// Without a pause the restart would come before the running program has
	// told its web pages that the box restarts.
	time.Sleep(2 * watchInterval)
	if out, err := exec.Command(c.Systemctl, "restart", c.Service).CombinedOutput(); err != nil {
		return fmt.Errorf("can't restart %s: %v: %s", c.Service, err, strings.TrimSpace(string(out)))
	}
	deadline := time.Now().Add(c.HealthWait)
	var err error
	for {
		if err = c.healthy(); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	end := time.Now().Add(c.Stable)
	for time.Now().Before(end) {
		time.Sleep(200 * time.Millisecond)
		if err := c.healthy(); err != nil {
			return fmt.Errorf("it stopped again: %w", err)
		}
	}
	return nil
}
