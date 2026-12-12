"""Draw single frames for checking.

  python3 stills.py 1.5 3.3 6.5                 # launch film (film.html)
  python3 stills.py --film product 9.5 16.6     # product film (product.html)
"""
import sys, pathlib
from playwright.sync_api import sync_playwright

HERE = pathlib.Path(__file__).resolve().parent
out = HERE / "stills"; out.mkdir(exist_ok=True)
args = sys.argv[1:]
html = "film.html"
if args[:1] == ["--film"]:
    html, args = f"{args[1]}.html", args[2:]

with sync_playwright() as p:
    b = p.chromium.launch()
    pg = b.new_page(viewport={"width": 1920, "height": 1080})
    pg.goto((HERE / html).as_uri())
    pg.wait_for_function("window.READY === true")
    for a in args:
        pg.evaluate(f"render({float(a)})")
        f = out / f"{html[:-5]}-t{float(a):05.2f}.png"
        pg.screenshot(path=str(f))
        print(f)
    b.close()
