package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// dryRun runs install/install.sh --dry-run against a temporary boot folder
// whose config.txt has the given content. It returns the output, and whether
// the script succeeded.
func dryRun(t *testing.T, config string, args ...string) (string, bool) {
	t.Helper()
	return dryRunIn(t, t.TempDir(), config, args...)
}

// dryRunIn is dryRun with the given boot folder.
func dryRunIn(t *testing.T, boot, config string, args ...string) (string, bool) {
	t.Helper()
	if config != "" {
		writeFile(t, filepath.Join(boot, "config.txt"), config, 0o644)
	}
	cmd := exec.Command("bash", append([]string{"../install/install.sh", "--dry-run"}, args...)...)
	// Without the file, the script leaves it out.
	cmd.Env = append(os.Environ(), "PHONIEGO_BOOT="+boot, "PHONIEGO_FSTAB="+filepath.Join(boot, "fstab"))
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// dryRunCmdline is dryRun with a cmdline.txt too. The script must succeed.
func dryRunCmdline(t *testing.T, config, cmdline string, args ...string) string {
	t.Helper()
	boot := t.TempDir()
	writeFile(t, filepath.Join(boot, "cmdline.txt"), cmdline, 0o644)
	out, ok := dryRunIn(t, boot, config, args...)
	if !ok {
		t.Fatal(out)
	}
	return out
}

const piConfig = "dtparam=audio=on\n"

func TestInstallWithoutSoundOptionsSetsUpTheTestedBox(t *testing.T) {
	out, ok := dryRun(t, piConfig)
	if !ok {
		t.Fatal(out)
	}
	for _, want := range []string{
		"dtparam=audio=on\n",
		"# PhonieGo begin\n[all]\ndtparam=spi=on\ndtoverlay=max98357a,sdmode-pin=8\ndtoverlay=spi0-1cs,cs0_pin=7\ngpio=25=op,dh\ndtoverlay=disable-bt\ndisable_splash=1\nboot_delay=0\n# PhonieGo end\n",
		"sound card: MAX98357A\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestInstallWithAnotherOverlayUsesThatSoundCard(t *testing.T) {
	out, ok := dryRun(t, piConfig, "--sound-overlay", "iqaudio-dacplus,unmute_amp", "--sound-card", "IQaudIODAC")
	if !ok {
		t.Fatal(out)
	}
	if !strings.Contains(out, "dtoverlay=iqaudio-dacplus,unmute_amp\n") || !strings.Contains(out, "sound card: IQaudIODAC\n") {
		t.Errorf("wrong sound setup:\n%s", out)
	}
	if strings.Contains(out, "max98357a") {
		t.Errorf("the amplifier of the tested box is still set up:\n%s", out)
	}
}

func TestInstallWithOnlyAnALSAIDAddsNoSoundOverlay(t *testing.T) {
	out, ok := dryRun(t, piConfig, "--sound-card", "Headphones")
	if !ok {
		t.Fatal(out)
	}
	if strings.Count(out, "dtoverlay=") != 1 || !strings.Contains(out, "dtoverlay=spi0-1cs,cs0_pin=7\n") {
		t.Errorf("only the reader's overlay is expected:\n%s", out)
	}
	if !strings.Contains(out, "sound card: Headphones\n") {
		t.Errorf("wrong sound card:\n%s", out)
	}
}

func TestInstallRefusesSoundOptionsThatContradictEachOther(t *testing.T) {
	for name, args := range map[string][]string{
		"amplifier pin for another card": {"--sound-card", "Headphones", "--amp-pin", "8"},
		"overlay without an ALSA ID":     {"--sound-overlay", "hifiberry-dac"},
		"overlay with a line break":      {"--sound-card", "X", "--sound-overlay", "a\ndtoverlay=b"},
		"ALSA ID with a space":           {"--sound-card", "My Card"},
	} {
		t.Run(name, func(t *testing.T) {
			out, ok := dryRun(t, piConfig, args...)
			if ok {
				t.Fatalf("expected a refusal:\n%s", out)
			}
			if strings.Contains(out, "# PhonieGo begin") {
				t.Errorf("a config was already made:\n%s", out)
			}
		})
	}
}

func TestInstallRefusesPinsOfTheHATOnlyIfItIsTheSoundCard(t *testing.T) {
	out, ok := dryRun(t, piConfig, "--reader-reset-pin", "18")
	if ok || !strings.Contains(out, "GPIO 18 is used by the sound of the HAT") {
		t.Errorf("the HAT's pin should be refused (ok=%v):\n%s", ok, out)
	}
	out, ok = dryRun(t, piConfig, "--reader-reset-pin", "18", "--sound-card", "Headphones")
	if !ok {
		t.Errorf("GPIO 18 is free with another sound card:\n%s", out)
	}
	if !strings.Contains(out, "18=the reset of the card reader") || strings.Contains(out, "the sound of the HAT") {
		t.Errorf("the used pins should be those of the reader only:\n%s", out)
	}
	// The pins of the card reader's SPI bus are used in every case.
	out, ok = dryRun(t, piConfig, "--reader-reset-pin", "10", "--sound-card", "Headphones")
	if ok {
		t.Errorf("GPIO 10 belongs to the reader's bus:\n%s", out)
	}
	// With the tested box, the amplifier pin must differ from the reader's.
	out, ok = dryRun(t, piConfig, "--amp-pin", "7")
	if ok {
		t.Errorf("amplifier and reader share a pin:\n%s", out)
	}
}

func TestInstallAgainWithAnotherSoundCardReplacesTheOldSetup(t *testing.T) {
	first, ok := dryRun(t, piConfig)
	if !ok {
		t.Fatal(first)
	}
	// The config.txt after the first run is what the second run starts from.
	config := first[strings.Index(first, "dtparam=audio=on") : strings.Index(first, "# PhonieGo end\n")+len("# PhonieGo end\n")]
	out, ok := dryRun(t, config, "--sound-card", "Headphones")
	if !ok {
		t.Fatal(out)
	}
	if strings.Contains(out, "max98357a") || strings.Count(out, "# PhonieGo begin") != 1 || !strings.Contains(out, "dtparam=audio=on\n") {
		t.Errorf("the old block should be replaced and the rest kept:\n%s", out)
	}
}

// stockConfig has the lines of a fresh Raspberry Pi OS that the trims touch.
const stockConfig = `dtparam=audio=on
camera_auto_detect=1
display_auto_detect=1
auto_initramfs=1
dtoverlay=vc4-kms-v3d
max_framebuffers=2
arm_boost=1
`

const stockCmdline = "console=serial0,115200 console=tty1 root=PARTUUID=19a001b4-02 rootfstype=ext4 fsck.repair=yes rootwait cfg80211.ieee80211_regdom=DE\n"

func TestInstallTrimsTheBoot(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline)
	for _, want := range []string{
		"\n#PhonieGo off# auto_initramfs=1\n",
		"\nconsole=tty1 root=PARTUUID=19a001b4-02 rootfstype=ext4 fsck.repair=yes rootwait cfg80211.ieee80211_regdom=DE quiet loglevel=3\n",
		"\nsnd_soc_bcm2835_i2s\nsnd_soc_max98357a\nsnd_soc_simple_card\nspi_bcm2835\nspidev\n",
		"rpi-swap-generator",
		"NetworkManager-wait-online",
		"\n#PhonieGo off# dtparam=audio=on\n",
		"\n#PhonieGo off# camera_auto_detect=1\n",
		"\n#PhonieGo off# display_auto_detect=1\n",
		"\n#PhonieGo off# dtoverlay=vc4-kms-v3d\n",
		"\narm_boost=1\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestInstallLoadsOnlyTheReadersDriversEarlyForAnotherSoundCard(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline, "--sound-card", "Headphones")
	if strings.Contains(out, "snd_soc") || !strings.Contains(out, "\nspi_bcm2835\nspidev\n") {
		t.Errorf("wrong drivers:\n%s", out)
	}
}

func TestInstallCanLeaveUnusedHardwareOn(t *testing.T) {
	section := func(out, name string) string {
		_, rest, ok := strings.Cut(out, "/"+name+"\n")
		if !ok {
			t.Fatalf("no %s in the output:\n%s", name, out)
		}
		body, _, _ := strings.Cut(rest, "\n== ")
		return body + "\n"
	}
	off := dryRunCmdline(t, stockConfig, stockCmdline)
	// Also when an earlier run has turned it off.
	for name, config := range map[string]string{"fresh": stockConfig, "turned off before": section(off, "config.txt")} {
		on := section(dryRunCmdline(t, config, section(off, "cmdline.txt"), "--hardware-on"), "config.txt")
		for _, line := range strings.Split(strings.TrimSpace(stockConfig), "\n") {
			if line != "auto_initramfs=1" && !strings.Contains("\n"+on, "\n"+line+"\n") {
				t.Errorf("%s: config.txt lacks %q:\n%s", name, line, on)
			}
		}
		if strings.Contains(on, "disable-bt") {
			t.Errorf("%s: Bluetooth is off:\n%s", name, on)
		}
	}
	if again := dryRunCmdline(t, section(off, "config.txt"), section(off, "cmdline.txt")); section(again, "config.txt") != section(off, "config.txt") ||
		section(again, "cmdline.txt") != section(off, "cmdline.txt") {
		t.Errorf("a second run changes the result:\n%s", again)
	}
}

func TestInstallKeepsTheOnboardSoundItIsToldToUse(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline, "--sound-card", "Headphones")
	if !strings.Contains(out, "\ndtparam=audio=on\n") {
		t.Errorf("the sound card in use is turned off:\n%s", out)
	}
}

// waitCommand is the command that holds back the drivers of the other
// hardware, empty if they aren't held back.
func waitCommand(out string) string {
	_, rest, _ := strings.Cut(out, "ExecStartPre=-/usr/bin/timeout 10 /bin/sh -c '")
	command, _, _ := strings.Cut(rest, "'\n")
	return command
}

func TestOtherDriversLoadAfterTheStartupSound(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline)
	_, rest, _ := strings.Cut(out, "Environment=PHONIEGO_STARTED_FILE=")
	started, _, _ := strings.Cut(rest, "\n")
	command := waitCommand(out)
	if started == "" || !strings.Contains(command, started) {
		t.Fatalf("nothing waits for the program's file:\n%s", out)
	}
	file := filepath.Join(t.TempDir(), "started")
	cmd := exec.Command("/bin/sh", "-c", strings.ReplaceAll(command, started, file))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
		t.Fatal("it doesn't wait")
	case <-time.After(300 * time.Millisecond):
	}
	writeFile(t, file, "", 0o644)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		cmd.Process.Kill()
		t.Fatal("it still waits after the startup sound")
	}
}

