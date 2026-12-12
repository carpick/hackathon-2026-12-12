import 'fake-indexeddb/auto'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { USER_ID_STORAGE_KEY } from '../config.ts'
import {
  DEFAULT_USER_ID,
  USER_REGISTRY_FALLBACK_KEY,
  __resetUserRegistryDbForTests,
  __resetUserRegistryForTests,
  getActiveUserId,
  initializeActiveUser,
  listUsers,
  readUserIdFromUrl,
  removeUser,
  touchUser,
  validateUserId,
} from './userRegistry.ts'

describe('validateUserId', () => {
  it('accepts trimmed safe ids', () => {
    expect(validateUserId('  trader-2  ')).toEqual({ ok: true, id: 'trader-2' })
  })

  it('rejects empty, unsafe, and long ids', () => {
    expect(validateUserId('   ').ok).toBe(false)
    expect(validateUserId('bad/id').ok).toBe(false)
    expect(validateUserId('a?b').ok).toBe(false)
    expect(validateUserId('a#b').ok).toBe(false)
    expect(validateUserId('has space').ok).toBe(false)
    expect(validateUserId('x'.repeat(65)).ok).toBe(false)
  })
})

describe('userRegistry indexedDB', () => {
  beforeEach(async () => {
    localStorage.clear()
    await __resetUserRegistryDbForTests()
  })

  afterEach(() => {
    __resetUserRegistryForTests()
  })

  it('touchUser upserts and orders listUsers by lastUsedAt desc', async () => {
    await touchUser('alpha')
    await new Promise((r) => setTimeout(r, 5))
    await touchUser('beta')
    await new Promise((r) => setTimeout(r, 5))
    await touchUser('alpha')

    const users = await listUsers()
    expect(users.map((u) => u.id)).toEqual(['alpha', 'beta'])
    expect(await getActiveUserId()).toBe('alpha')
  })

  it('migrates legacy localStorage active user', async () => {
    localStorage.setItem(USER_ID_STORAGE_KEY, 'legacy-user')
    const id = await initializeActiveUser()
    expect(id).toBe('legacy-user')
    const users = await listUsers()
    expect(users.some((u) => u.id === 'legacy-user')).toBe(true)
  })

  it('removeUser drops history and falls back when removing active', async () => {
    await touchUser('first')
    await touchUser('second')
    const next = await removeUser('second')
    expect(next).toBe('first')
    expect((await listUsers()).map((u) => u.id)).toEqual(['first'])
  })

  it('removeUser last profile falls back to default', async () => {
    await touchUser('only-one')
    const next = await removeUser('only-one')
    expect(next).toBe(DEFAULT_USER_ID)
    expect(await getActiveUserId()).toBe(DEFAULT_USER_ID)
  })
})

describe('userRegistry localStorage fallback', () => {
  const originalIndexedDB = globalThis.indexedDB

  beforeEach(() => {
    __resetUserRegistryForTests()
    localStorage.clear()
    // @ts-expect-error test override
    delete globalThis.indexedDB
  })

  afterEach(() => {
    __resetUserRegistryForTests()
    globalThis.indexedDB = originalIndexedDB
  })

  it('persists users and active id without IndexedDB', async () => {
    await touchUser('fallback-a')
    await touchUser('fallback-b')
    expect(localStorage.getItem(USER_ID_STORAGE_KEY)).toBe('fallback-b')
    const raw = localStorage.getItem(USER_REGISTRY_FALLBACK_KEY)
    expect(raw).toBeTruthy()
    const users = await listUsers()
    expect(users.map((u) => u.id)).toContain('fallback-a')
    expect(users.map((u) => u.id)).toContain('fallback-b')
  })

  it('removeUser uses next recent or default in fallback mode', async () => {
    await touchUser('older')
    await touchUser('newer')
    const next = await removeUser('newer')
    expect(next).toBe('older')
    await removeUser('older')
    expect(await getActiveUserId()).toBe(DEFAULT_USER_ID)
  })
})

describe('readUserIdFromUrl', () => {
  const originalLocation = window.location

  afterEach(() => {
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: originalLocation,
    })
  })

  it('reads ?user= when valid', () => {
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: new URL('https://example.com/app?user=url-user'),
    })
    expect(readUserIdFromUrl()).toBe('url-user')
  })

  it('ignores invalid query values', () => {
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: new URL('https://example.com/app?user=bad%20space'),
    })
    expect(readUserIdFromUrl()).toBeNull()
  })
})