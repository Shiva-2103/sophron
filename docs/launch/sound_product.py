"""Sound for the product film (product.html): pad + effects on the film's own times.

  python3 sound_product.py    # writes sophron-product-sound.mp4

Times come from render(t) and TYPE in product.html; change them together.
"""
import pathlib
from synth import Mix

HERE = pathlib.Path(__file__).resolve().parent
m = Mix(25.5)

# Pad: tense -> open -> moving forward -> resolve. Key of C / A minor.
CHORDS = [
    ([45, 52, 57, 60], 0.0, 4.6, 600, 0.22, 33),      # A minor, dark (problem)
    ([48, 55, 62, 64, 67], 4.6, 7.6, 1500, 0.20, 36),  # C add9, opens up (promise)
    ([41, 53, 57, 64], 7.6, 11.6, 1500, 0.19, 29),     # F major 7 (dashboard)
    ([43, 55, 62, 64], 11.6, 14.8, 1300, 0.19, 31),    # G6 (diagnose)
    ([40, 52, 59, 62, 67], 14.8, 18.4, 1500, 0.19, 28),  # E minor 7 (approve, a little suspense)
    ([48, 55, 64, 67], 18.4, 21.0, 1800, 0.20, 36),    # C major, it works (receipt)
    ([41, 53, 60, 69], 21.0, 22.8, 1600, 0.19, 29),    # F major 7 (install)
    ([48, 55, 64, 72, 76], 22.8, 24.6, 1500, 0.20, 36),  # C major, resolves on the end card
]
for notes, a, b, cut, g, root in CHORDS:
    m.pad(notes, a, b, cut, g)
    m.sub(root, a, b)

# S1 Problem
m.typed("Running LLMs on Kubernetes?", 0.15, 1.25)
m.whoosh(1.35, 0.4, up=False, g=0.5)
m.pop(1.6, 620, -0.5); m.pop(1.95, 560, 0); m.pop(2.3, 500, 0.5)
m.buzz(2.6); m.buzz(3.15)
for k in range(7):                       # the "??" flicker on the cost card
    m.tick(2.6 + k * 0.25, 0.5, 0.45)
m.whoosh(4.45, 0.55, up=True, g=0.9)     # cards fly into the logo
# S2 Promise
m.pop(4.9, 700, 0, 1.1)
m.warm(4.95, [60, 64, 67, 74], 0.8, d=2.2)
m.plink(5.8, 76, -0.2, 0.8); m.plink(6.05, 79, 0.2, 0.9)
# S3 Dashboard
m.whoosh(7.45, 0.6, up=True, g=0.9)      # dashboard rises in
m.pop(8.1, 900, 0, 0.7)                  # caption pill
for k in range(6):                       # numbers counting up
    m.tick(8.05 + k * 0.14, -0.3 + 0.12 * k, 0.6)
m.whoosh(9.0, 0.7, up=True, g=0.6)       # zoom to the tiles
m.whoosh(10.3, 0.7, up=True, pan=0.4, g=0.6)  # zoom to "Needs you"
m.pop(10.35, 900, 0, 0.7)
m.plink(10.95, 81, 0.4, 0.9)             # the waiting fix lights up
# S4 Diagnose
m.whoosh(11.45, 0.45, up=False, g=0.7)
m.pop(11.7, 760, -0.3); m.pop(11.9, 700, 0.5)
for i in range(4):
    m.pop(12.05 + i * 0.32, 1000 + 60 * i, -0.3, 0.45)
for i in range(6):
    m.plink(12.3 + i * 0.18, 72 + [0, 2, 4, 7, 9, 12][i], 0.5, 0.45)
# S5 Approve
m.whoosh(14.75, 0.45, up=True, g=0.6)
m.pop(14.95, 640, -0.6); m.pop(15.1, 700, 0); m.pop(15.25, 760, 0.6)
m.typed("kubectl sophron fixes", 15.35, 15.95, pan=(0.5, 0.7), g=0.9)
m.click(16.45)                           # Approve pressed in Slack
m.pop(16.7, 1180, 0, 0.9)                # dashboard flips
m.plink(16.9, 84, 0.6, 0.9)              # terminal row: applied
m.plink(17.3, 79, 0, 0.8); m.plink(17.38, 84, 0, 0.6)   # "One fix. One audit log."
# S6 Receipt
m.whoosh(18.3, 0.45, up=False, g=0.6)
m.chime(18.55, [84, 88, 91, 96])         # it works: resolved and verified
for i in range(4):
    m.plink(19.1 + i * 0.25, [72, 76, 79, 84][i], 0.5, 0.55)   # audit chain links
# S7 Install
m.whoosh(20.95, 0.4, up=True, g=0.5)
m.typed("helm install sophron oci://ghcr.io/shiva-2103/charts/sophron", 21.3, 22.15, pan=(-0.4, 0.4), g=0.7, every=2)
m.pop(22.25, 1100, 0, 0.8); m.plink(22.3, 88, 0, 0.7)
# S8 End
m.whoosh(22.7, 0.5, up=True, g=0.7)
m.pop(22.88, 700, 0, 1.1)
m.warm(22.95, [60, 64, 67, 71, 74], 1.0)

m.write(HERE, "sophron-product.mp4", "sophron-product-sound")
