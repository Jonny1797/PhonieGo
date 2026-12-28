// Package mpd is a small client for MPD's text protocol over a local socket.
package mpd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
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

// ErrNoBinary means MPD has no data for the request, for example a song
// without a picture.
var ErrNoBinary = errors.New("mpd: no binary data")

// maxBinary stops a broken or huge picture from filling the memory.
const maxBinary = 16 << 20

// Binary reads a response that comes in chunks, such as the pictures of
// "readpicture" and "albumart", and returns the data with its MIME type
// (empty if MPD doesn't say). Other clients can use the connection between
// two chunks.
func (c *Client) Binary(cmd, uri string) (data []byte, mime string, err error) {
	for {
		chunk, size, typ, err := c.binaryChunk(cmd, uri, len(data))
		if err != nil {
			return nil, "", err
		}
		if typ != "" {
			mime = typ
		}
		data = append(data, chunk...)
		if size > maxBinary {
			return nil, "", fmt.Errorf("mpd: picture of %d bytes is too large", size)
		}
		if len(data) >= size {
			return data[:size], mime, nil
		}
		if len(chunk) == 0 {
			return nil, "", errors.New("mpd: picture ended early")
		}
	}
}

func (c *Client) binaryChunk(cmd, uri string, offset int) (chunk []byte, size int, mime string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err = fmt.Fprintf(c.conn, "%s %s %d\n", cmd, Quote(uri), offset); err != nil {
		return
	}
	have := false
	for {
		var l string
		if l, err = c.r.ReadString('\n'); err != nil {
			return
		}
		l = strings.TrimRight(l, "\n")
		switch {
		case l == "OK":
			if !have {
				err = ErrNoBinary
			}
			return
		case strings.HasPrefix(l, "ACK "):
			err = fmt.Errorf("mpd: %s", l)
			return
		}
		k, v, _ := strings.Cut(l, ": ")
		switch k {
		case "size":
			size, _ = strconv.Atoi(v)
			have = true
		case "type":
			mime = v
		case "binary":
			n, _ := strconv.Atoi(v)
			if n < 0 || n > maxBinary {
				err = fmt.Errorf("mpd: chunk of %d bytes", n)
				return
			}
			chunk = make([]byte, n)
			if _, err = io.ReadFull(c.r, chunk); err != nil {
				return
			}
			c.r.ReadString('\n') // the newline after the data
		}
	}
}
