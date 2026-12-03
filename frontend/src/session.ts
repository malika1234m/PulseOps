import { createContext, useContext } from 'react'
import type { User } from './api'

export const Workspace = createContext<{
  user: User
  version: number
  refresh: (message?: string) => void
}>({
  user: { id: 0, email: '', created_at: '' },
  version: 0,
  refresh: () => {},
})
export function useWorkspace() {
  return useContext(Workspace)
}
