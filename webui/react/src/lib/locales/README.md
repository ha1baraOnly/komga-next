# Locale sources

- `migrated/en.json` and `migrated/zh-Hans.json` hold the base translation catalog imported from upstream Komga; edit them directly when updating translations.
- `core.ts` defines React-specific keys (`auth`, `claim`, `startup`, `notfound`, `dashboard`, plus additions to `common`). Core keys override `migrated/*` when both define the same path.
- `resources.ts` merges the sources and normalizes legacy placeholders through the pure helpers in `messages.ts`.
  - Production builds precompute this module in Vite to avoid recursive runtime normalization on startup.
  - Dev server, Vitest, and `vite build --watch` import the sources directly so edits take effect immediately.
  - Editing locale files restarts the Vite dev server because the Vite config also reads these sources.
  - Both English and Simplified Chinese are bundled immediately, with English as fallback.
