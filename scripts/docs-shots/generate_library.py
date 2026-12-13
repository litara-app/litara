#!/usr/bin/env python3
"""Generate the synthetic demo library used for documentation screenshots.

Everything is invented: titles, authors, series, blurbs and the covers (drawn here, no artwork or text from real
books). The output is deterministic (fixed seed), so screenshots are repeatable.

    python3 generate_library.py OUTPUT_DIR

Writes EPUBs (one folder per author), a few audiobooks (short silent MP3s with a cover; needs ffmpeg) and returns
quickly if OUTPUT_DIR already holds the library.
"""
import colorsys
import hashlib
import io
import os
import random
import shutil
import subprocess
import sys
import uuid
import zipfile
from xml.sax.saxutils import escape

from PIL import Image, ImageDraw, ImageFont

FONT_BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSerif-Bold.ttf"
FONT_REG = "/usr/share/fonts/truetype/dejavu/DejaVuSerif.ttf"

# (author, [(series, [titles in order])], [standalone titles]) - all invented.
CATALOG = [
    ("Marisol Vantreese", [("The Saltglass Chronicles", ["The Glass Tide", "A Harbour of Ash", "Lanterns Under Water", "The Last Salt Road"])], ["Quiet Weather in Pellham"]),
    ("Odrin Fallowmere", [("Cinderwake", ["Cinderwake", "The Ember Archive", "Smoke Without Crown"])], ["The Cartographer's Apprentice", "Brass and Barley"]),
    ("Tessaly Brandt", [("The Orchard Heist Mysteries", ["Murder Among the Pears", "A Cider Most Foul", "The Case of the Missing Scarecrow", "Windfall"])], []),
    ("Ignatius Pell", [], ["The Clockmaker's Regret", "Nine Winters in Orrery", "A Field Guide to Small Disasters", "The Lamplighter's Daughter"]),
    ("Yvette Okonkwo-Hale", [("Starward Drift", ["Starward Drift", "Tidal Locked", "The Quiet Between Suns"])], ["Orbital Resonance"]),
    ("Corwin Aldous Reyes", [("The Hollow Crown Cycle", ["The Hollow Crown", "Ravens of the Long Night", "A Throne of Thistles", "The Winter Oath", "Crown of Embers"])], []),
    ("Ludmila Strand", [], ["The Salt Merchant's Wife", "Beneath the Birch Moon", "Letters from a Lighthouse", "Fifty Ways to Leave Dunmore"]),
    ("Peregrine Ashdown", [("Inspector Moth", ["Inspector Moth Investigates", "Moth and the Midnight Ledger", "The Vanishing at Vesper Lane"])], ["The Gentleman's Guide to Ghosts"]),
    ("Anneliese Rook", [("Ferncliff Academy", ["The Ferncliff Letters", "The Secret of the Eighth Stair", "Ferncliff in Winter", "The Last Term"])], []),
    ("Basil Thornquist", [], ["A Brief History of Rain", "The Mapmaker's Hands", "Understanding Tides", "The Long Walk to Kettering", "On Keeping Bees Badly"]),
    ("Saoirse Delacroix-Min", [("The Paper Moons", ["The Paper Moons", "Moons of Ink and Thread"])], ["Velvet Hours", "The Midnight Greenhouse"]),
    ("Hartley Quince", [("Rustwater", ["Rustwater", "Rustwater Rising", "The Rustwater Accord"])], ["Gears of Tomorrow"]),
    ("Imogen Fairweather", [], ["The Moth Lantern", "Summer at Greywick", "The Baker's Dozen", "Secrets of the Tidewater Inn"]),
    ("Dmitri Volkonsky-Park", [("The Ninth Meridian", ["The Ninth Meridian", "Beyond the Ninth", "Meridian's End"])], ["Cold Signal"]),
    ("Philippa Gorse", [("Hedgerow Tales", ["The Hedgehog Postman", "The Badger's Birthday", "A Fox in the Fog"])], []),
    ("Tobias Wrenfield", [], ["The Salt and the Stars", "Notes on a Burning Library", "The Weight of Feathers", "Slow Rivers"]),
    ("Elodie Marchetti", [("Court of Lanterns", ["Court of Lanterns", "Court of Thorns and Tallow", "Court of Ash and Honey"])], ["The Winter Masquerade"]),
    ("Rafferty Boyle", [("Captain Quill", ["Captain Quill and the Copper Sea", "Captain Quill and the Drowned Bell"])], ["The Smuggler's Almanac"]),
    ("Nakamura Ibsen", [], ["The Origami Detective", "Seven Doors to Kyoto Station", "Clockwork Sparrow"]),
    ("Winifred Lacey", [("The Midwife of Marrow Lane", ["The Midwife of Marrow Lane", "The Midwife's Winter"])], ["Tea at the End of the World"]),
    ("Augustin Vale", [("Ledger of the Lost", ["Ledger of the Lost", "The Second Ledger", "The Final Page"])], ["A Study in Marginalia"]),
    ("Zofia Bellweather", [], ["How to Haunt a House", "The Reluctant Necromancer's Cookbook", "Dragons of the Allotment"]),
]
# Audiobook-only titles (an audiobook folder is its own title unless a metadata match joins it to an ebook).
AUDIO_ONLY = [
    ("Marisol Vantreese", "The Tide Reader", None, None), ("Odrin Fallowmere", "Ash Roads", "Cinderwake Shorts", 1),
    ("Odrin Fallowmere", "Ash Roads Revisited", "Cinderwake Shorts", 2), ("Yvette Okonkwo-Hale", "The Long Orbit Home", None, None),
    ("Corwin Aldous Reyes", "Songs of the Hollow Crown", None, None), ("Tessaly Brandt", "Pears and Poison", None, None),
    ("Philippa Gorse", "The Hedgehog Postman's Christmas", None, None), ("Zofia Bellweather", "Dragons of the Allotment: Live", None, None),
    ("Basil Thornquist", "Understanding Tides, Read Aloud", None, None), ("Rafferty Boyle", "Captain Quill's Sea Songs", None, None),
    ("Saoirse Delacroix-Min", "The Midnight Greenhouse, Part One", "Greenhouse Serial", 1),
    ("Saoirse Delacroix-Min", "The Midnight Greenhouse, Part Two", "Greenhouse Serial", 2),
]
LANGS = {"The Origami Detective": "ja", "Seven Doors to Kyoto Station": "en", "Velvet Hours": "fr", "The Winter Masquerade": "fr"}
PUBLISHERS = ["Lantern & Loom", "Fennel Press", "Harrowgate Books", "Tidewater House", "Mossbank Editions", "Kestrel & Crane"]
WORDS = "lantern harbour ember orchard thistle salt glass moth winter ledger meridian velvet brass copper rain river feather ash honey".split()
HUES = [0.02, 0.08, 0.12, 0.33, 0.45, 0.52, 0.58, 0.64, 0.72, 0.80, 0.92]


