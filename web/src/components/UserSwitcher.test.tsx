import 'fake-indexeddb/auto'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  __resetUserRegistryDbForTests,
  touchUser,
} from '../lib/userRegistry.ts'
import { UserSwitcher } from './UserSwitcher.tsx'

describe('UserSwitcher', () => {
  beforeEach(async () => {
    localStorage.clear()
    await __resetUserRegistryDbForTests()
    await touchUser('trader-1')
    await touchUser('saved-other')
    await touchUser('trader-1')
  })

  afterEach(async () => {
    await __resetUserRegistryDbForTests()
  })

  async function openMenu() {
    fireEvent.click(screen.getByRole('button', { name: /Workspace trader-1/i }))
    await waitFor(() => {
      expect(screen.getByRole('button', { name: /^saved-other$/i })).toBeTruthy()
    })
  }

  it('does not switch workspace while typing until Switch is clicked', async () => {
    const onSwitch = vi.fn()
    render(<UserSwitcher userId="trader-1" onSwitch={onSwitch} />)
    await openMenu()

    const input = screen.getByLabelText(/switch or add user/i)
    fireEvent.change(input, { target: { value: 'typing-user' } })

    expect(onSwitch).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: /^Switch$/i }))

    await waitFor(() => {
      expect(onSwitch).toHaveBeenCalledWith('typing-user')
    })
  })

  it('switches on Enter in the add-user field', async () => {
    const onSwitch = vi.fn()
    render(<UserSwitcher userId="trader-1" onSwitch={onSwitch} />)
    await openMenu()

    const input = screen.getByLabelText(/switch or add user/i)
    fireEvent.change(input, { target: { value: 'enter-user' } })
    fireEvent.submit(input.closest('form')!)

    await waitFor(() => {
      expect(onSwitch).toHaveBeenCalledWith('enter-user')
    })
  })

  it('selecting a saved profile switches immediately', async () => {
    const onSwitch = vi.fn()
    render(<UserSwitcher userId="trader-1" onSwitch={onSwitch} />)
    await openMenu()

    fireEvent.click(screen.getByRole('button', { name: /^saved-other$/i }))

    await waitFor(() => {
      expect(onSwitch).toHaveBeenCalledWith('saved-other')
    })
  })

  it('keeps draft empty after clear and switches only on submit with a new id', async () => {
    const onSwitch = vi.fn()
    render(<UserSwitcher userId="trader-1" onSwitch={onSwitch} />)
    await openMenu()

    const input = screen.getByLabelText(
      /switch or add user/i,
    ) as HTMLInputElement

    fireEvent.change(input, { target: { value: 'temp-user' } })
    expect(input.value).toBe('temp-user')

    fireEvent.change(input, { target: { value: '' } })
    expect(input.value).toBe('')
    expect(onSwitch).not.toHaveBeenCalled()
    expect(
      screen.getByRole('button', { name: /Workspace trader-1/i }).textContent,
    ).toContain('trader-1')

    fireEvent.change(input, { target: { value: 'from-scratch' } })
    fireEvent.click(screen.getByRole('button', { name: /^Switch$/i }))

    await waitFor(() => {
      expect(onSwitch).toHaveBeenCalledWith('from-scratch')
    })
  })

  it('removing a user updates the saved list', async () => {
    const onSwitch = vi.fn()
    render(<UserSwitcher userId="trader-1" onSwitch={onSwitch} />)
    await openMenu()

    fireEvent.click(
      screen.getByRole('button', {
        name: /Remove saved-other from this device/i,
      }),
    )

    await waitFor(() => {
      expect(screen.queryByRole('button', { name: /^saved-other$/i })).toBeNull()
    })
    expect(onSwitch).not.toHaveBeenCalled()
  })
})