// Another sound card may need the drivers that are held back.
func TestDriversAreNotHeldBackForAnotherSoundCard(t *testing.T) {
	for _, args := range [][]string{{"--sound-card", "Headphones"}, {"--sound-card", "X", "--sound-overlay", "hifiberry-dac"}} {
		if out := dryRunCmdline(t, stockConfig, stockCmdline, args...); waitCommand(out) != "" {
			t.Errorf("%v: the drivers are held back:\n%s", args, out)
		}
	}
}

// mountData runs the command that the service mounts the data partition with,
// on a system where the check of the partition ends with the given exit code.
// It returns the commands that ran, and whether it succeeded.
func mountData(t *testing.T, mounted bool, checkExit string) (string, bool) {
	t.Helper()
	_, rest, ok := strings.Cut(dryRunCmdline(t, stockConfig, stockCmdline), "ExecStartPre=/bin/sh -c '")
	command, _, end := strings.Cut(rest, "'\n")
	if !ok || !end {
		t.Fatal("the service has no command that mounts the data partition")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	mountpoint := "exit 1"
	if mounted {
		mountpoint = "exit 0"
	}
	writeFile(t, filepath.Join(dir, "mountpoint"), "#!/bin/sh\n"+mountpoint+"\n", 0o755)
	writeFile(t, filepath.Join(dir, "fsck.ext4"), "#!/bin/sh\necho check \"$@\" >>"+log+"\nexit "+checkExit+"\n", 0o755)
	writeFile(t, filepath.Join(dir, "mount"), "#!/bin/sh\necho mount \"$@\" >>"+log+"\n", 0o755)
	cmd := exec.Command("/bin/sh", "-c", strings.ReplaceAll(command, "$$", "$")) // as systemd does
	cmd.Env = []string{"PATH=" + dir}
	err := cmd.Run()
	ran, _ := os.ReadFile(log)
	return string(ran), err == nil
}

func TestTheServiceMountsTheDataPartitionItself(t *testing.T) {
	const check, mount = "check -p /dev/mmcblk0p3\n", "mount -t ext4 -o noatime /dev/mmcblk0p3 /data\n"
	for name, c := range map[string]struct {
		mounted   bool
		checkExit string
		ran       string
		ok        bool
	}{
		"clean":                {false, "0", check + mount, true},
		"errors were repaired": {false, "1", check + mount, true},
		"cannot be repaired":   {false, "4", check, false},
		"already mounted":      {true, "0", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			if ran, ok := mountData(t, c.mounted, c.checkExit); ran != c.ran || ok != c.ok {
				t.Errorf("ok=%v, ran:\n%s", ok, ran)
			}
		})
	}
	// Waiting for systemd to find the partition took seconds.
	if out := dryRunCmdline(t, stockConfig, stockCmdline); strings.Contains(out, "RequiresMountsFor") {
		t.Errorf("the service still waits for systemd's mount:\n%s", out)
	}
}

