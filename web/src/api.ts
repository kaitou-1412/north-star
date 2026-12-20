// Typed client for the Go API.

export type Task = {
  id: number
  title: string
  area: string
  why: string
  est_min: number
  done: boolean
  skipped: boolean
  is_next: boolean
  est: string
}

export type Target = { key: string; label: string; goal: number; value: number }

export type Action = { type: string; summary: string }

export type InboxItem = {
  id: number
  note: string
  status: 'thinking' | 'ready' | 'applied' | 'dismissed' | 'failed' | 'undone'
  rationale: string
  proposals: Action[] | null
  applied: number[] | null
  error: string
}

export type Home = {
  date_label: string
  greeting: string
  summary: string
  next: Task | null
  done_count: number
  total: number
  planned: string
  tasks: Task[]
  targets: Target[]
  inbox: InboxItem | null
  can_plan_day: boolean
}

export type Application = {
  id: number
  company: string
  role: string
  stage: string
  last_touch: string
  next_action: string
  next_date: string
  note: string
}

export type Career = {
  goal: string
  funnel: Record<string, number>
  open: number
  needs: (Application & { due: string })[]
  groups: Record<string, Application[] | undefined>
  milestones: { id: number; label: string; value: number; total: number; note: string }[]
  routine: { when: string; what: string }[]
  targets: Target[]
}

export type WindowStat = { title: string; percent: number | null; reset_label: string; tokens: string; tokens_note: string }

export type Usage = {
  updated: string
  has_limits: boolean
  headline: string
  detail: string
  capacity: { value: string; unit: string; what: string }[]
  session: WindowStat
  week: WindowStat
  month: WindowStat
  sources: { name: string; tokens: string; share: number; share_label: string }[]
  send_avg: string
  session_pct: number | null
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch('/api' + path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error((data as { error?: string }).error || res.statusText)
  return data as T
}

export const api = {
  meta: () => call<{ app_name: string; display_name: string }>('GET', '/meta'),
  home: () => call<Home>('GET', '/home'),
  planDay: () => call<{ created: number }>('POST', '/plan-day'),
  setDone: (id: number, done: boolean) => call('POST', `/tasks/${id}/done`, { done }),
  skip: (id: number) => call('POST', `/tasks/${id}/skip`),
  career: () => call<Career>('GET', '/career'),
  addApplication: (a: Partial<Application>) => call('POST', '/applications', a),
  completeNext: (id: number) => call('POST', `/applications/${id}/complete`),
  logMetric: (key: string, value: number) => call('POST', '/metrics', { key, value }),
  send: (note: string) => call<{ id: number }>('POST', '/inbox', { note }),
  inbox: (id: number) => call<InboxItem>('GET', `/inbox/${id}`),
  apply: (id: number, picks: number[]) => call('POST', `/inbox/${id}/apply`, { picks }),
  undo: (id: number) => call('POST', `/inbox/${id}/undo`),
  dismiss: (id: number) => call('POST', `/inbox/${id}/dismiss`),
  limits: () => call<{ session_pct: number | null }>('GET', '/limits'),
  usage: () => call<Usage>('GET', '/usage'),
}
