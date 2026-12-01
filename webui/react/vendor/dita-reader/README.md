# Vendored `@d-i-t-a/reader` (R2D2BC fork)

This directory carries the frozen build output of the `gotson/R2D2BC` fork pinned at
commit `3ebc8cddc83f1249d12135717f87b0ab1e9a9888` (version 2.4.0 lineage).

## Contents

- `esm/index.js` — upstream esbuild ESM bundle with the trailing
  `//# sourceMappingURL=index.js.map` comment removed (the source map is not shipped).
- `types/` — upstream TypeScript declarations copied verbatim from `dist/types/`.
- `reader.css` — upstream reader stylesheet with the trailing
  `/*# sourceMappingURL=reader.css.map */` comment removed.
- `LICENSE` — upstream Apache-2.0 license text.

The optional pdf.js code path inside the bundle loads its worker from a CDN only when a PDF
publication is opened; Komga Next serves PDF publications through the Divina page pipeline
instead of this reader.

Additional license and notice obligations are tracked in [THIRD_PARTY_NOTICES.md](../../../../THIRD_PARTY_NOTICES.md)
and [webui/react/licenses/](../../licenses/README.md).
