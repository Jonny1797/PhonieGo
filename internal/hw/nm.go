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
// running, and the next one may work. The hotspot and joining from it aren't
// supported yet.
type NMWifi struct {
	// Dir is the folder of the logins, as NetworkManager's keyfile path.
	Dir string
	// Nmcli is the program to run, "nmcli" if empty.
	Nmcli string
	// Timeout is how long a connection attempt may take, 45 s if zero.
	Timeout time.Duration

	// mu keeps changes to the logins apart.
	mu      sync.Mutex
	changes chan struct{}
}

// NewNMWifi makes the radio. Its Changes come from "nmcli monitor" for as long
// as the context lives.
func NewNMWifi(ctx context.Context, dir string) *NMWifi {
	w := &NMWifi{Dir: dir, changes: make(chan struct{}, 1)}
	go w.watch(ctx)
	return w
}

func (w *NMWifi) program() string {
	if w.Nmcli != "" {
		return w.Nmcli
	}
	return "nmcli"
}

// run runs nmcli with the given arguments, in English, without a terminal. The
// arguments never hold a password.
func (w *NMWifi) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, w.program(), args...)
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
		cmd := exec.CommandContext(ctx, w.program(), "monitor")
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
		data, err := os.ReadFile(f)
		if err != nil {
			log.Printf("wifi: can't read a stored network: %v", err)
			continue
		}
		l := login{path: f}
		var section, mode string
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "[") {
				section = strings.Trim(line, "[]")
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			switch section + "." + k {
			case "connection.id":
				l.id = v
			case "connection.uuid":
				l.uuid = v
			case "connection.autoconnect-priority":
				l.priority, _ = strconv.Atoi(v)
			case "wifi.ssid", "802-11-wireless.ssid":
				l.ssid = keyfileUnescape(v)
			case "wifi.mode", "802-11-wireless.mode":
				mode = v
			}
		}
		if l.ssid == "" || (mode != "" && mode != "infrastructure") {
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

func keyfileEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`).Replace(s)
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
			return WifiStatus{Connection: WifiNone}, nil
		}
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
	if name == "" || strings.ContainsAny(name, "\x00\r\n") || strings.ContainsAny(password, "\x00\r\n") {
		return errors.New("wifi: the name can't be stored")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return err
	}
	ls, err := w.logins()
	if err != nil {
		return err
	}
	var path, uuid string
	for _, l := range ls {
		if l.ssid == name {
			path, uuid = l.path, l.uuid
			break
		}
	}
	if path == "" {
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return err
		}
		raw[6], raw[8] = raw[6]&0x0f|0x40, raw[8]&0x3f|0x80
		uuid = fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:])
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
	fmt.Fprintf(&b, "[wifi]\nmode=infrastructure\nssid=%s\n", keyfileEscape(name))
	if hidden {
		b.WriteString("hidden=true\n")
	}
	if password != "" {
		fmt.Fprintf(&b, "\n[wifi-security]\nkey-mgmt=%s\npsk=%s\n", keyMgmt, keyfileEscape(password))
	}
	// NetworkManager alone waits 45 s for an address: an attempt is over sooner.
	b.WriteString("\n[ipv4]\nmethod=auto\ndhcp-timeout=20\n\n[ipv6]\nmethod=auto\n")
	if err := store.WriteFileAtomicPerm(path, []byte(b.String()), 0o600); err != nil {
		return err
	}
	// If NetworkManager isn't running, it reads the file when it starts.
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := w.run(ctx, "connection", "reload"); err != nil {
		log.Printf("wifi: %v", err)
	}
	w.notify()
	return nil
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
	timeout := w.Timeout
	if timeout == 0 {
		timeout = 45 * time.Second
	}
	var last error
	for _, l := range ls {
		if !slices.ContainsFunc(seen, func(n NearbyWifi) bool { return n.Name == l.ssid }) && !w.isHidden(l) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout+5*time.Second)
		_, err := w.run(ctx, "-w", strconv.Itoa(int(timeout.Seconds())), "connection", "up", "uuid", l.uuid)
		cancel()
		if err == nil {
			w.notify()
			return nil
		}
		last = err
	}
	return last
}

func (w *NMWifi) isHidden(l login) bool {
	data, err := os.ReadFile(l.path)
	return err == nil && bytes.Contains(data, []byte("\nhidden=true"))
}

var errNoHotspot = errors.New("wifi: the hotspot isn't supported on this radio yet")

func (w *NMWifi) HotspotSupported() bool { return false }

func (w *NMWifi) Join(ctx context.Context, name, password string) error {
	return &JoinError{JoinOther}
}

func (w *NMWifi) OpenHotspot(name, password string) error { return errNoHotspot }

func (w *NMWifi) CloseHotspot() error { return errNoHotspot }
