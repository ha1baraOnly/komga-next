# Frontend license provenance

Retain this directory together with the project [LICENSE](../../../LICENSE) and [THIRD_PARTY_NOTICES.md](../../../THIRD_PARTY_NOTICES.md) when distributing the React frontend or an embedded binary.
The Docker runtime preserves this directory at `/app/licenses/webui/react/licenses/` and the project license and notices at `/app/licenses/`.

## Sources

| File | Original source |
| --- | --- |
| `Readium-CSS-BSD-3-Clause.txt` | Byte-for-byte copy of the Readium CSS license imported at Komga commit `4fbcb1aa8a4990421f58b953c7aec3ba68b4de6f`; the CSS is copied into `src/assets/readium/` |
| `R2D2BC-Apache-2.0.txt` | Byte-for-byte LICENSE from the vendored `@d-i-t-a/reader` 2.4.0 fork at commit `3ebc8cddc83f1249d12135717f87b0ab1e9a9888` |
| `R2D2BC-NOTICE.txt` | [Pinned reader NOTICE](https://raw.githubusercontent.com/gotson/R2D2BC/3ebc8cddc83f1249d12135717f87b0ab1e9a9888/NOTICE); it is omitted by the npm package's `files: ["dist"]` selection |
| `R2D2BC-bundled-NOTICES.txt` | Original bundled-license footer from the prepared `dist/esm/index.js`, excluding only the source-map directive |
| `Materialize-MIT.txt` | [Materialize 1.0.0 LICENSE](https://raw.githubusercontent.com/Dogfalo/materialize/1.0.0/LICENSE), matching the attribution retained in the reader NOTICE |
| `OpenDyslexic-OFL.txt` | [Pinned reader OFL](https://raw.githubusercontent.com/gotson/R2D2BC/3ebc8cddc83f1249d12135717f87b0ab1e9a9888/viewer/fonts/opendyslexic/OFL.txt); preserved for the original NOTICE, while those example font files are absent from this package |
| `Plus-Jakarta-Sans-OFL-1.1.txt` | `LICENSE` from the installed `@fontsource-variable/plus-jakarta-sans` 5.3.0 package (SIL Open Font License 1.1) |
| `shadcn-ui-MIT.txt` | [shadcn/ui LICENSE.md](https://github.com/shadcn-ui/ui/blob/main/LICENSE.md) (MIT); covers template-derived UI primitives in `src/components/ui/` (configured via `components.json` `new-york` / Tailwind v4 style, corresponding to `apps/v4/registry/new-york-v4/ui/` upstream) |
| `npm-runtime-NOTICES.txt` | Consolidated license documents from the installed React production dependency graph |
| `npm-runtime-packages.json` | Exact package names, versions, declared licenses, license-file names and hashes, and the `package-lock.json` digest |
| `MIT.txt`, `ISC.txt`, `CC0-1.0.txt` | Complete shared terms for packages whose published archive supplies license metadata rather than a standalone document |

## Fresh graph and maintenance

The report covers the non-development package-lock entries of a fresh Node 24.22.2 / npm 12.2.1 `npm ci` install in `webui/react/`; this can include packages not present in the final bundle.
Regenerate it after changing `package-lock.json` or redistributed assets:

```bash
node scripts/quality/collect_react_licenses.mjs
```

The script reads the installed tree and `package-lock.json` only; it does not download anything.
Review the reader bundle, Readium CSS, and font notices separately when the vendored reader or font package changes.
