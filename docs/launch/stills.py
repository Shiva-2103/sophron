"""Draw single frames of film.html for checking: python3 stills.py 1.5 3.3 6.5 ..."""
import sys, pathlib
from playwright.sync_api import sync_playwright

HERE = pathlib.Path(__file__).resolve().parent
out = HERE / "stills"; out.mkdir(exist_ok=True)
with sync_playwright() as p:
    b = p.chromium.launch()
    pg = b.new_page(viewport={"width": 1920, "height": 1080})
    pg.goto((HERE / "film.html").as_uri())
    pg.wait_for_function("window.READY === true")
    for a in sys.argv[1:]:
        pg.evaluate(f"render({float(a)})")
        f = out / f"t{float(a):05.2f}.png"
        pg.screenshot(path=str(f))
        print(f)
    b.close()
