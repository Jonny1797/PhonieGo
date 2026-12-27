#!/usr/bin/env python3
"""recordings.py <file>...: seconds from the power switch click to the startup tone.

Tone start: first 5 ms step where 660 Hz stays above 10 % of its peak for 150 ms.
Click: loudest 5 ms step in the 13.5 s before the tone, ending 9 s before it.
Other loud steps in that range are listed, because they could be the real click.
"""
import re, subprocess, sys
from pathlib import Path
import numpy as np

R, H, W = 16000, 80, 480
rows = []


def num(f):
    return int(re.findall(r"\d+", Path(f).stem)[-1])


for f in sorted(sys.argv[1:], key=num):
    x = np.frombuffer(subprocess.run(["ffmpeg", "-v", "error", "-i", f, "-ac", "1", "-ar", str(R), "-f", "f32le", "-"],
                                     capture_output=True, check=True).stdout, np.float32)
    win = np.hanning(W) * np.exp(-2j * np.pi * 660 * np.arange(W) / R)
    tone = np.abs(np.lib.stride_tricks.sliding_window_view(x, W)[::H] @ win)
    loud = tone > 0.1 * tone.max()
    held = np.convolve(loud, np.ones(30), "valid") == 30  # 150 ms without a gap: a tone, not a click
    start = (np.argmax(held) * H + W / 2) / R
    n = len(x) // H
    db = 20 * np.log10(np.sqrt((x[: n * H].reshape(n, H) ** 2).mean(1)) + 1e-7)
    lo, hi = max(0, int((start - 13.5) * R / H)), int((start - 9) * R / H)
    seg = db[lo:hi]
    best = lo + int(seg.argmax())
    others = []
    for i in np.argsort(seg)[::-1]:
        t = (lo + i) * H / R
        if seg[i] < seg.max() - 15:
            break
        if all(abs(t - o) > 0.1 for o in others + [best * H / R]):
            others.append(t)
    click = best * H / R
    rows.append(start - click)
    print(f"{num(f):>3}  click {click:6.2f}  tone {start:6.2f}  = {start - click:5.2f} s",
          "  other clicks give: " + ", ".join(f"{start - o:.2f}" for o in others) if others else "")
print(f"n={len(rows)} median {np.median(rows):.2f}  min {min(rows):.2f}  max {max(rows):.2f}")