// stockFstab is that of a fresh Raspberry Pi OS.
const stockFstab = `proc            /proc           proc    defaults          0       0
PARTUUID=22d631a0-01  /boot/firmware  vfat    defaults          0       2
PARTUUID=22d631a0-02  /               ext4    defaults,noatime  0       1
`

// dryRunFstab returns the fstab that the script makes from the given one.
func dryRunFstab(t *testing.T, fstab string) string {
	t.Helper()
	boot := t.TempDir()
	path := filepath.Join(boot, "fstab")
	writeFile(t, path, fstab, 0o644)
	out, ok := dryRunIn(t, boot, stockConfig)
	if !ok {
		t.Fatal(out)
	}
	_, rest, ok := strings.Cut(out, "== "+path+"\n")
	if !ok {
		t.Fatalf("no fstab in the output:\n%s", out)
	}
	body, _, _ := strings.Cut(rest, "\n== ")
	return body + "\n"
}

// mountOptions returns the type and the options of each mount point in an fstab.
func mountOptions(t *testing.T, fstab string) map[string][2]string {
	t.Helper()
	mounts := map[string][2]string{}
	for _, line := range strings.Split(fstab, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) != 6 {
			t.Fatalf("not a valid line: %q", line)
		}
		if _, twice := mounts[f[1]]; twice {
			t.Errorf("%s is mounted twice:\n%s", f[1], fstab)
		}
		mounts[f[1]] = [2]string{f[2], f[3]}
	}
	return mounts
}

