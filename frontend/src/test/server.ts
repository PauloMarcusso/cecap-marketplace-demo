import { setupServer } from 'msw/node'
// Cada teste registra seus handlers com server.use(...)
export const server = setupServer()
