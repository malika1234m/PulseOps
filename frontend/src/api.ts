import { useEffect, useState } from 'react'

export class APIError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  let response: Response
  try {
    response = await fetch('/api' + path, {
      method,
      signal: AbortSignal.timeout(12000),
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'TimeoutError') {
      throw new APIError(
        408,
        method === 'GET'
          ? 'The request timed out. Try again.'
          : 'The request timed out. Check whether your change was saved before retrying.',
      )
    }
    throw new APIError(0, 'Could not reach PulseOps. Try again.')
  }
  if (!response.ok) {
    const payload = await response.json().catch(() => ({}))
    throw new APIError(response.status, payload.error ?? 'The service is unavailable. Try again.')
  }
  return response.status === 204 ? (undefined as T) : response.json()
}

export function useData<T>(path: string, version = 0) {
  const [result, setResult] = useState<{ path: string; data?: T; error?: Error }>({ path })
  const [refresh, setRefresh] = useState(0)
  useEffect(() => {
    // Ignore stale results while allowing proxied GETs to finish on their connection.
    let current = true
    api<T>(path)
      .then((data) => {
        if (current) setResult({ path, data })
      })
      .catch((error) => {
        if (current) setResult({ path, error })
      })
    return () => {
      current = false
    }
  }, [path, version, refresh])
  return {
    data: result.path === path ? result.data : undefined,
    error: result.path === path ? result.error : undefined,
    retry: () => setRefresh((value) => value + 1),
  }
}

export type State = 'up' | 'down' | 'pending' | 'paused'
export type User = { id: number; email: string; created_at: string }
export type MonitorInput = {
  name: string
  url: string
  method: string
  expected: number
  interval_seconds: number
  timeout_seconds: number
  threshold: number
  paused: boolean
}
export type Monitor = MonitorInput & {
  id: number
  state: State
  uptime: number | null
  latency_ms: number | null
  last_check: string | null
  next_check: string
  tls_expires: string | null
  failures: number
}
export type Check = {
  id: number
  checked_at: string
  success: boolean
  status_code: number
  latency_ms: number
  error?: string
  name?: string
}
export type Incident = {
  id: number
  monitor_id: number
  name: string
  started_at: string
  resolved_at: string | null
  reason: string
  duration_seconds: number
}
export type Detail = Monitor & { results: Check[]; incidents: Incident[] }
export type Point = { at: string; latency_ms: number | null; uptime?: number }
export type Overview = {
  total: number
  up: number
  down: number
  uptime: number | null
  latency_ms: number | null
  active_incidents: number
  services: Pick<Monitor, 'id' | 'name' | 'state' | 'paused' | 'last_check'>[]
  series: Point[]
  recent: Check[]
}
export type ChannelInput = {
  kind: 'email' | 'discord'
  destination: string
  downtime: boolean
  recovery: boolean
  ssl: boolean
}
export type Channel = ChannelInput & { id: number }
export type AlertDelivery = {
  id: number
  monitor: string
  channel: ChannelInput['kind']
  event: 'downtime' | 'recovery' | 'ssl'
  created_at: string | null
  sent_at: string | null
  attempts: number
  last_error: string
  status: 'queued' | 'retrying' | 'delivered' | 'failed'
}
export type Maintenance = { id: number; title: string; body: string; starts_at: string; ends_at: string }
export type PageInput = {
  slug: string
  title: string
  description: string
  published: boolean
  monitor_ids: number[]
}
export type StatusPage = PageInput & { id: number; maintenance: Maintenance[] }
export type PublicPage = {
  title: string
  description: string
  maintenance: Maintenance[]
  monitors: { id: number; name: string; state: State; history: { at: string; uptime: number }[] }[]
  incidents: Pick<Incident, 'id' | 'name' | 'started_at'>[]
}