func TestTheInstalledSystemIsReadOnly(t *testing.T) {
	mounts := mountOptions(t, dryRunFstab(t, stockFstab))
	for dir, want := range map[string][2]string{
		"/":              {"ext4", "ro,noatime"},
		"/boot/firmware": {"vfat", "ro"},
		"/proc":          {"proc", "defaults"},
	} {
		if mounts[dir] != want {
			t.Errorf("%s = %v, want %v", dir, mounts[dir], want)
		}
	}
	// What the system writes while it runs. Each needs a limit, because the
	// box has little memory.
	for _, dir := range []string{"/var/log", "/var/tmp", "/var/lib/NetworkManager"} {
		if m := mounts[dir]; m[0] != "tmpfs" || !strings.Contains(m[1], "size=") {
			t.Errorf("%s = %v, want it in memory with a size limit", dir, m)
		}
	}
}

func TestInstallAgainKeepsTheReadOnlySystem(t *testing.T) {
	first := dryRunFstab(t, stockFstab)
	if again := dryRunFstab(t, first); again != first {
		t.Errorf("a second run changes the result:\n%s\ninstead of\n%s", again, first)
	}
	// From a version that let systemd mount the data partition, with an entry of the owner's.
	old := stockFstab + "LABEL=phoniego-data /data ext4 defaults,noatime 0 2\n# mine\nLABEL=stick /mnt vfat rw,nofail 0 0\n"
	fstab := dryRunFstab(t, old)
	mounts := mountOptions(t, fstab)
	if _, ok := mounts["/data"]; ok {
		t.Errorf("systemd still mounts the data partition:\n%s", fstab)
	}
	if !strings.Contains(fstab, "\n# mine\nLABEL=stick /mnt vfat rw,nofail 0 0\n") {
		t.Errorf("the owner's entry changed:\n%s", fstab)
	}
	// Someone made the system writable for good.
	if m := mountOptions(t, dryRunFstab(t, strings.Replace(stockFstab, "defaults,noatime", "noatime,rw", 1)))["/"]; m[1] != "ro,noatime" {
		t.Errorf("/ has the options %q", m[1])
	}
}

