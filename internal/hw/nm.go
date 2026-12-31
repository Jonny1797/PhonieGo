package hw

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Jonny1797/PhonieGo/internal/store"
)

// NMWifi is the Wi-Fi radio of a real box, run through NetworkManager. This is
// the only code that knows about NetworkManager.
//
// The logins are keyfiles in Dir on the data partition, which NetworkManager is
// told to use (see install/install.sh). They are written here and not with
// "nmcli connection add", so that a password never appears in the arguments of
// a program. Everything else goes through nmcli, which asks NetworkManager.
//
// Nothing here waits for NetworkManager to exist: a call fails if it isn't
// running, and the next one may work.
//
// The hotspot is a login of its own in Dir, which never starts by itself
// (autoconnect=false): only OpenHotspot brings it up, and CloseHotspot takes
// it, and the password in it, away again.
type NMWifi struct {
	// Dir is the folder of the logins, as NetworkManager's keyfile path.
	Dir string

	// mu keeps changes to the logins apart.
	mu      sync.Mutex
	changes chan struct{}
	// hotspotUp says that the hotspot is open, so that its devices are
	// counted: they come and go without NetworkManager reporting it.
	hotspotUp atomic.Bool
}

const (
	// connectTimeout is how long an attempt to connect to a known network may
	// take, joinTimeout the same for joining one from the hotspot: with the
	// search before it, that must fit into the box's limit of 45 s.
	connectTimeout = 45 * time.Second
	joinTimeout    = 40 * time.Second
	// stationPoll is how often the devices in an open hotspot are counted.
	stationPoll = 5 * time.Second
)

// NewNMWifi makes the radio. Its Changes come from "nmcli monitor" for as long
// as the context lives.
func NewNMWifi(ctx context.Context, dir string) *NMWifi {
	w := &NMWifi{Dir: dir, changes: make(chan struct{}, 1)}
	go w.watch(ctx)
	go w.pollStations(ctx)
	return w
}

// pollStations reports a change every few seconds while the hotspot is open:
// nothing else tells that a phone has joined or left.
func (w *NMWifi) pollStations(ctx context.Context) {
	t := time.NewTicker(stationPoll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if w.hotspotUp.Load() {
				w.notify()
			}
		}
	}
}

// run runs nmcli with the given arguments, in English, without a terminal. The
// arguments never hold a password.
func (w *NMWifi) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "nmcli", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdin = nil
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("nmcli %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

func (w *NMWifi) notify() {
	select {
	case w.changes <- struct{}{}:
	default:
	}
}

func (w *NMWifi) Changes() <-chan struct{} { return w.changes }

// watch turns what NetworkManager reports into changes. If NetworkManager isn't
// running, nmcli ends, and watch tries again later.
func (w *NMWifi) watch(ctx context.Context) {
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, "nmcli", "monitor")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		if out, err := cmd.StdoutPipe(); err == nil && cmd.Start() == nil {
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				w.notify()
			}
			cmd.Wait()
		}
		w.notify() // NetworkManager came or went
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}

// splitTerse splits a line of nmcli's terse output at the colons that aren't
// escaped, and unescapes the fields.
func splitTerse(line string) []string {
	var fields []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
		case c == ':':
			fields = append(fields, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(fields, cur.String())
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// login is a known network as it is stored.
type login struct {
	path, id, uuid, ssid string
	hidden               bool
	priority             int
}

// logins reads the stored networks, in the order of their file names. Files
// that aren't a Wi-Fi in infrastructure mode, or can't be read, are left out.
func (w *NMWifi) logins() ([]login, error) {
	files, err := filepath.Glob(filepath.Join(w.Dir, "*.nmconnection"))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	var out []login
	for _, f := range files {
		k, err := readKeyfile(f)
		if err != nil {
			log.Printf("wifi: can't read a stored network: %v", err)
			continue
		}
		mode := k["wifi.mode"]
		if k["wifi.ssid"] == "" || (mode != "" && mode != "infrastructure") {
			continue
		}
		l := login{path: f, id: keyfileUnescape(k["connection.id"]), uuid: k["connection.uuid"], ssid: parseSSID(k["wifi.ssid"]),
			hidden: k["wifi.hidden"] == "true"}
		l.priority, _ = strconv.Atoi(k["connection.autoconnect-priority"])
		out = append(out, l)
	}
	return out, nil
}

// readKeyfile reads a login: its values as they are written, by "section.key".
func readKeyfile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var section string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "[") {
			section = strings.Trim(strings.TrimSpace(line), "[]")
			if section == "802-11-wireless" { // its older name
				section = "wifi"
			}
		} else if k, v, ok := strings.Cut(line, "="); ok {
			// Spaces before a value don't count, those after it do.
			out[section+"."+strings.TrimSpace(k)] = strings.TrimLeft(v, " \t")
		}
	}
	return out, nil
}

