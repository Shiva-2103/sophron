"""Render a film page to an .mp4 (silent), one .mp4 per scene, then concat.

  python3 render.py                          # launch film: film.html -> sophron-launch.mp4
  python3 render.py approve                  # re-render one scene, then join again
  python3 render.py --film product           # product film: product.html -> sophron-product.mp4
  python3 render.py --film product dashboard # one scene of the product film

Each frame: render(frame/30) in Chromium, JPEG q92 piped into ffmpeg.
"""
import json, os, pathlib, subprocess, sys
from playwright.sync_api import sync_playwright

HERE = pathlib.Path(__file__).resolve().parent
FPS = 30
args = sys.argv[1:]
FILM = "launch"
if args[:1] == ["--film"]:
    FILM, args = args[1], args[2:]
HTML = HERE / ("film.html" if FILM == "launch" else f"{FILM}.html")
SCENES_DIR = HERE / "scenes" / FILM; SCENES_DIR.mkdir(parents=True, exist_ok=True)
OUT = HERE / f"sophron-{FILM}.mp4"


def render_scene(page, name, a, b):
    final = SCENES_DIR / f"{name}.mp4"
    tmp = SCENES_DIR / f"{name}.tmp.mp4"
    f0, f1 = round(a * FPS), round(b * FPS)
    ff = subprocess.Popen(
        ["ffmpeg", "-y", "-loglevel", "error", "-f", "image2pipe", "-c:v", "mjpeg", "-framerate", str(FPS), "-i", "-",
         "-c:v", "libx264", "-crf", "18", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-r", str(FPS), str(tmp)],
        stdin=subprocess.PIPE)
    for f in range(f0, f1):
        page.evaluate(f"render({f / FPS})")
        ff.stdin.write(page.screenshot(type="jpeg", quality=92))
    ff.stdin.close()
    if ff.wait() != 0:
        sys.exit(f"ffmpeg failed on {name}")
    os.replace(tmp, final)
    print(f"{name}: frames {f0}-{f1 - 1}")


def join(names):
    lst = SCENES_DIR / "list.txt"
    lst.write_text("".join(f"file '{n}.mp4'\n" for n in names))
    tmp = HERE / f"sophron-{FILM}.tmp.mp4"
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-f", "concat", "-safe", "0", "-i", str(lst),
                    "-c", "copy", "-movflags", "+faststart", str(tmp)], check=True)
    os.replace(tmp, OUT)
    print("wrote", OUT)


with sync_playwright() as p:
    browser = p.chromium.launch()
    page = browser.new_page(viewport={"width": 1920, "height": 1080})
    page.goto(HTML.as_uri())
    page.wait_for_function("window.READY === true")
    scenes = page.evaluate("SCENES")
    only = set(args)
    for name, a, b in scenes:
        if not only or name in only:
            render_scene(page, name, a, b)
    browser.close()
join([s[0] for s in scenes])