func TestTheSystemLogStaysInMemoryWithALimit(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline)
	if !strings.Contains(out, "\n[Journal]\nStorage=volatile\nRuntimeMaxUse=16M\n") {
		t.Errorf("no limit for the system log in memory:\n%s", out)
	}
}

func TestInstallTurnsOffJobsThatWriteToTheSystem(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline)
	for _, timer := range []string{"apt-daily", "apt-daily-upgrade", "dpkg-db-backup", "logrotate", "man-db"} {
		if !strings.Contains(out, timer) {
			t.Errorf("%s still runs on the read-only system:\n%s", timer, out)
		}
	}
}

func TestInstalledBoxManagesWifiThroughNetworkManagerOnTheDataPartition(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline)
	for what, want := range map[string]string{
		"the service turns the real radio on":         "Environment=PHONIEGO_WIFI=networkmanager",
		"NetworkManager keeps its logins in the data": "[keyfile]\npath=/data/network\n",
		"NetworkManager starts after the mount":       "== /etc/systemd/system/NetworkManager.service.d/phoniego.conf\n[Unit]\nAfter=phoniego.service\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%s: missing %q in\n%s", what, want, out)
		}
	}
	// A rollback must still start: the radio is chosen by the environment, not a new flag.
	_, exec, _ := strings.Cut(out, "ExecStart=")
	exec, _, _ = strings.Cut(exec, "\n")
	if strings.Contains(exec, "wifi") || strings.Contains(exec, "network") {
		t.Errorf("an older program refuses unknown flags: %s", exec)
	}
}

func TestInstallLeavesNoTimerThatReconnectsTheWifi(t *testing.T) {
	out := dryRunCmdline(t, stockConfig, stockCmdline)
	if strings.Contains(out, "phoniego-wifi.service\n") || strings.Contains(out, "[Timer]") || strings.Contains(out, "OnUnitInactiveSec") {
		t.Fatalf("PhonieGo reconnects by itself, the timer would get in its way:\n%s", out)
	}
}

