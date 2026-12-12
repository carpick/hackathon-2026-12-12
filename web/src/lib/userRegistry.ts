import { USER_ID_STORAGE_KEY } from '../config.ts'

export const DEFAULT_USER_ID = 'trader-1'

export const DB_NAME = 'alert-engine-ui'
export const DB_VERSION = 1
export const USERS_STORE = 'users'
export const META_STORE = 'meta'
export const META_ACTIVE_KEY = 'activeUserId'

/** Fallback list when IndexedDB is unavailable */
export const USER_REGISTRY_FALLBACK_KEY = 'alert-engine.user_registry'

export type UserRecord = {
  id: string
  lastUsedAt: string
  createdAt: string
}

export type UserIdValidation =
  | { ok: true; id: string }
  | { ok: false; message: string }

const MAX_USER_ID_LENGTH = 64
const UNSAFE_USER_ID = /[/?#\s]/

export function validateUserId(raw: string): UserIdValidation {
  const id = raw.trim()
  if (!id) {
    return { ok: false, message: 'User ID cannot be empty' }
  }
  if (id.length > MAX_USER_ID_LENGTH) {
    return {
      ok: false,
      message: `User ID must be at most ${MAX_USER_ID_LENGTH} characters`,
    }
  }
  if (UNSAFE_USER_ID.test(id)) {
    return {
      ok: false,
      message: 'User ID cannot contain spaces or /, ?, #',
    }
  }
  return { ok: true, id }
}

let indexedDbAvailable: boolean | null = null

async function probeIndexedDb(): Promise<boolean> {
  if (indexedDbAvailable !== null) {
    return indexedDbAvailable
  }
  if (typeof indexedDB === 'undefined') {
    indexedDbAvailable = false
    return false
  }
  try {
    const db = await openDb()
    db.close()
    indexedDbAvailable = true
    return true
  } catch {
    indexedDbAvailable = false
    return false
  }
}

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, DB_VERSION)
    request.onerror = () => reject(request.error ?? new Error('idb open failed'))
    request.onupgradeneeded = () => {
      const db = request.result
      if (!db.objectStoreNames.contains(USERS_STORE)) {
        db.createObjectStore(USERS_STORE, { keyPath: 'id' })
      }
      if (!db.objectStoreNames.contains(META_STORE)) {
        db.createObjectStore(META_STORE, { keyPath: 'key' })
      }
    }
    request.onsuccess = () => resolve(request.result)
  })
}

function runIdbRequest<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result)
    request.onerror = () =>
      reject(request.error ?? new Error('idb request failed'))
  })
}

function runIdbWrite(db: IDBDatabase, run: (stores: {
  users: IDBObjectStore
  meta: IDBObjectStore
}) => void): Promise<void> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction([USERS_STORE, META_STORE], 'readwrite')
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error ?? new Error('idb tx failed'))
    tx.onabort = () => reject(tx.error ?? new Error('idb tx aborted'))
    const users = tx.objectStore(USERS_STORE)
    const meta = tx.objectStore(META_STORE)
    run({ users, meta })
  })
}

function readRegistryFallback(): UserRecord[] {
  try {
    const raw = localStorage.getItem(USER_REGISTRY_FALLBACK_KEY)
    if (!raw) return []
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .filter(
        (item): item is UserRecord =>
          typeof item === 'object' &&
          item !== null &&
          typeof (item as UserRecord).id === 'string' &&
          typeof (item as UserRecord).lastUsedAt === 'string' &&
          typeof (item as UserRecord).createdAt === 'string',
      )
      .map((item) => ({
        id: item.id,
        lastUsedAt: item.lastUsedAt,
        createdAt: item.createdAt,
      }))
  } catch {
    return []
  }
}

function writeRegistryFallback(users: UserRecord[]): void {
  try {
    localStorage.setItem(USER_REGISTRY_FALLBACK_KEY, JSON.stringify(users))
  } catch {
    /* quota / private mode */
  }
}

function readActiveFallback(): string | null {
  try {
    const stored = localStorage.getItem(USER_ID_STORAGE_KEY)
    const trimmed = stored?.trim()
    return trimmed || null
  } catch {
    return null
  }
}

function writeActiveFallback(userId: string): void {
  try {
    localStorage.setItem(USER_ID_STORAGE_KEY, userId)
  } catch {
    /* ignore */
  }
}

function sortUsers(users: UserRecord[]): UserRecord[] {
  return [...users].sort((a, b) => b.lastUsedAt.localeCompare(a.lastUsedAt))
}

async function listUsersIdb(): Promise<UserRecord[]> {
  const db = await openDb()
  try {
    const tx = db.transaction(USERS_STORE, 'readonly')
    const all = await runIdbRequest(tx.objectStore(USERS_STORE).getAll())
    return sortUsers(all)
  } finally {
    db.close()
  }
}

async function getActiveUserIdIdb(): Promise<string | null> {
  const db = await openDb()
  try {
    const tx = db.transaction(META_STORE, 'readonly')
    const row = await runIdbRequest<
      { key: string; value: string } | undefined
    >(tx.objectStore(META_STORE).get(META_ACTIVE_KEY))
    const value = row?.value?.trim()
    return value || null
  } finally {
    db.close()
  }
}

async function setActiveUserIdIdb(userId: string): Promise<void> {
  const db = await openDb()
  try {
    await runIdbWrite(db, ({ meta }) => {
      meta.put({ key: META_ACTIVE_KEY, value: userId })
    })
  } finally {
    db.close()
  }
  writeActiveFallback(userId)
}

