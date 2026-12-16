"""Synthesise the launch film's sound (no samples): a pad plus effects on the film's own times.

  python3 sound.py    # writes sound.wav, sound-norm.wav, sophron-launch-sound.mp4

Times below come from render(t) in film.html; change them together.
"""
import pathlib, subprocess
import numpy as np
from scipy.io import wavfile
from scipy.signal import butter, sosfilt

HERE = pathlib.Path(__file__).resolve().parent
SR, DUR = 48000, 12.0
N = int(SR * DUR)
rng = np.random.default_rng(7)
L = np.zeros(N); R = np.zeros(N)


def tt(d): return np.arange(int(SR * d)) / SR
def hz(note): return 440.0 * 2 ** ((note - 69) / 12)   # MIDI note -> Hz


def add(sig, at, pan=0.0, gain=1.0):
    """Mix a mono signal in at time `at` (s); pan -1 left .. +1 right."""
    i = int(at * SR); j = min(N, i + len(sig)); s = sig[: j - i] * gain
    L[i:j] += s * np.sqrt((1 - pan) / 2) * 1.414
    R[i:j] += s * np.sqrt((1 + pan) / 2) * 1.414


def env(n, a, d, sustain=0.0, r=None):
    """Attack/decay envelope in seconds over n samples, exponential decay."""
    t = np.arange(n) / SR
    e = np.minimum(1, t / max(a, 1e-4)) * (sustain + (1 - sustain) * np.exp(-np.maximum(0, t - a) / d))
    if r:
        e *= np.clip((n / SR - t) / r, 0, 1)
    return e


def lowpass(x, f, order=2): return sosfilt(butter(order, f, "low", fs=SR, output="sos"), x)
def highpass(x, f, order=2): return sosfilt(butter(order, f, "high", fs=SR, output="sos"), x)
def bandpass(x, a, b): return sosfilt(butter(2, [a, b], "band", fs=SR, output="sos"), x)


# ---------- Pad: soft detuned saws through a slow low-pass ----------
def saw(f, t):
    return 2 * ((f * t) % 1.0) - 1


def pad_chord(notes, start, end, cutoff, gain):
    d = end - start + 0.9          # overlap into the next chord
    t = tt(d)
    x = np.zeros(len(t))
    for k, n in enumerate(notes):
        for det in (-0.12, 0.0, 0.11):
            x += saw(hz(n + det), t + 0.37 * k)
    x = lowpass(x / (len(notes) * 3), cutoff, 2)
    fade = np.minimum(1, t / 0.45) * np.clip((d - t) / 0.9, 0, 1)
    sl = x * fade * gain * 0.8
    add(sl, start, pan=-0.25, gain=1.0)
    # a slightly different voicing on the right for width
    add(np.roll(sl, 600), start, pan=0.25, gain=0.9)


# Key of C. Neutral -> darker -> brighter -> resolve.
pad_chord([48, 55, 62, 64], 0.0, 2.0, 900, 0.20)      # C add9, soft and open (hook)
pad_chord([45, 52, 57, 60], 2.0, 4.0, 650, 0.22)      # A minor, lower and darker (problem)
pad_chord([48, 55, 64, 67], 4.0, 6.5, 1400, 0.20)     # C major, brighter (diagnosis, approvals)
pad_chord([43, 55, 62, 71], 6.5, 9.0, 1700, 0.19)     # G major 7th, lifting (approved, fixed)
pad_chord([41, 53, 60, 69], 9.0, 10.2, 1600, 0.18)    # F major 7th (logo arrives)
pad_chord([48, 55, 64, 72, 76], 10.2, 11.1, 1500, 0.2)  # C major: resolves and holds to the end

# Sub bass under the pad, following the roots
for root, a, b in [(36, 0, 2), (33, 2, 4), (36, 4, 6.5), (31, 6.5, 9), (29, 9, 10.2), (36, 10.2, 11.1)]:
    t = tt(b - a + 0.9)
    s = np.sin(2 * np.pi * hz(root) * t) * np.minimum(1, t / 0.3) * np.clip((len(t) / SR - t) / 0.9, 0, 1)
    add(s, a, gain=0.10)


# ---------- Effects ----------
def tick(at, pan=0.0, g=1.0):       # soft key tick
    n = int(0.035 * SR)
    x = bandpass(rng.standard_normal(n), 1800, 4800) * env(n, 0.003, 0.008)
    x /= np.abs(x).max() + 1e-9                       # same peak for every tick (AAC-safe)
    add(x, at, pan, 0.23 * g)


def pop(at, f=880, pan=0.0, g=1.0):  # small bubble pop: falling sine blip
    t = tt(0.12)
    ph = 2 * np.pi * np.cumsum(f * (1 + 0.6 * np.exp(-t / 0.015))) / SR
    add(np.sin(ph) * env(len(t), 0.002, 0.03), at, pan, 0.32 * g)


def plink(at, note, pan=0.0, g=1.0):  # bell-like plink for the travelling card
    t = tt(0.9)
    f = hz(note)
    x = (np.sin(2 * np.pi * f * t) + 0.35 * np.sin(2 * np.pi * f * 2.76 * t) * np.exp(-t / 0.08)
         + 0.2 * np.sin(2 * np.pi * f * 5.4 * t) * np.exp(-t / 0.04))
    add(x * env(len(t), 0.002, 0.28), at, pan, 0.2 * g)


