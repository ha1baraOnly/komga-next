/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_KOMGA_API_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

interface Window {
  resourceBaseUrl?: string
}
