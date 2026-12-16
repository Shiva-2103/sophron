"""Small synth kit for the Sophron films: pad, effects, normalise and mux. numpy/scipy only, 48 kHz stereo."""
import pathlib, subprocess
import numpy as np
from scipy.io import wavfile
from scipy.signal import butter, sosfilt

SR = 48000


def hz(note): return 440.0 * 2 ** ((note - 69) / 12)
def tt(d): return np.arange(int(SR * d)) / SR
def lowpass(x, f, order=2): return sosfilt(butter(order, f, "low", fs=SR, output="sos"), x)
def highpass(x, f, order=2): return sosfilt(butter(order, f, "high", fs=SR, output="sos"), x)
def bandpass(x, a, b): return sosfilt(butter(2, [a, b], "band", fs=SR, output="sos"), x)


def env(n, a, d, sustain=0.0, r=None):
    t = np.arange(n) / SR
    e = np.minimum(1, t / max(a, 1e-4)) * (sustain + (1 - sustain) * np.exp(-np.maximum(0, t - a) / d))
    if r:
        e *= np.clip((n / SR - t) / r, 0, 1)
    return e


class Mix:
    def __init__(self, dur, seed=7):
        self.dur = dur
        self.n = int(SR * dur)
        self.L = np.zeros(self.n); self.R = np.zeros(self.n)
        self.rng = np.random.default_rng(seed)

    def add(self, sig, at, pan=0.0, gain=1.0):
        i = int(at * SR); j = min(self.n, i + len(sig))
        if j <= i:
            return
        s = sig[: j - i] * gain
        self.L[i:j] += s * np.sqrt((1 - pan) / 2) * 1.414
        self.R[i:j] += s * np.sqrt((1 + pan) / 2) * 1.414

    # ----- music
    def pad(self, notes, start, end, cutoff, gain):
        d = end - start + 0.9
        t = tt(d)
        x = np.zeros(len(t))
        for k, n in enumerate(notes):
            for det in (-0.12, 0.0, 0.11):
                x += 2 * ((hz(n + det) * (t + 0.37 * k)) % 1.0) - 1
        x = lowpass(x / (len(notes) * 3), cutoff, 2)
        sl = x * np.minimum(1, t / 0.45) * np.clip((d - t) / 0.9, 0, 1) * gain * 0.8
        self.add(sl, start, -0.25); self.add(np.roll(sl, 600), start, 0.25, 0.9)

    def sub(self, root, start, end, gain=0.10):
        t = tt(end - start + 0.9)
        s = np.sin(2 * np.pi * hz(root) * t) * np.minimum(1, t / 0.3) * np.clip((len(t) / SR - t) / 0.9, 0, 1)
        self.add(s, start, 0, gain)

    # ----- effects
    def tick(self, at, pan=0.0, g=1.0):
        n = int(0.035 * SR)
        x = bandpass(self.rng.standard_normal(n), 1800, 4800) * env(n, 0.003, 0.008)
        x /= np.abs(x).max() + 1e-9
        self.add(x, at, pan, 0.23 * g)

    def pop(self, at, f=880, pan=0.0, g=1.0):
        t = tt(0.12)
        ph = 2 * np.pi * np.cumsum(f * (1 + 0.6 * np.exp(-t / 0.015))) / SR
        self.add(np.sin(ph) * env(len(t), 0.002, 0.03), at, pan, 0.32 * g)

    def plink(self, at, note, pan=0.0, g=1.0):
        t = tt(0.9); f = hz(note)
        x = (np.sin(2 * np.pi * f * t) + 0.35 * np.sin(2 * np.pi * f * 2.76 * t) * np.exp(-t / 0.08)
             + 0.2 * np.sin(2 * np.pi * f * 5.4 * t) * np.exp(-t / 0.04))
        self.add(x * env(len(t), 0.002, 0.28), at, pan, 0.2 * g)

    def whoosh(self, at, d=0.5, up=True, pan=0.0, g=1.0):
        n = int(d * SR)
        x = self.rng.standard_normal(n)
        out = np.zeros(n); blk = 1200
        for i in range(0, n, blk):
            p = i / n
            f = 300 + 2600 * (p if up else 1 - p)
            seg = x[max(0, i - 400): i + blk]
            out[i:i + blk] = bandpass(seg, f, f * 1.8)[-len(out[i:i + blk]):]
        self.add(out * np.sin(np.pi * np.arange(n) / n) ** 2, at, pan, 0.16 * g)

    def buzz(self, at, d=0.35, g=1.0):
        t = tt(d)
        x = sum(np.sign(np.sin(2 * np.pi * f * t)) for f in (55, 55.8, 82.6)) / 3
        self.add(lowpass(x, 420, 4) * np.sin(np.pi * t / d) ** 1.5, at, 0, 0.30 * g)

    def click(self, at, g=1.0):
        n = int(0.05 * SR)
        x = highpass(self.rng.standard_normal(n), 1500) * env(n, 0.0005, 0.004)
        x += 0.6 * np.sin(2 * np.pi * 1600 * tt(0.05)) * env(n, 0.0005, 0.01)
        self.add(x, at, 0.35, 0.35 * g)

    def chime(self, at, notes, g=1.0, pan=0.0):
        for k, n in enumerate(notes):
            self.plink(at + 0.045 * k, n, pan + (k - 1) * 0.2, 1.3 * g)

    def warm(self, at, notes, g=1.0, d=2.6):
        t = tt(d)
        x = np.zeros(len(t))
        for n in notes:
            f = hz(n)
            x += np.sin(2 * np.pi * f * t) + 0.3 * np.sin(4 * np.pi * f * t) + 0.12 * np.sin(6 * np.pi * f * t)
        x = lowpass(x / len(notes), 2500) * env(len(t), 0.05, 1.3, r=0.6)
        self.add(x, at, -0.15, 0.30 * g); self.add(np.roll(x, 900), at, 0.15, 0.26 * g)

    def typed(self, text, a, b, pan=(-0.4, 0.4), g=1.0, every=1):
        """One tick per typed character, matching render's typer timing."""
        for i, c in enumerate(text):
            if c != " " and i % every == 0:
                self.tick(a + i * (b - a) / len(text), pan[0] + (pan[1] - pan[0]) * i / len(text), g * (0.8 + 0.4 * self.rng.random()))

    # ----- output
    def write(self, here, video, out, fade=0.5):
        here = pathlib.Path(here)
        mix = np.stack([self.L, self.R], 1)
        mix = np.tanh(mix * 1.2) / 1.2
        k = int(fade * SR); mix[-k:] *= np.linspace(1, 0, k)[:, None]
        raw, norm = here / f"{out}.raw.wav", here / f"{out}.norm.wav"
        wavfile.write(raw, SR, (mix * 0.9 * 32767).astype(np.int16))
        subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(raw),
                        "-af", "loudnorm=I=-16:TP=-1.5:LRA=11,alimiter=limit=0.7:level=false", "-ar", "48000", str(norm)], check=True)
        tmp = here / f"{out}.tmp.mp4"
        subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(here / video), "-i", str(norm),
                        "-map", "0:v", "-map", "1:a", "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-shortest",
                        "-movflags", "+faststart", str(tmp)], check=True)
        tmp.replace(here / f"{out}.mp4")
        print("wrote", here / f"{out}.mp4")
