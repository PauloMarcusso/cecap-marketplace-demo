import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { server } from './server'
import { useAuthStore } from '../store/authStore'
import { useToastStore } from '../store/toastStore'

// jsdom não implementa object URLs
URL.createObjectURL = vi.fn(() => 'blob:preview')
URL.revokeObjectURL = vi.fn()

beforeAll(() => server.listen({ onUnhandledFrame: 'error' }))
afterEach(() => {
  server.resetHandlers()
  cleanup()
  localStorage.clear()
  useAuthStore.setState({ user: null, tokens: null, sessionNotice: null })
  useToastStore.setState({ toasts: [] })
})
afterAll(() => server.close())
