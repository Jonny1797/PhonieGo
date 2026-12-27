#!/usr/bin/env python3
"""Run on the Pi: does each MPD decode every format? Silent (null output).

Not run under qemu-user: MPD refuses to start there, probably because it sees qemu's own thread.
Usage: test-formats.py <dir with mpd-m4a, mpd-nom4a and formats/>
"""
import os, socket, subprocess, sys, tempfile, time

base = os.path.abspath(sys.argv[1])
bad = 0
for variant, unsupported in (("m4a", ()), ("nom4a", ("m4a",))):
    with tempfile.TemporaryDirectory() as tmp:
        sock, conf = tmp + "/s", tmp + "/conf"
        with open(conf, "w") as f:
            f.write(f'bind_to_address "{sock}"\naudio_output {{\n type "null"\n name "n"\n}}\n')
        p = subprocess.Popen([f"{base}/mpd-{variant}", "--no-daemon", "--stderr", conf])
        try:
            for _ in range(100):
                if os.path.exists(sock) or p.poll() is not None:
                    break
                time.sleep(0.1)
            c = socket.socket(socket.AF_UNIX)
            c.settimeout(10)
            c.connect(sock)
            r = c.makefile()
            r.readline()

            def cmd(s):
                c.sendall((s + "\n").encode())
                out = []
                while True:
                    l = r.readline().strip()
                    if not l or l == "OK" or l.startswith("ACK"):
                        return out + ([l] if l != "OK" else [])
                    out.append(l)

            for ext in ("mp3", "m4a", "flac", "ogg", "opus"):
                cmd("clear")
                cmd(f'add "file://{base}/formats/a.{ext}"')
                cmd("play")
                time.sleep(1.5)
                st = dict(l.split(": ", 1) for l in cmd("status") if ": " in l)
                played = st.get("state") == "play" and float(st.get("elapsed", 0)) > 0.5
                ok = played != (ext in unsupported)
                bad += not ok
                print(f"{'ok  ' if ok else 'FAIL'} {variant:6} {ext:5} played={played} {st.get('audio', '')} {st.get('error', '')}")
        finally:
            p.terminate()
            p.wait()
sys.exit(bad > 0)