func TestInstallRemovesTheTimerOfABoxInstalledEarlier(t *testing.T) {
	units, bin := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(units, "timers.target.wants"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"phoniego-wifi.timer", "phoniego-wifi.service", "timers.target.wants/phoniego-wifi.timer", "phoniego.service"} {
		writeFile(t, filepath.Join(units, f), "[Unit]\n", 0o644)
	}
	calls := filepath.Join(bin, "calls")
	writeFile(t, filepath.Join(bin, "systemctl"), "#!/bin/bash\necho \"$*\" >>\""+calls+"\"\n", 0o755)
	cmd := exec.Command("bash", "-c", "source ../install/install.sh\nunits="+units+"\nremove_wifi_timer")
	cmd.Env = append(os.Environ(), "PHONIEGO_LIB=1", "PATH="+bin+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var left []string
	filepath.WalkDir(units, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			left = append(left, filepath.Base(path))
		}
		return err
	})
	if len(left) != 1 || left[0] != "phoniego.service" {
		t.Errorf("only the timer and its service go, left: %v", left)
	}
	log, _ := os.ReadFile(calls)
	for _, want := range []string{"disable --now phoniego-wifi.timer", "stop phoniego-wifi.service"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("the timer still runs until the restart: %q is missing in\n%s", want, log)
		}
	}
}

// loginsBox lays out the places where a box keeps Wi-Fi logins, in a temporary
// folder, and runs move_wifi_logins of the install script on them.
type loginsBox struct {
	t    *testing.T
	root string
}

func newLoginsBox(t *testing.T) loginsBox {
	root := t.TempDir()
	for _, d := range []string{"etc-nm", "run-nm", "netplan", "data", "tmp"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return loginsBox{t, root}
}

func (b loginsBox) path(parts ...string) string {
	return filepath.Join(append([]string{b.root}, parts...)...)
}

func (b loginsBox) write(name, content string) {
	writeFile(b.t, b.path(name), content, 0o600)
}

func (b loginsBox) move() (stderr string, ok bool) {
	b.t.Helper()
	script := `source ../install/install.sh
nm_etc=` + b.path("etc-nm") + ` nm_run=` + b.path("run-nm") + ` netplan_etc=` + b.path("netplan") + `
data=` + b.path("data") + ` tmp=` + b.path("tmp") + `
move_wifi_logins`
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(os.Environ(), "PHONIEGO_LIB=1")
	var errOut strings.Builder
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		b.t.Fatalf("%v\n%s\n%s", err, out, errOut.String())
	}
	return errOut.String(), true
}

func (b loginsBox) logins() map[string]string {
	files, _ := filepath.Glob(b.path("data", "network", "*"))
	out := map[string]string{}
	for _, f := range files {
		info, _ := os.Stat(f)
		if info.Mode().Perm() != 0o600 {
			b.t.Errorf("%s is %v: only root may read a login", f, info.Mode().Perm())
		}
		content, _ := os.ReadFile(f)
		out[filepath.Base(f)] = string(content)
	}
	if info, err := os.Stat(b.path("data", "network")); err != nil || info.Mode().Perm() != 0o700 {
		b.t.Errorf("the folder of the logins: %v %v", info, err)
	}
	return out
}

const netplanLogin = `[connection]
id=netplan-wlan0-Imager Home
uuid=aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee
type=wifi
interface-name=wlan0

[wifi]
mode=infrastructure
ssid=Imager Home

[wifi-security]
key-mgmt=wpa-psk
psk=imager-password

[user]
org.freedesktop.NetworkManager.origin=netplan
`

const netplanYaml = "network:\n  version: 2\n  wifis:\n    renderer: NetworkManager\n    wlan0:\n      access-points:\n        \"Imager Home\":\n          password: \"imager-password\"\n"