async function upsertUserIdb(record: UserRecord): Promise<void> {
  const db = await openDb()
  try {
    await runIdbWrite(db, ({ users }) => {
      users.put(record)
    })
  } finally {
    db.close()
  }
}

async function deleteUserIdb(userId: string): Promise<void> {
  const db = await openDb()
  try {
    await runIdbWrite(db, ({ users }) => {
      users.delete(userId)
    })
  } finally {
    db.close()
  }
}

function listUsersFallback(): UserRecord[] {
  return sortUsers(readRegistryFallback())
}

function touchUserFallback(userId: string): void {
  const now = new Date().toISOString()
  const users = readRegistryFallback()
  const existing = users.find((u) => u.id === userId)
  const next: UserRecord = existing
    ? { ...existing, lastUsedAt: now }
    : { id: userId, lastUsedAt: now, createdAt: now }
  const without = users.filter((u) => u.id !== userId)
  writeRegistryFallback(sortUsers([next, ...without]))
  writeActiveFallback(userId)
}

function removeUserFallback(userId: string): string {
  const users = readRegistryFallback().filter((u) => u.id !== userId)
  writeRegistryFallback(users)
  const active = readActiveFallback()
  if (active !== userId) {
    const validated = active ? validateUserId(active) : null
    if (validated?.ok) return validated.id
  }
  const sorted = sortUsers(users)
  const next = sorted[0]?.id ?? DEFAULT_USER_ID
  writeActiveFallback(next)
  return next
}

async function usingIdb(): Promise<boolean> {
  return probeIndexedDb()
}

export async function listUsers(): Promise<UserRecord[]> {
  if (await usingIdb()) {
    return listUsersIdb()
  }
  return listUsersFallback()
}

export async function getActiveUserId(): Promise<string> {
  if (await usingIdb()) {
    const fromIdb = await getActiveUserIdIdb()
    if (fromIdb) {
      const v = validateUserId(fromIdb)
      if (v.ok) return v.id
    }
    const fromLs = readActiveFallback()
    if (fromLs) {
      const v = validateUserId(fromLs)
      if (v.ok) return v.id
    }
    return DEFAULT_USER_ID
  }
  const fromLs = readActiveFallback()
  if (fromLs) {
    const v = validateUserId(fromLs)
    if (v.ok) return v.id
  }
  return DEFAULT_USER_ID
}

export async function touchUser(rawUserId: string): Promise<string> {
  const validation = validateUserId(rawUserId)
  if (!validation.ok) {
    throw new Error(validation.message)
  }
  const userId = validation.id
  const now = new Date().toISOString()

  if (await usingIdb()) {
    const users = await listUsersIdb()
    const existing = users.find((u) => u.id === userId)
    const record: UserRecord = existing
      ? { ...existing, lastUsedAt: now }
      : { id: userId, lastUsedAt: now, createdAt: now }
    await upsertUserIdb(record)
    await setActiveUserIdIdb(userId)
    return userId
  }

  touchUserFallback(userId)
  return userId
}

export async function removeUser(rawUserId: string): Promise<string> {
  const validation = validateUserId(rawUserId)
  const userId = validation.ok ? validation.id : rawUserId.trim()

  if (await usingIdb()) {
    await deleteUserIdb(userId)
    const active = await getActiveUserIdIdb()
    if (active === userId) {
      const remaining = await listUsersIdb()
      const next = remaining[0]?.id ?? DEFAULT_USER_ID
      await setActiveUserIdIdb(next)
      if (remaining.length === 0) {
        await touchUser(DEFAULT_USER_ID)
        return DEFAULT_USER_ID
      }
      return next
    }
    return (await getActiveUserId()) ?? DEFAULT_USER_ID
  }

  return removeUserFallback(userId)
}

export function readUserIdFromUrl(): string | null {
  if (typeof window === 'undefined') return null
  try {
    const params = new URLSearchParams(window.location.search)
    const fromUrl = params.get('user')?.trim()
    if (!fromUrl) return null
    const v = validateUserId(fromUrl)
    return v.ok ? v.id : null
  } catch {
    return null
  }
}

export function syncUserToUrl(userId: string): void {
  if (typeof window === 'undefined') return
  try {
    const url = new URL(window.location.href)
    url.searchParams.set('user', userId)
    window.history.replaceState(null, '', url)
  } catch {
    /* ignore */
  }
}

/** Resolve active user from URL, legacy localStorage, and registry; seed history. */
export async function initializeActiveUser(): Promise<string> {
  const fromUrl = readUserIdFromUrl()
  const legacy = readActiveFallback()
  let candidate = fromUrl ?? legacy ?? DEFAULT_USER_ID
  const validated = validateUserId(candidate)
  if (!validated.ok) {
    candidate = DEFAULT_USER_ID
  } else {
    candidate = validated.id
  }

  const id = await touchUser(candidate)
  syncUserToUrl(id)
  return id
}

/** Test-only: reset module probe state and storage keys */
export function __resetUserRegistryForTests(): void {
  indexedDbAvailable = null
  try {
    localStorage.removeItem(USER_ID_STORAGE_KEY)
    localStorage.removeItem(USER_REGISTRY_FALLBACK_KEY)
  } catch {
    /* ignore */
  }
}

export async function __resetUserRegistryDbForTests(): Promise<void> {
  __resetUserRegistryForTests()
  if (typeof indexedDB === 'undefined') return
  await Promise.race([
    new Promise<void>((resolve) => {
      const request = indexedDB.deleteDatabase(DB_NAME)
      request.onsuccess = () => resolve()
      request.onerror = () => resolve()
      request.onblocked = () => resolve()
    }),
    new Promise<void>((resolve) => setTimeout(resolve, 50)),
  ])
}