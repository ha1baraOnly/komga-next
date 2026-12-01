#!/usr/bin/env python3
"""Deterministic real archives for production browser profiling (requires Pillow)."""
import argparse
import hashlib
import io
import json
import random
import zipfile
from pathlib import Path
from xml.sax.saxutils import escape

from PIL import Image, ImageDraw, ImageFont, __version__ as pillow_version

FIXED_TIME = (2026, 1, 1, 0, 0, 0)
WORDS = ("library story mountain river forest journey morning evening paper panel "
         "chapter reader lantern bridge ocean valley garden window cloud silver "
         "amber quiet bright distant curious patient vivid memory future").split()


def entry(archive, name, data, compressed=False):
    info = zipfile.ZipInfo(name, FIXED_TIME)
    info.compress_type = zipfile.ZIP_DEFLATED if compressed else zipfile.ZIP_STORED
    archive.writestr(info, data)


def picture(width, height, seed, label):
    rng = random.Random(seed)
    image = Image.frombytes("RGB", (128, 128), rng.randbytes(128 * 128 * 3))
    image = image.resize((width, height), Image.Resampling.BILINEAR)
    draw = ImageDraw.Draw(image)
    font = ImageFont.load_default(size=max(14, width // 26))
    draw.rectangle((0, 0, width, height // 12), fill="#f4eddb")
    draw.text((width // 30, height // 40), label, font=font, fill="#212121")
    for panel in range(1, 7):
        top = height * panel // 8
        draw.rectangle((width // 20, top, width * 19 // 20, top + height // 10),
                       outline="#212121", width=max(2, width // 200))
        draw.text((width // 12, top + height // 50),
                  " ".join(rng.choices(WORDS, k=5)), font=font, fill="#111111")
    output = io.BytesIO()
    image.save(output, format="JPEG", quality=88, optimize=False, progressive=True)
    return output.getvalue()


def comic(path, pages, width, height, seed, title):
    path.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(path, "w") as archive:
        for page in range(1, pages + 1):
            entry(archive, f"{page:04d}.jpg", picture(width, height, seed + page, f"{title} / {page}"))
        entry(archive, "ComicInfo.xml",
              ("<?xml version='1.0' encoding='utf-8'?><ComicInfo><Title>" + escape(title) +
               "</Title><Year>2026</Year><Month>11</Month><Day>29</Day>"
               f"<PageCount>{pages}</PageCount></ComicInfo>").encode(), True)


def epub(path, seed, chapters=24):
    path.parent.mkdir(parents=True, exist_ok=True)
    rng = random.Random(seed)
    with zipfile.ZipFile(path, "w") as archive:
        entry(archive, "mimetype", b"application/epub+zip")
        entry(archive, "META-INF/container.xml", b"""<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>""", True)
        manifest = ['<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>',
                    '<item id="css" href="style.css" media-type="text/css"/>',
                    '<item id="cover-image" href="cover.jpg" media-type="image/jpeg" properties="cover-image"/>']
        spine = []
        navigation = []
        for chapter in range(1, chapters + 1):
            name = f"chapter-{chapter:02d}.xhtml"
            manifest.append(f'<item id="c{chapter}" href="{name}" media-type="application/xhtml+xml"/>')
            spine.append(f'<itemref idref="c{chapter}"/>')
            navigation.append(f'<li><a href="{name}">Perf chapter {chapter}</a></li>')
            paragraphs = ["<p>" + " ".join(rng.choices(WORDS, k=80)) + ".</p>" for _ in range(64)]
            text = ('<?xml version="1.0" encoding="utf-8"?>'
                    '<html xmlns="http://www.w3.org/1999/xhtml" lang="en"><head>'
                    f'<title>Perf chapter {chapter}</title><link rel="stylesheet" href="style.css"/>'
                    f'</head><body><h1>Perf chapter {chapter}</h1>' + "".join(paragraphs) + '</body></html>')
            entry(archive, "OPS/" + name, text.encode(), True)
        package = ('<?xml version="1.0" encoding="utf-8"?>'
                   '<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">'
                   '<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">'
                   '<dc:identifier id="id">urn:komga:perf:epub:1</dc:identifier>'
                   '<dc:title>Perf EPUB Book</dc:title><dc:language>en</dc:language>'
                   '<meta property="dcterms:modified">2026-01-01T00:00:00Z</meta></metadata>'
                   '<manifest>' + "".join(manifest) + '</manifest><spine>' + "".join(spine) + '</spine></package>')
        entry(archive, "OPS/content.opf", package.encode(), True)
        nav = ('<?xml version="1.0" encoding="utf-8"?>'
               '<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">'
               '<head><title>Contents</title></head><body><nav epub:type="toc"><ol>' +
               "".join(navigation) + '</ol></nav></body></html>')
        entry(archive, "OPS/nav.xhtml", nav.encode(), True)
        entry(archive, "OPS/style.css", b"body { line-height: 1.5; } h1 { margin-block: 1em; } p { text-indent: 1em; }", True)
        entry(archive, "OPS/cover.jpg", picture(600, 900, seed, "Perf EPUB Book"))


def record(root, path, **details):
    return {"path": str(path.relative_to(root)), "bytes": path.stat().st_size,
            "sha256": hashlib.sha256(path.read_bytes()).hexdigest(), **details}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("root", type=Path)
    parser.add_argument("--series", type=int, default=100)
    parser.add_argument("--series-books", type=int, default=100)
    parser.add_argument("--paged-pages", type=int, default=120)
    parser.add_argument("--webtoon-pages", type=int, default=160)
    parser.add_argument("--append", type=int, default=0)
    args = parser.parse_args()
    root = args.root.resolve()
    root.mkdir(parents=True, exist_ok=True)
    manifest_path = root / ("sse-manifest.json" if args.append else "fixture-manifest.json")
    config = vars(args).copy()
    config.pop("root")
    if manifest_path.exists():
        existing = json.loads(manifest_path.read_text())
        if existing["config"] != config:
            raise SystemExit("Fixture configuration differs; choose a new directory")
        print(json.dumps({"cached": True, "books": len(existing["books"])}))
        return
    books = []
    if args.append:
        for index in range(args.append):
            title = f"Perf Scan Issue {index + 1:03d}"
            path = root / "Perf Scan Series" / (title + ".cbz")
            comic(path, 3, 480, 720, 800000 + index * 10, title)
            books.append(record(root, path, kind="scan", pages=3, width=480, height=720))
    else:
        for series in range(1, args.series + 1):
            for number in (1, 2):
                title = f"Perf Issue {series:03d}-{number:02d}"
                path = root / f"Perf Series {series:03d}" / (title + ".cbz")
                comic(path, 3, 480, 720, series * 100 + number * 10, title)
                books.append(record(root, path, kind="library", pages=3, width=480, height=720))
        for number in range(1, args.series_books + 1):
            title = f"Perf Volume {number:03d}"
            path = root / "Perf Volume Series" / (title + ".cbz")
            comic(path, 3, 480, 720, 500000 + number * 10, title)
            books.append(record(root, path, kind="series", pages=3, width=480, height=720))
        for name, kind, pages, width, height, seed in [
            ("Perf Paged Book", "paged", args.paged_pages, 1600, 2400, 600000),
            ("Perf Webtoon Book", "webtoon", args.webtoon_pages, 1000, 4000, 700000),
        ]:
            path = root / name.replace("Book", "Series") / (name + ".cbz")
            comic(path, pages, width, height, seed, name)
            books.append(record(root, path, kind=kind, pages=pages, width=width, height=height))
        path = root / "Perf EPUB Series" / "Perf EPUB Book.epub"
        epub(path, 900000)
        books.append(record(root, path, kind="epub", chapters=24, paragraphsPerChapter=64))
    manifest = {"schemaVersion": 1, "seed": "fixed per archive", "pillow": pillow_version,
                "config": config, "books": books, "totalBytes": sum(book["bytes"] for book in books)}
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n")
    print(json.dumps({"cached": False, "books": len(books), "bytes": manifest["totalBytes"]}))


if __name__ == "__main__":
    main()
