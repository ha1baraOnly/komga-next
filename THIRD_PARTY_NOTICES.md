# Third-Party Notices

This project is a Go reimplementation that aims to be compatible with
[Komga](https://komga.org/).
Upstream Komga is used as a behavioral reference.
The web frontend is an independent React application under `webui/react/`; it keeps the EPUB reader engine and reader styling assets from the R2D2BC/Readium lineage described below.

This project is not affiliated with, sponsored by, or endorsed by the upstream
Komga project unless explicitly stated by the upstream project.

## Komga

- Project: Komga
- Website: <https://komga.org/>
- Source: <https://github.com/gotson/komga>
- License: MIT License

The upstream Komga license notice is reproduced below.

```text
MIT License

Copyright (c) 2019 Gauthier Roebroeck

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Release packaging note

When publishing source archives, binaries, container images, or other release artifacts, include this file, this project's `LICENSE`, and the complete `licenses/go/` and `webui/react/licenses/` directories.
The container preserves this repository-relative layout under `/app/licenses/`.
The Debian runtime also retains its installed system packages' copyright files under `/usr/share/doc/*/copyright`; the separate PostgreSQL image has its own notices.

## Go application dependencies

The [Go dependency notices](licenses/go/README.md) cover the package graph selected for the Linux amd64 and arm64 application builds, including `modernc.org/sqlite` and its selected dependencies as well as notices from the Go 1.26.6 distribution.
The index identifies versions, original files, checksums, and a remaining attribution question; the graph is a conservative inventory and may include packages eliminated by the linker.
Review and update it when Go dependencies, build tags, toolchain or target platforms change.

## React frontend, reader, CSS, and fonts

The React application is pinned by `webui/react/package-lock.json`.
It vendors `@d-i-t-a/reader` 2.4.0 from source commit `3ebc8cddc83f1249d12135717f87b0ab1e9a9888` under `webui/react/vendor/dita-reader/`.
The reader's Readium CSS assets are copied byte-for-byte into `webui/react/src/assets/readium/`.

Full license texts and notices are retained in the following files:

| Distributed source or asset | License and original notices |
| --- | --- |
| Vendored Readium CSS | [BSD-3-Clause](webui/react/licenses/Readium-CSS-BSD-3-Clause.txt), Copyright (c) 2017, Readium |
| R2D2BC reader and reader styling | [Apache-2.0](webui/react/licenses/R2D2BC-Apache-2.0.txt), [original NOTICE](webui/react/licenses/R2D2BC-NOTICE.txt), and [prepared bundle notices](webui/react/licenses/R2D2BC-bundled-NOTICES.txt); Copyright 2018-2020 DITA (AM Consulting LLC) |
| Materialize CSS included in reader styling | [MIT](webui/react/licenses/Materialize-MIT.txt), Copyright (c) 2014-2018 Materialize |
| `@fontsource-variable/plus-jakarta-sans` 5.3.0 font files | [SIL OFL 1.1](webui/react/licenses/Plus-Jakarta-Sans-OFL-1.1.txt), Copyright 2020 The Plus Jakarta Sans Project Authors |
| shadcn/ui derived UI component templates (`webui/react/src/components/ui/`) | [MIT](webui/react/licenses/shadcn-ui-MIT.txt), Copyright (c) 2023 shadcn |
| Installed application runtime dependencies | [original published license/notice documents](webui/react/licenses/npm-runtime-NOTICES.txt) and [versions, metadata, document hashes, and lock digest](webui/react/licenses/npm-runtime-packages.json) |

The reader's original NOTICE also names OpenDyslexic under SIL OFL.
Its [original OFL text](webui/react/licenses/OpenDyslexic-OFL.txt) is preserved from the pinned reader source; this install does not bundle the reader's example OpenDyslexic font files.
Fonts provided at runtime through the Go font API are supplied separately from these npm assets.
Shared terms for packages whose published archive supplies only license metadata are in `MIT.txt`, `ISC.txt`, and `CC0-1.0.txt`.

See [frontend license provenance](webui/react/licenses/README.md) for exact sources and the regeneration procedure.
Build-only tools and separately added runtime programs are outside these dependency inventories and require their own notices when redistributed.