// keyfileEscape writes a text as a value: NetworkManager would drop a space at
// the beginning.
func keyfileEscape(s string) string {
	s = strings.NewReplacer(`\`, `\\`, "\t", `\t`).Replace(s)
	if strings.HasPrefix(s, " ") {
		s = `\s` + s[1:]
	}
	return s
}

// formatSSID writes the name of a network. NetworkManager takes "65;66;" for a
// list of bytes, and has rules of its own for ";" and "\", so a name that isn't
// plain is written as such a list, as NetworkManager does for "Müller".
func formatSSID(name string) string {
	plain := !strings.HasPrefix(name, " ")
	var list strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		plain = plain && c >= ' ' && c < 0x7f && c != ';' && c != '\\'
		fmt.Fprintf(&list, "%d;", c)
	}
	if plain {
		return name
	}
	return list.String()
}

// parseSSID reads the name of a network, written as a list of bytes or a text.
func parseSSID(v string) string {
	if list, ok := strings.CutSuffix(v, ";"); ok {
		var name []byte
		for _, f := range strings.Split(list, ";") {
			n, err := strconv.ParseUint(strings.TrimSpace(f), 10, 8)
			if err != nil {
				name = nil
				break
			}
			name = append(name, byte(n))
		}
		if name != nil {
			return string(name)
		}
	}
	return strings.ReplaceAll(keyfileUnescape(v), `\;`, ";")
}

func keyfileUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 's':
				b.WriteByte(' ')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Status asks for the first Wi-Fi device.
func (w *NMWifi) Status() (WifiStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := w.run(ctx, "-t", "-f", "DEVICE,TYPE,STATE,CONNECTION", "device", "status")
	if err != nil {
		return WifiStatus{Connection: WifiNone}, err
	}
	for _, l := range lines(out) {
		f := splitTerse(l)
		if len(f) < 4 || f[1] != "wifi" {
			continue
		}
		if f[2] != "connected" {
			w.hotspotUp.Store(false)
			return WifiStatus{Connection: WifiNone}, nil
		}
		if f[3] == hotspotID {
			w.hotspotUp.Store(true)
			return WifiStatus{Connection: WifiHotspot, Network: w.hotspotName(), Devices: w.stations(f[0])}, nil
		}
		w.hotspotUp.Store(false)
		return WifiStatus{Connection: WifiConnected, Network: w.networkOf(f[3])}, nil
	}
	return WifiStatus{Connection: WifiNone}, nil
}

// networkOf is the network name of a connection: its SSID if we store it, else
// the connection's own name.
func (w *NMWifi) networkOf(connection string) string {
	ls, _ := w.logins()
	for _, l := range ls {
		if l.id == connection {
			return l.ssid
		}
	}
	return connection
}

func (w *NMWifi) Known() ([]KnownWifi, error) {
	ls, err := w.logins()
	if err != nil {
		return nil, err
	}
	st, _ := w.Status()
	var out []KnownWifi
	for _, l := range ls {
		out = append(out, KnownWifi{Name: l.ssid, InUse: st.Connection == WifiConnected && st.Network == l.ssid})
	}
	return out, nil
}

func (w *NMWifi) Forget(name string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	ls, err := w.logins()
	if err != nil {
		return err
	}
	var failed error
	for _, l := range ls {
		if l.ssid != name {
			continue
		}
		// Removing the file alone would leave an active connection up.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, err := w.run(ctx, "connection", "delete", "uuid", l.uuid)
		cancel()
		if err != nil {
			// NetworkManager isn't running: the file is all there is.
			if rerr := os.Remove(l.path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				failed = rerr
			}
		}
	}
	w.notify()
	return failed
}

// Nearby searches again and lists what it finds.
func (w *NMWifi) Nearby() ([]NearbyWifi, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.scan(ctx, "yes")
}

func (w *NMWifi) scan(ctx context.Context, rescan string) ([]NearbyWifi, error) {
	out, err := w.run(ctx, "-t", "-f", "SSID,SIGNAL,SECURITY", "device", "wifi", "list", "--rescan", rescan)
	if err != nil {
		return nil, err
	}
	var list []NearbyWifi
	for _, l := range lines(out) {
		f := splitTerse(l)
		if len(f) < 3 || f[0] == "" {
			continue
		}
		signal, _ := strconv.Atoi(f[1])
		list = append(list, NearbyWifi{Name: f[0], Signal: signal, Security: nmSecurity(f[2])})
	}
	return list, nil
}

// nmSecurity turns the SECURITY column into one of the Security constants, or
// the name of a kind that can't be joined.
func nmSecurity(s string) string {
	words := strings.Fields(s)
	has := func(w string) bool { return slices.Contains(words, w) }
	switch {
	case len(words) == 0 || s == "--":
		return SecurityOpen
	case has("802.1X"):
		return "enterprise"
	case has("WPA2"):
		return SecurityWPA2
	case has("WPA3"):
		return SecurityWPA3
	case has("WEP") && !has("WPA1"):
		return "wep"
	case has("WPA1"):
		return "wpa"
	}
	return "other"
}

// Save writes the login, replacing that of a known network of the same name,
// and tells NetworkManager to read the folder again.
func (w *NMWifi) Save(name, password string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, _, err := w.save(name, password)
	return err
}

// save is Save with mu held. It returns the file it wrote and the login's uuid.
func (w *NMWifi) save(name, password string) (path, uuid string, err error) {
	if name == "" || strings.ContainsAny(name, "\x00\r\n") || strings.ContainsAny(password, "\x00\r\n") {
		return "", "", errors.New("wifi: the name can't be stored")
	}
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return "", "", err
	}
	ls, err := w.logins()
	if err != nil {
		return "", "", err
	}
	for _, l := range ls {
		if l.ssid == name {
			path, uuid = l.path, l.uuid
			break
		}
	}
	if path == "" {
		if uuid, err = newUUID(); err != nil {
			return "", "", err
		}
		path = filepath.Join(w.Dir, uuid+".nmconnection")
	}

	// A name that isn't in the last search may be a hidden network. NetworkManager
	// must then probe for it, which a visible one doesn't need.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	seen, _ := w.scan(ctx, "no")
	cancel()
	hidden, keyMgmt := true, "wpa-psk"
	for _, n := range seen {
		if n.Name == name {
			hidden = false
			if n.Security == SecurityWPA3 {
				keyMgmt = "sae"
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "[connection]\nid=%s\nuuid=%s\ntype=wifi\nautoconnect=true\n\n", keyfileEscape(name), uuid)
	fmt.Fprintf(&b, "[wifi]\nmode=infrastructure\nssid=%s\n", formatSSID(name))
	if hidden {
		b.WriteString("hidden=true\n")
	}
	if password != "" {
		fmt.Fprintf(&b, "\n[wifi-security]\nkey-mgmt=%s\npsk=%s\n", keyMgmt, keyfileEscape(password))
	}
	// NetworkManager alone waits 45 s for an address: an attempt is over sooner.
	b.WriteString("\n[ipv4]\nmethod=auto\ndhcp-timeout=20\n\n[ipv6]\nmethod=auto\n")
	if err := store.WriteFileAtomicPerm(path, []byte(b.String()), 0o600); err != nil {
		return "", "", err
	}
	w.reload()
	return path, uuid, nil
}

// reload tells NetworkManager to read the logins again. If it isn't running,
// it reads them when it starts.
func (w *NMWifi) reload() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := w.run(ctx, "connection", "reload"); err != nil {
		log.Printf("wifi: %v", err)
	}
	w.notify()
}

func newUUID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6], raw[8] = raw[6]&0x0f|0x40, raw[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:]), nil
}

// Connect searches, then tries the known networks in range, those with the
// higher priority first, until one works. A network that was never in a search
// is tried too if it is hidden.
func (w *NMWifi) Connect() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	seen, err := w.scan(ctx, "yes")
	cancel()
	if err != nil {
		return err
	}
	ls, err := w.logins()
	if err != nil {
		return err
	}
	slices.SortStableFunc(ls, func(a, b login) int { return b.priority - a.priority })
	var last error
	for _, l := range ls {
		if !slices.ContainsFunc(seen, func(n NearbyWifi) bool { return n.Name == l.ssid }) && !l.hidden {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), connectTimeout+5*time.Second)
		_, err := w.run(ctx, "-w", strconv.Itoa(int(connectTimeout.Seconds())), "connection", "up", "uuid", l.uuid)
		cancel()
		if err == nil {
			w.notify()
			return nil
		}
		last = err
	}
	return last
}

// hotspotID is the name of the hotspot's login, and hotspotFile its file in Dir.
// A login that is a hotspot isn't a known network: logins leaves out what
// isn't in infrastructure mode.
const (
	hotspotID   = "phoniego-hotspot"
	hotspotUUID = "6f1c3a52-9d0e-4b7a-8c15-5a0e7d2b9f43"
	hotspotFile = "phoniego-hotspot.nmconnection"
)

func (w *NMWifi) HotspotSupported() bool { return true }

func (w *NMWifi) hotspotPath() string { return filepath.Join(w.Dir, hotspotFile) }

// hotspotName is the name of the hotspot's network, from its login.
func (w *NMWifi) hotspotName() string {
	k, _ := readKeyfile(w.hotspotPath())
	return parseSSID(k["wifi.ssid"])
}

// OpenHotspot writes the login of the hotspot, WPA2 on 2.4 GHz with the fixed
// address 10.42.0.1, which NetworkManager's "shared" method serves to the
// phones (DHCP and DNS) without passing them on to any network, and brings it
// up. It is written by us, like all logins, to keep the password out of the
// arguments of a program.
func (w *NMWifi) OpenHotspot(name, password string) error {
	if name == "" || len(name) > 32 || password == "" || strings.ContainsAny(name+password, "\x00\r\n") {
		return errors.New("wifi: the hotspot can't be opened with this name or password")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[connection]\nid=%s\nuuid=%s\ntype=wifi\nautoconnect=false\n\n", hotspotID, hotspotUUID)
	fmt.Fprintf(&b, "[wifi]\nmode=ap\nssid=%s\nband=bg\n\n", formatSSID(name))
	fmt.Fprintf(&b, "[wifi-security]\nkey-mgmt=wpa-psk\nproto=rsn;\npairwise=ccmp;\ngroup=ccmp;\npsk=%s\n\n", keyfileEscape(password))
	b.WriteString("[ipv4]\nmethod=shared\naddress1=10.42.0.1/24\n\n[ipv6]\nmethod=disabled\n")
	if err := store.WriteFileAtomicPerm(w.hotspotPath(), []byte(b.String()), 0o600); err != nil {
		return err
	}
	w.reload()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if _, err := w.run(ctx, "-w", "30", "connection", "up", "uuid", hotspotUUID); err != nil {
		os.Remove(w.hotspotPath())
		w.reload()
		return err
	}
	w.hotspotUp.Store(true)
	w.notify()
	return nil
}

// CloseHotspot takes the hotspot down and removes its login, and with it the
// password.
func (w *NMWifi) CloseHotspot() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := w.run(ctx, "connection", "down", "uuid", hotspotUUID)
	if rerr := os.Remove(w.hotspotPath()); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		return rerr
	}
	w.hotspotUp.Store(false)
	w.reload()
	return err
}

// stations counts the devices in the hotspot on the interface. If that can't
// be told, one is assumed: the hotspot stays open rather than closing under a
// phone.
func (w *NMWifi) stations(dev string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "iw", "dev", dev, "station", "dump").Output()
	if err != nil {
		log.Printf("wifi: counting the devices in the hotspot: %v", err)
		return 1
	}
	n := 0
	for _, l := range lines(string(out)) {
		if strings.HasPrefix(l, "Station ") {
			n++
		}
	}
	return n
}

// Join logs in to the network with a login that is stored first, and removed
// again (or put back as it was) if the attempt fails. The password is only
// ever in the login file.
func (w *NMWifi) Join(ctx context.Context, name, password string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Search first, so that a network in range isn't taken for a hidden one.
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	w.scan(sctx, "yes")
	cancel()

	var old []byte
	ls, _ := w.logins()
	for _, l := range ls {
		if l.ssid == name {
			old, _ = os.ReadFile(l.path)
		}
	}
	started := time.Now()
	path, uuid, err := w.save(name, password)
	if err != nil {
		return &JoinError{JoinOther}
	}
	_, err = w.run(ctx, "-w", strconv.Itoa(int(joinTimeout.Seconds())), "connection", "up", "uuid", uuid)
	if err == nil {
		w.notify()
		return nil
	}
	kind := w.joinFailure(ctx, err, started)
	// A failed login stores nothing, and leaves the login of a known network.
	if old != nil {
		store.WriteFileAtomicPerm(path, old, 0o600)
	} else {
		os.Remove(path)
	}
	w.reload()
	log.Printf("wifi: joining a network failed: %s", kind)
	return &JoinError{kind}
}

// JoinKnown logs in with the login that is stored for the network. It stores
// nothing and changes nothing if that fails.
func (w *NMWifi) JoinKnown(ctx context.Context, name string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	ls, err := w.logins()
	if err != nil {
		return &JoinError{JoinOther}
	}
	i := slices.IndexFunc(ls, func(l login) bool { return l.ssid == name })
	if i < 0 {
		return &JoinError{JoinOther}
	}
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	w.scan(sctx, "yes")
	cancel()
	started := time.Now()
	if _, err := w.run(ctx, "-w", strconv.Itoa(int(joinTimeout.Seconds())), "connection", "up", "uuid", ls[i].uuid); err != nil {
		kind := w.joinFailure(ctx, err, started)
		log.Printf("wifi: joining a known network failed: %s", kind)
		return &JoinError{kind}
	}
	w.notify()
	return nil
}

// joinFailure tells why nmcli failed, from NetworkManager's reason in its
// message. "No secrets" alone isn't a wrong password: a router that refuses the
// association gives it too. Only what wpa_supplicant reports tells a password
// that is wrong, see wrongKeySince.
func (w *NMWifi) joinFailure(ctx context.Context, err error, since time.Time) string {
	if ctx.Err() != nil {
		return JoinOther
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "could not be found") || strings.Contains(msg, "ssid-not-found"):
		return JoinNotFound
	case strings.Contains(msg, "ip configuration could not be reserved") || strings.Contains(msg, "ip-config-unavailable"):
		return JoinNoAddress
	}
	if w.wrongKeySince(since) {
		return JoinWrongPassword
	}
	return JoinOther
}

// wrongKeySince asks the system log whether wpa_supplicant has reported a wrong
// key since the time. With WPA2 it says WRONG_KEY. WPA3 (SAE, auth_type 3)
// checks the password in its second message, and a wrong one is refused there
// with status 15 (challenge failure).
func (w *NMWifi) wrongKeySince(since time.Time) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "journalctl", "-u", "wpa_supplicant", "-o", "cat", "--no-pager",
		"--since", "@"+strconv.FormatInt(since.Unix(), 10)).Output()
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(out)) {
		if strings.Contains(line, "reason=WRONG_KEY") {
			return true
		}
		words := strings.Fields(line)
		if slices.Contains(words, "CTRL-EVENT-AUTH-REJECT") && slices.Contains(words, "auth_type=3") &&
			slices.Contains(words, "auth_transaction=2") && slices.Contains(words, "status_code=15") {
			return true
		}
	}
	return false
}
