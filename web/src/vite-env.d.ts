/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_ENABLE_NEWS_RULES?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}