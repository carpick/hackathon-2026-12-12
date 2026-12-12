/** News rule UI is hidden until the news ingestion endpoint is confirmed (#8). */
export const ENABLE_NEWS_RULES =
  import.meta.env.VITE_ENABLE_NEWS_RULES === 'true'

export const USER_ID_STORAGE_KEY = 'alert-engine.user_id'