def rnd(key):
    return random.Random(int(hashlib.sha256(key.encode()).hexdigest()[:12], 16))


def cover(title, author, series_n=None, size=(600, 900)):
    """A drawn cover: a coloured field, a few shapes, the title and the author. Deterministic per title."""
    r = rnd("cover:" + title)
    w, h = size
    hue = HUES[int(hashlib.md5(title.encode()).hexdigest(), 16) % len(HUES)]
    top = tuple(int(c * 255) for c in colorsys.hls_to_rgb(hue, 0.30 + r.random() * 0.12, 0.55))
    bot = tuple(int(c * 255) for c in colorsys.hls_to_rgb((hue + 0.04) % 1, 0.14 + r.random() * 0.08, 0.5))
    img = Image.new("RGB", size, top)
    d = ImageDraw.Draw(img)
    for y in range(h):
        t = y / h
        d.line([(0, y), (w, y)], fill=tuple(int(top[i] * (1 - t) + bot[i] * t) for i in range(3)))
    accent = tuple(int(c * 255) for c in colorsys.hls_to_rgb((hue + 0.5 + r.random() * 0.1) % 1, 0.72, 0.6))
    ov = Image.new("RGBA", size, (0, 0, 0, 0))
    od = ImageDraw.Draw(ov)
    style = r.randint(0, 3)
    for _ in range(r.randint(3, 6)):
        cx, cy, rad = r.randint(0, w), r.randint(int(h * .3), int(h * .85)), r.randint(60, 240)
        col = accent + (r.randint(40, 110),)
        if style == 0:
            od.ellipse([cx - rad, cy - rad, cx + rad, cy + rad], fill=col)
        elif style == 1:
            od.polygon([(cx, cy - rad), (cx + rad, cy + rad), (cx - rad, cy + rad)], fill=col)
        elif style == 2:
            od.rectangle([cx - rad, cy - rad // 3, cx + rad, cy + rad // 3], fill=col)
        else:
            od.arc([cx - rad, cy - rad, cx + rad, cy + rad], 200, 340, fill=col, width=18)
    img = Image.alpha_composite(img.convert("RGBA"), ov).convert("RGB")
    d = ImageDraw.Draw(img)
    d.rectangle([28, 28, w - 28, h - 28], outline=accent, width=3)

    def wrap(text, font, width):
        lines, cur = [], ""
        for word in text.split():
            trial = (cur + " " + word).strip()
            if d.textlength(trial, font=font) <= width:
                cur = trial
            else:
                lines.append(cur)
                cur = word
        return lines + [cur]

    tf = ImageFont.truetype(FONT_BOLD, 54)
    lines = wrap(title, tf, w - 120)
    if len(lines) > 4:
        tf = ImageFont.truetype(FONT_BOLD, 42)
        lines = wrap(title, tf, w - 120)
    y = 90
    for line in lines:
        d.text((w / 2, y), line, font=tf, fill=(255, 250, 240), anchor="ma")
        y += tf.size + 10
    af = ImageFont.truetype(FONT_REG, 34)
    d.text((w / 2, h - 90), author.upper() if len(author) < 22 else author, font=af, fill=(255, 245, 225), anchor="ms")
    buf = io.BytesIO()
    img.save(buf, "JPEG", quality=82)
    return buf.getvalue()


def blurb(title, r):
    a, b, c = r.sample(WORDS, 3)
    return (f"When the {a} season turns, an unlikely pair discovers what lies beneath the {b}. "
            f"“{title}” is an invented story about {c}s, old debts and the long way home.")


def epub(path, title, author, series, idx, year, pub, lang, desc):
    uid = str(uuid.uuid5(uuid.NAMESPACE_URL, "litara-demo/" + title))
    meta = [f'<dc:identifier id="id">urn:uuid:{uid}</dc:identifier>', f"<dc:title>{escape(title)}</dc:title>",
            f"<dc:creator>{escape(author)}</dc:creator>", f"<dc:language>{lang}</dc:language>", f"<dc:publisher>{escape(pub)}</dc:publisher>",
            f"<dc:date>{year}-03-15</dc:date>", f"<dc:description>{escape(desc)}</dc:description>",
            '<meta name="cover" content="cover-img"/>']
    if series:
        meta += [f'<meta name="calibre:series" content="{escape(series)}"/>', f'<meta name="calibre:series_index" content="{idx}"/>']
    opf = ('<?xml version="1.0" encoding="utf-8"?><package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id">'
           '<metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">' + "".join(meta) + "</metadata>"
           '<manifest><item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>'
           '<item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>'
           '<item id="cover-img" href="cover.jpg" media-type="image/jpeg"/></manifest>'
           '<spine toc="ncx"><itemref idref="c1"/></spine></package>')
    ncx = ('<?xml version="1.0"?><ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><head/><docTitle><text>' + escape(title) +
           '</text></docTitle><navMap><navPoint id="n1" playOrder="1"><navLabel><text>Chapter 1</text></navLabel><content src="c1.xhtml"/></navPoint></navMap></ncx>')
    body = ('<?xml version="1.0" encoding="utf-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>' + escape(title) + '</title></head><body>'
            f"<h1>{escape(title)}</h1><p>{escape(desc)}</p><p>This is placeholder text in an invented book, made to show Litara in documentation.</p></body></html>")
    with zipfile.ZipFile(path, "w") as z:
        z.writestr(zipfile.ZipInfo("mimetype"), "application/epub+zip")
        z.writestr("META-INF/container.xml", '<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles>'
                   '<rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>', zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/content.opf", opf, zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/toc.ncx", ncx, zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/c1.xhtml", body, zipfile.ZIP_DEFLATED)
        z.writestr("OEBPS/cover.jpg", cover(title, author, idx))


def audiobook(path, title, author, series, idx, year, cover_jpg, tmp):
    """A short silent MP3 with tags and an embedded cover (needs ffmpeg)."""
    cj = os.path.join(tmp, "cover.jpg")
    open(cj, "wb").write(cover_jpg)
    open(os.path.join(os.path.dirname(path), "cover.jpg"), "wb").write(cover_jpg)  # setup.mjs uploads it as the audio cover
    cmd = ["ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "anullsrc=r=22050:cl=mono", "-i", cj, "-t", "20", "-map", "0:a", "-map", "1:v",
           "-c:a", "libmp3lame", "-b:a", "24k", "-c:v", "copy", "-id3v2_version", "3", "-metadata:s:v", "title=Cover",
           "-metadata", f"title={title}", "-metadata", f"artist={author}", "-metadata", f"album={title}", "-metadata", f"date={year}",
           "-metadata", f"track={int(idx) if idx else 1}", "-metadata", "genre=Audiobook", path]
    subprocess.run(cmd, check=True)


def main(out):
    if os.path.isdir(out) and os.listdir(out):
        print("library already present:", out)
        return
    os.makedirs(out, exist_ok=True)
    tmp = os.path.join(out, ".tmp")
    os.makedirs(tmp, exist_ok=True)
    n = 0
    for ai, (author, series_list, standalones) in enumerate(CATALOG):
        books = [(t, s, i + 1) for s, ts in series_list for i, t in enumerate(ts)] + [(t, None, None) for t in standalones]
        for title, series, idx in books:
            r = rnd("meta:" + title)
            year = r.randint(2004, 2025)
            if series:
                year = 2008 + ai % 6 + idx * 2
            pub = PUBLISHERS[r.randrange(len(PUBLISHERS))]
            lang = LANGS.get(title, "en")
            folder = os.path.join(out, author)
            os.makedirs(folder, exist_ok=True)
            fname = (f"{series} {idx:02d} - " if series else "") + title.replace("/", "-")
            epub(os.path.join(folder, fname + ".epub"), title, author, series, idx, year, pub, lang, blurb(title, r))
            n += 1
            if False:
                adir = os.path.join(folder, title.replace("/", "-"))  # an audiobook is a folder (ADR-0061)
                os.makedirs(adir, exist_ok=True)
                audiobook(os.path.join(adir, title.replace("/", "-") + ".mp3"), title, author, series, idx, year, cover(title, author, idx), tmp)
                n += 1
    for author, title, series, idx in AUDIO_ONLY:
        r = rnd("meta:" + title)
        adir = os.path.join(out, author, title)  # an audiobook is a folder (ADR-0061)
        os.makedirs(adir, exist_ok=True)
        audiobook(os.path.join(adir, title + ".mp3"), title, author, series, idx, r.randint(2010, 2025), cover(title, author, idx), tmp)
        n += 1
    shutil.rmtree(tmp, ignore_errors=True)
    print(f"generated {n} files in {out}")


if __name__ == "__main__":
    main(sys.argv[1])