def whoosh(at, d=0.5, up=True, pan=0.0, g=1.0):  # filtered-noise sweep
    n = int(d * SR)
    x = rng.standard_normal(n)
    out = np.zeros(n); blk = 1200
    for i in range(0, n, blk):
        p = i / n
        f = 300 + (2600 if up else 2600 * (1 - p)) * (p if up else 1)
        seg = x[max(0, i - 400): i + blk]
        out[i:i + blk] = bandpass(seg, f, f * 1.8)[-len(out[i:i + blk]):]
    e = np.sin(np.pi * np.arange(n) / n) ** 2
    add(out * e, at, pan, 0.16 * g)


def buzz(at, d=0.35, g=1.0):        # low uneasy buzz for the red pulse
    t = tt(d)
    x = sum(np.sign(np.sin(2 * np.pi * f * t)) for f in (55, 55.8, 82.6)) / 3
    x = lowpass(x, 420, 4) * np.sin(np.pi * t / d) ** 1.5
    add(x, at, 0, 0.30 * g)


def click(at, g=1.0):               # button press
    n = int(0.05 * SR)
    x = highpass(rng.standard_normal(n), 1500) * env(n, 0.0005, 0.004)
    t = tt(0.05)
    x += 0.6 * np.sin(2 * np.pi * 1600 * t) * env(n, 0.0005, 0.01)
    add(x, at, 0.35, 0.35 * g)


def chime(at, notes, g=1.0, pan=0.0):  # bright "it works" chime: stacked plinks, slightly strummed
    for k, n in enumerate(notes):
        plink(at + 0.045 * k, n, pan + (k - 1) * 0.2, 1.3 * g)


def warm_chord(at, notes, g=1.0):   # soft rounded chord on the logo
    t = tt(2.6)
    x = np.zeros(len(t))
    for n in notes:
        f = hz(n)
        x += np.sin(2 * np.pi * f * t) + 0.3 * np.sin(2 * np.pi * 2 * f * t) + 0.12 * np.sin(2 * np.pi * 3 * f * t)
    x = lowpass(x / len(notes), 2500) * env(len(t), 0.05, 1.3, r=0.6)
    add(x, at, -0.15, 0.30 * g); add(np.roll(x, 900), at, 0.15, 0.26 * g)


# Hook: one tick per typed character (same timing as render: chars appear across 0.15-1.45 s)
HOOK = "Why did the model pod restart again?"
TYPE_A, TYPE_B = 0.15, 1.45
for i, c in enumerate(HOOK):
    if c != " ":
        at = TYPE_A + i * (TYPE_B - TYPE_A) / len(HOOK)
        tick(at, pan=-0.4 + 0.8 * i / len(HOOK), g=0.8 + 0.4 * rng.random())

# Problem
whoosh(2.0, 0.45, up=False, g=0.7)        # question lifts away
pop(2.15, 620); pop(2.22, 520, g=0.7)     # card + red pill
buzz(2.7); buzz(3.25)                     # red pulses
# Diagnosis
plink(4.15, 76, -0.1)                     # card changes: root cause found
pop(4.1, 990, 0.3)                        # badge
for k in range(6):                        # count-up 0 -> 45 s
    tick(4.15 + k * 0.1, 0.3, 0.7)
# Approvals
whoosh(5.4, 0.5, up=True, pan=-0.3)       # card slides left
plink(5.55, 79, -0.4)                     # card: waiting for approval
pop(5.8, 880, 0.5); pop(5.95, 780, 0.5)   # Slack and dashboard panels
click(6.5)                                # Approve pressed in Slack
pop(6.75, 1180, 0.5, 0.9)                 # dashboard row flips to approved
plink(6.7, 83, -0.3, 0.8)                 # card: approved by slack:shiva
# Receipt
whoosh(7.6, 0.45, up=False)               # card returns to centre
chime(7.85, [84, 88, 91, 96])             # it works: fixed and verified
# End card
whoosh(9.0, 0.6, up=True, g=0.8)          # card shrinks into the logo
pop(9.38, 700, 0, 1.1)                    # logo mark pops
warm_chord(9.45, [60, 64, 67, 71, 74])    # warm chord on the logo

# Soft limiter, write, normalise, mux
mix = np.stack([L, R], 1)
mix = np.tanh(mix * 1.2) / 1.2
mix[-int(0.4 * SR):] *= np.linspace(1, 0, int(0.4 * SR))[:, None]   # fade the last 0.4 s
wavfile.write(HERE / "sound.wav", SR, (mix * 0.9 * 32767).astype(np.int16))

subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(HERE / "sound.wav"),
                "-af", "loudnorm=I=-16:TP=-1.5:LRA=11,alimiter=limit=0.7:level=false", "-ar", "48000", str(HERE / "sound-norm.wav")], check=True)
tmp = HERE / "sophron-launch-sound.tmp.mp4"
subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", str(HERE / "sophron-launch.mp4"), "-i", str(HERE / "sound-norm.wav"),
                "-map", "0:v", "-map", "1:a", "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-shortest",
                "-movflags", "+faststart", str(tmp)], check=True)
tmp.replace(HERE / "sophron-launch-sound.mp4")
print("wrote", HERE / "sophron-launch-sound.mp4")
