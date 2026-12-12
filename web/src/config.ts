/**
 * News rules are shipped (level 8): the News preset and the "News" tree chip are
 * shown by default. Set `VITE_ENABLE_NEWS_RULES=false` at build time to hide them.
 */
export const ENABLE_NEWS_RULES =
  import.meta.env.VITE_ENABLE_NEWS_RULES !== 'false'

export const USER_ID_STORAGE_KEY = 'alert-engine.user_id'
