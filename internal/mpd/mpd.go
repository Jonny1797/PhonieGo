// Package mpd is a small client for MPD's text protocol over a local socket.
package mpd

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
)

// Client is one connection to MPD. It is safe for concurrent use.
type Client struct {
	mu   sync.Mutex
	conn net.Conn
	r    *bufio.Reader
}

// Pair is one "key: value" line of a response.
type Pair struct{ Key, Value string }

// Dial connects to MPD's unix socket.
func Dial(socket string) (*Client, error) {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, r: bufio.NewReader(conn)}
	greeting, err := c.r.ReadString('\n')
	if err != nil || !strings.HasPrefix(greeting, "OK MPD") {
		conn.Close()
		return nil, fmt.Errorf("unexpected MPD greeting %q: %v", greeting, err)
	}
	return c, nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Quote quotes a string for MPD's protocol and its config file.
func Quote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// Do sends one command and returns the response lines.
func (c *Client) Do(cmd string, args ...string) ([]Pair, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	line := cmd
	for _, a := range args {
		line += " " + Quote(a)
	}
	if _, err := fmt.Fprintf(c.conn, "%s\n", line); err != nil {
		return nil, err
	}
	var out []Pair
	for {
		l, err := c.r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		l = strings.TrimRight(l, "\n")
		switch {
		case l == "OK":
			return out, nil
		case strings.HasPrefix(l, "ACK "):
			return nil, fmt.Errorf("mpd: %s", l)
		}
		k, v, _ := strings.Cut(l, ": ")
		out = append(out, Pair{k, v})
	}
}

// Map runs a command and returns its response as a map (last value wins).
func (c *Client) Map(cmd string, args ...string) (map[string]string, error) {
	ps, err := c.Do(cmd, args...)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, p := range ps {
		m[p.Key] = p.Value
	}
	return m, nil
}
