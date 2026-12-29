package update

import (
	"bufio"
	"cmp"
	"context"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// checkTimeout ends a check that gets no answer.
const checkTimeout = 15 * time.Second

// maxSums is far more than a list of checksums needs.
const maxSums = 64 << 10

// Installed says how the running program is installed.
type Installed struct {
	Available bool   // the program is installed, so it can be updated
	Dir       string // the program folder
	Exe       string // the running program, links resolved
	Version   string // the running version
}

// Installation says how the program at exe is installed. Available is false
// for a program that doesn't run from a version folder of a program folder,
// such as on a laptop: updating isn't available there.
func Installation(exe string) Installed {
	if exe, err := filepath.EvalSymlinks(exe); err == nil {
		releases := filepath.Dir(filepath.Dir(exe))
		dir := filepath.Dir(releases)
		if _, err := target(dir, "current"); err == nil && filepath.Base(releases) == "releases" {
			return Installed{Available: true, Dir: dir, Exe: exe, Version: filepath.Base(filepath.Dir(exe))}
		}
	}
	return Installed{}
}

// Checker looks for a newer release. It changes nothing.
type Checker struct {
	Base      string // where the releases are, default: DefaultBase
	Running   string // the running version
	Available bool   // whether the program is installed
}

// The answers of a check.
const (
	UpToDate     = "up_to_date"
	Newer        = "available"
	NoConnection = "no_connection"
	CheckFailed  = "failed"
)

// Answer is what a check found.
type Answer struct {
	Status string `json:"status"`
	// Version and NotesURL name the newer release, if there is one.
	Version  string `json:"version,omitempty"`
	NotesURL string `json:"notes_url,omitempty"`
}

// Check asks for the latest finished release and offers it if it is newer
// than the running version, or if that one isn't a version at all.
func (c *Checker) Check(ctx context.Context) Answer {
	base := strings.TrimSuffix(cmp.Or(c.Base, DefaultBase), "/")
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, filesURL(base, "")+"/SHA256SUMS", nil)
	if err != nil {
		log.Printf("check for updates: %v", err)
		return Answer{Status: CheckFailed}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("check for updates: %v", err)
		return Answer{Status: NoConnection}
	}
	defer resp.Body.Close()
	// GitHub has no latest release before the first finished one.
	if resp.StatusCode == http.StatusNotFound {
		return Answer{Status: UpToDate}
	}
	if resp.StatusCode != http.StatusOK {
		log.Printf("check for updates: %s", resp.Status)
		return Answer{Status: CheckFailed}
	}
	version := ""
	sc := bufio.NewScanner(io.LimitReader(resp.Body, maxSums))
	for sc.Scan() {
		if fields := strings.Fields(sc.Text()); len(fields) == 2 {
			if v, ok := versionOf(strings.TrimPrefix(fields[1], "*")); ok {
				version = v
			}
		}
	}
	if err := sc.Err(); err != nil {
		log.Printf("check for updates: %v", err)
		return Answer{Status: NoConnection}
	}
	found, ok := parseVersion(version)
	if !ok {
		log.Printf("check for updates: the latest release has no valid version (%q)", version)
		return Answer{Status: CheckFailed}
	}
	if running, ok := parseVersion(c.Running); ok && compareVersions(found, running) <= 0 {
		return Answer{Status: UpToDate}
	}
	return Answer{Status: Newer, Version: version, NotesURL: base + "/tag/" + version}
}

// filesURL returns where the files of the release version are, the latest one
// if version is empty. A base that isn't GitHub's holds the files itself.
func filesURL(base, version string) string {
	base = strings.TrimSuffix(base, "/")
	switch {
	case !strings.HasSuffix(base, "/releases"):
		return base
	case version == "":
		return base + "/latest/download"
	}
	return base + "/download/" + version
}

// versionOf returns the version in the name of a release's PhonieGo.
func versionOf(name string) (string, bool) {
	v, ok := strings.CutPrefix(name, "phoniego-")
	if !ok {
		return "", false
	}
	return strings.CutSuffix(v, "_linux_arm64")
}

// semver is a semantic version with the "v" of the release tags.
var semver = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)

type version struct {
	numbers []string // major, minor, patch
	pre     []string // the parts of a pre-release, none for a finished one
}

func parseVersion(s string) (version, bool) {
	m := semver.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	v := version{numbers: m[1:4]}
	if m[4] != "" {
		v.pre = strings.Split(m[4], ".")
	}
	return v, true
}

// compareVersions orders versions as semantic versioning does.
func compareVersions(a, b version) int {
	if c := slices.CompareFunc(a.numbers, b.numbers, compareParts); c != 0 {
		return c
	}
	// A finished release comes after its pre-releases.
	if len(a.pre) == 0 || len(b.pre) == 0 {
		return cmp.Compare(len(b.pre), len(a.pre))
	}
	return slices.CompareFunc(a.pre, b.pre, compareParts)
}

// compareParts compares numbers by value, and puts them before words.
func compareParts(a, b string) int {
	x, errA := strconv.ParseUint(a, 10, 64)
	y, errB := strconv.ParseUint(b, 10, 64)
	switch {
	case errA == nil && errB == nil:
		return cmp.Compare(x, y)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}
