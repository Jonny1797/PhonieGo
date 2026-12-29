package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// dryRun runs install/install.sh --dry-run against a temporary boot folder
// whose config.txt has the given content. It returns the output, and whether
// the script succeeded.
func dryRun(t *testing.T, config string, args ...string) (string, bool) {
	t.Helper()
	boot := t.TempDir()
	if config != "" {
		writeFile(t, filepath.Join(boot, "config.txt"), config, 0o644)
	}
	cmd := exec.Command("bash", append([]string{"../install/install.sh", "--dry-run"}, args...)...)
	cmd.Env = append(os.Environ(), "PHONIEGO_BOOT="+boot)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// dryRunCmdline is dryRun with a cmdline.txt too.
func dryRunCmdline(t *testing.T, config, cmdline string, args ...string) string {
	t.Helper()
	boot := t.TempDir()
	writeFile(t, filepath.Join(boot, "config.txt"), config, 0o644)
	writeFile(t, filepath.Join(boot, "cmdline.txt"), cmdline, 0o644)
	cmd := exec.Command("bash", append([]string{"../install/install.sh", "--dry-run"}, args...)...)
	cmd.Env = append(os.Environ(), "PHONIEGO_BOOT="+boot)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	return string(out)
}

const piConfig = "dtparam=audio=on\n"

func TestInstallWithoutSoundOptionsSetsUpTheTestedBox(t *testing.T) {
	out, ok := dryRun(t, piConfig)
	if !ok {
		t.Fatal(out)
	}
	for _, want := range []string{
		"dtparam=audio=on\n",
		"# PhonieGo begin\n[all]\ndtparam=spi=on\ndtoverlay=max98357a,sdmode-pin=8\ndtoverlay=spi0-1cs,cs0_pin=7\ngpio=25=op,dh\n# PhonieGo end\n",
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
		// The boot test found that turning these off made booting slower.
		"\ndtparam=audio=on\n",
		"\ndtoverlay=vc4-kms-v3d\n",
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

func TestInstallCanTurnUnusedHardwareOffAndOnAgain(t *testing.T) {
	section := func(out, name string) string {
		_, rest, ok := strings.Cut(out, "/"+name+"\n")
		if !ok {
			t.Fatalf("no %s in the output:\n%s", name, out)
		}
		body, _, _ := strings.Cut(rest, "\n== ")
		return body + "\n"
	}
	off := dryRunCmdline(t, stockConfig, stockCmdline, "--hardware-off")
	config := section(off, "config.txt")
	for _, want := range []string{"#PhonieGo off# dtparam=audio=on\n", "#PhonieGo off# camera_auto_detect=1\n",
		"#PhonieGo off# display_auto_detect=1\n", "#PhonieGo off# dtoverlay=vc4-kms-v3d\n", "\ndtoverlay=disable-bt\n", "\narm_boost=1\n"} {
		if !strings.Contains(config, want) {
			t.Errorf("config.txt lacks %q:\n%s", want, config)
		}
	}

	// Without the option, the second run gives what a first run would have.
	again := dryRunCmdline(t, config, section(off, "cmdline.txt"))
	fresh := dryRunCmdline(t, stockConfig, stockCmdline)
	for _, f := range []string{"config.txt", "cmdline.txt"} {
		if section(again, f) != section(fresh, f) {
			t.Errorf("%s after switching back:\n%s\nwant:\n%s", f, section(again, f), section(fresh, f))
		}
	}
}

func TestInstallKeepsTheOnboardSoundItIsToldToUse(t *testing.T) {
	out, ok := dryRun(t, stockConfig, "--hardware-off", "--sound-card", "Headphones")
	if ok || !strings.Contains(out, "--hardware-off") {
		t.Errorf("turning off the sound card in use should be refused:\n%s", out)
	}
}