func TestInstallMovesTheLoginsOfImagerAndOfNetworkManagerToTheDataPartition(t *testing.T) {
	b := newLoginsBox(t)
	b.write("run-nm/netplan-wlan0-Imager Home.nmconnection", netplanLogin)
	b.write("netplan/90-NM-aaaaaaaa.yaml", netplanYaml)
	b.write("netplan/50-ethernet.yaml", "network:\n  version: 2\n  ethernets:\n    eth0:\n      dhcp4: true\n")
	b.write("etc-nm/Grandma.nmconnection", "[connection]\nid=Grandma\nuuid=11111111-2222-4333-8444-555555555555\ntype=wifi\n\n[wifi]\nssid=Grandma\n\n[wifi-security]\npsk=grandma-password\n")
	b.write("etc-nm/Cable.nmconnection", "[connection]\nid=Cable\ntype=ethernet\n")
	b.move()

	got := b.logins()
	if len(got) != 2 {
		t.Fatalf("want the two Wi-Fi logins, got %v", got)
	}
	imager := got["aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.nmconnection"]
	if !strings.Contains(imager, "id=Imager Home\n") || !strings.Contains(imager, "psk=imager-password") || strings.Contains(imager, "[user]") || strings.Contains(imager, "netplan") {
		t.Errorf("the login of Imager should be a login of NetworkManager under the network's name:\n%s", imager)
	}
	if !strings.Contains(got["Grandma.nmconnection"], "psk=grandma-password") {
		t.Errorf("Grandma: %v", got)
	}
	if _, err := os.Stat(b.path("etc-nm/Grandma.nmconnection")); err == nil {
		t.Error("NetworkManager no longer sees /etc: the login must not be left there")
	}
	if _, err := os.Stat(b.path("etc-nm/Cable.nmconnection")); err != nil {
		t.Error("only Wi-Fi logins move")
	}
	if _, err := os.Stat(b.path("netplan/90-NM-aaaaaaaa.yaml")); err == nil {
		t.Error("netplan would create the login of Imager a second time")
	}
	if _, err := os.Stat(b.path("netplan/50-ethernet.yaml")); err != nil {
		t.Error("netplan files without Wi-Fi stay")
	}
}

func TestInstallAgainKeepsAllKnownNetworks(t *testing.T) {
	b := newLoginsBox(t)
	b.write("run-nm/netplan-wlan0-Imager Home.nmconnection", netplanLogin)
	b.write("netplan/90-NM-aaaaaaaa.yaml", netplanYaml)
	b.move()
	// Networks added in the web UI, a changed password, and a login that
	// an older version of the script left behind in /etc.
	b.write("data/network/bbbbbbbb-bbbb-4ccc-8ddd-eeeeeeeeeeee.nmconnection", "[connection]\nid=Cafe\nuuid=bbbbbbbb-bbbb-4ccc-8ddd-eeeeeeeeeeee\ntype=wifi\n\n[wifi]\nssid=Cafe\n")
	b.write("data/network/aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.nmconnection", "[connection]\nid=Imager Home\nuuid=aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee\ntype=wifi\n\n[wifi]\nssid=Imager Home\n\n[wifi-security]\npsk=changed\n")
	b.write("etc-nm/Imager Home.nmconnection", "[connection]\nid=Imager Home\ntype=wifi\n")
	before := b.logins()
	b.move()
	b.move()
	after := b.logins()
	if len(after) != len(before)+1 { // the one from /etc is new
		t.Fatalf("before %v, after %v", before, after)
	}
	for name, content := range before {
		if after[name] != content {
			t.Errorf("%s changed:\n%s\n---\n%s", name, content, after[name])
		}
	}
}

func TestInstallKeepsTheNetplanFileIfItsLoginCannotBeMoved(t *testing.T) {
	b := newLoginsBox(t) // NetworkManager hasn't generated the copy
	b.write("netplan/90-NM-aaaaaaaa.yaml", netplanYaml)
	stderr, _ := b.move()
	if _, err := os.Stat(b.path("netplan/90-NM-aaaaaaaa.yaml")); err != nil {
		t.Error("the only copy of the login would be gone")
	}
	if !strings.Contains(stderr, "stays") {
		t.Errorf("the owner should be told: %q", stderr)
	}
}

