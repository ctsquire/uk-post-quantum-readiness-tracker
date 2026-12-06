"""Check level-2 count contrast against the actual pixels painted by Chrome."""

from io import BytesIO
from pathlib import Path
import sys

from PIL import Image, ImageColor
from playwright.sync_api import sync_playwright


def luminance(rgb):
    srgb = [channel / 255 for channel in rgb]
    r, g, b = [c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4 for c in srgb]
    return 0.2126 * r + 0.7152 * g + 0.0722 * b


def contrast(text, fill):
    dark, light = sorted((luminance(text), luminance(fill)))
    return (light + 0.05) / (dark + 0.05)


def check_theme(page, theme):
    page.emulate_media(color_scheme=theme)
    bar = page.get_by_role("img", name="Banks and building societies,", exact=False)
    for selector, count in [(".l2:not(.minimum)", "12"), (".l2.minimum", "8")]:
        segment = bar.locator(selector)
        assert segment.inner_text() == count and segment.is_visible()
        ink = ImageColor.getrgb(segment.evaluate("el => getComputedStyle(el).color"))
        image = Image.open(BytesIO(segment.screenshot())).convert("RGB")
        # Sample the interior left of the centred numeral and clear of rounded corners.
        sample = image.crop((8, 4, image.width // 3, image.height - 4))
        fills = [rgb for _, rgb in sample.getcolors(maxcolors=sample.width * sample.height)]
        striped = selector == ".l2.minimum"
        assert (len(fills) > 1) == striped, (theme, selector, fills)
        ratios = [contrast(ink, fill) for fill in fills]
        print(f"{theme} {selector}: {min(ratios):.2f} to {max(ratios):.2f} (minimum 4.5)")
        assert min(ratios) >= 4.5, (theme, selector, ink, min(ratios))

    pattern = bar.locator(".l2.minimum").evaluate("el => getComputedStyle(el).backgroundImage")
    legend = page.locator(".legend .minimum")
    assert legend.is_visible() and "repeating-linear-gradient" in pattern
    assert legend.evaluate("el => getComputedStyle(el, '::before').backgroundImage") == pattern


if __name__ == "__main__":
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(channel="chrome")
        page = browser.new_page()
        page.goto(Path(sys.argv[1]).resolve().as_uri())
        for theme in ("light", "dark"):
            check_theme(page, theme)
        browser.close()
