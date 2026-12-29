package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBox stands in for ssh: a box that starts anew after each poweroff and
// logs the next of the given startup times.
const fakeBox = `#!/bin/bash
cd "$(dirname "$0")"
n=$(cat boots)
case ${@: -1} in
    *boot_id*) echo "boot-$n" ;;
    *poweroff*) echo $((n + 1)) >boots; exit 255 ;;
    *journalctl*) sed -n "${n}p" lines ;;
    *) echo "Memory: 150 of 415 MB used" ;;
esac
`

// bootTime runs install/boot-time.sh for five boots with these startup times.
func bootTime(t *testing.T, playing ...string) (string, bool) {
	t.Helper()
	dir := t.TempDir()
	var lines strings.Builder
	for _, p := range playing {
		lines.WriteString("2026/12/29 10:00:00 startup sound playing " + p +
			" s after kernel start (program 4.80, MPD 5.10, sound card 5.20)\n")
	}
	writeFile(t, filepath.Join(dir, "ssh"), fakeBox, 0o755)
	writeFile(t, filepath.Join(dir, "boots"), "0\n", 0o644)
	writeFile(t, filepath.Join(dir, "lines"), lines.String(), 0o644)
	cmd := exec.Command("bash", "../install/boot-time.sh", "pi@box", "5")
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func TestBootTimeReportsMedianAndWorst(t *testing.T) {
	out, ok := bootTime(t, "6.90", "10.50", "5.30", "6.10", "5.20")
	if !ok || !strings.Contains(out, "| Startup sound playing | 6.10 | 10.50 |\n") ||
		!strings.Contains(out, "| Program starts | 4.80 | 4.80 |\n") || !strings.Contains(out, "Memory: 150 of 415 MB used") {
		t.Fatalf("ok=%v:\n%s", ok, out)
	}
}

func TestBootTimeFailsOverSevenSeconds(t *testing.T) {
	out, ok := bootTime(t, "7.10", "7.20", "5.30", "7.10", "5.20")
	if ok || !strings.Contains(out, "The median of 7.10 s is over 7 s.") {
		t.Fatalf("ok=%v:\n%s", ok, out)
	}
}

func TestBootTimeStopsIfTheBoxCannotBeSwitchedOff(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ssh"), "#!/bin/bash\ncase ${@: -1} in *poweroff*) exit 1 ;; esac\necho boot-0\n", 0o755)
	cmd := exec.Command("bash", "../install/boot-time.sh", "pi@box")
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "can't switch pi@box off") {
		t.Fatalf("err=%v:\n%s", err, out)
	}
}

func TestBootTimeRefusesFewerThanFiveBoots(t *testing.T) {
	out, err := exec.Command("bash", "../install/boot-time.sh", "pi@box", "4").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "at least 5") {
		t.Fatalf("err=%v:\n%s", err, out)
	}
}