// hotspotBoxFiles runs keep_hotspot of the install script on a temporary data
// folder and returns the password it chose.
func keepHotspot(t *testing.T, data string) string {
	t.Helper()
	tmp := t.TempDir()
	script := `source ../install/install.sh
data=` + data + ` tmp=` + tmp + `
keep_hotspot
printf '%s' "$hotspot_password"`
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(os.Environ(), "PHONIEGO_LIB=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return string(out)
}

func TestInstallMakesARandomHotspotPasswordWithoutConfusingCharactersAndKeepsIt(t *testing.T) {
	data := t.TempDir()
	first := keepHotspot(t, data)
	if len(first) < 12 || strings.Trim(first, "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789") != "" {
		t.Fatalf("a password of at least 12 characters without 0 O o 1 l I: %q", first)
	}
	file := filepath.Join(data, "hotspot.json")
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("only root reads the password: %v %v", info, err)
	}
	content, _ := os.ReadFile(file)
	if !strings.Contains(string(content), `"password": "`+first+`"`) || !strings.Contains(string(content), `"version": 1`) || !strings.Contains(string(content), `"enabled": true`) {
		t.Fatalf("%s", content)
	}
	if second := keepHotspot(t, data); second != first {
		t.Fatalf("running again changed the password: %q, then %q", first, second)
	}
	if again, _ := os.ReadFile(file); string(again) != string(content) {
		t.Fatalf("the file changed:\n%s", again)
	}
	if other := keepHotspot(t, t.TempDir()); other == first {
		t.Fatal("each box has a password of its own")
	}
}

func TestInstallKeepsAHotspotThatTheOwnerTurnedOffAndAPasswordSetInTheWebUI(t *testing.T) {
	data := t.TempDir()
	file := filepath.Join(data, "hotspot.json")
	writeFile(t, file, "{\n  \"version\": 1,\n  \"enabled\": false,\n  \"password\": \"My own secret\"\n}\n", 0o600)
	if got := keepHotspot(t, data); got != "My own secret" {
		t.Fatalf("%q", got)
	}
	// Turned off in the web UI without a password: it gets one, and stays off.
	file2 := filepath.Join(t.TempDir(), "hotspot.json")
	writeFile(t, file2, "{\"version\":1,\"enabled\":false}", 0o600)
	pw := keepHotspot(t, filepath.Dir(file2))
	content, _ := os.ReadFile(file2)
	if !strings.Contains(string(content), `"enabled": false`) || !strings.Contains(string(content), pw) {
		t.Fatalf("%s", content)
	}
}

func TestInstallKeepsAHotspotPasswordWithCharactersThatTheFileEscapes(t *testing.T) {
	b, data, _ := hotspotBox(t, "")
	const own = `Tom&Jerry<3>"x\y`
	if code, body := newBrowser(t).post(b, "/api/wifi/hotspot", "password", own); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	before := hotspotFile(t, data)
	if got := keepHotspot(t, data); got != own {
		t.Fatalf("want %q, got %q", own, got)
	}
	if after := hotspotFile(t, data); after != before {
		t.Fatalf("the file changed:\n%s", after)
	}
}

func TestInstallTellsTheHotspotAndWarnsWithoutAWifiCountry(t *testing.T) {
	noCountry := strings.Replace(stockCmdline, " cfg80211.ieee80211_regdom=DE", "", 1)
	out := dryRunCmdline(t, stockConfig, noCountry, "--name", "kitchenbox")
	for _, want := range []string{"hotspot: name kitchenbox", "10.42.0.1", "no Wi-Fi country", "raspi-config nonint do_wifi_country"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	withCountry := dryRunCmdline(t, stockConfig, stockCmdline)
	if strings.Contains(withCountry, "no Wi-Fi country") {
		t.Errorf("a country is set:\n%s", withCountry)
	}
}

func TestInstallLeavesTheFinalMessageWithNameAndPasswordOfTheHotspot(t *testing.T) {
	script, err := os.ReadFile("../install/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Hotspot name:     $name`, `Hotspot password: $hotspot_password`, `http://$hotspot_address`, "dnsmasq-base", "wpasupplicant", "iw"} {
		if !strings.Contains(string(script), want) {
			t.Errorf("missing %q", want)
		}
	}
}
