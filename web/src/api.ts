// Typed client for the Go API. It also tracks whether the server is reachable,
// so every page can show the "North Star isn't running" banner and pause saves.

export type Task = {
  id: number
  title: string
  area: string
  why: string
  est_min: number
  done: boolean
  skipped: boolean
  skipped_at?: string
  is_next: boolean
  est: string
}

export type Target = { key: string; label: string; goal: number; value: number; days: number }
export type TargetPace = Target & { expected: number; pace: string; pace_tone: 'good' | 'warn' | 'muted'; unit: string }

export type Action = { type: string; summary: string; metric_key?: string; metric_amount?: number }

export type InboxStatus = 'thinking' | 'ready' | 'applied' | 'dismissed' | 'failed' | 'undone' | 'cancelled' | 'queued'
export type InboxItem = {
  id: number
  created_at: string
  note: string
  status: InboxStatus
  rationale: string
  proposals: Action[] | null
  applied: number[] | null
  error: string
  error_kind: '' | 'not_installed' | 'logged_out' | 'limit' | 'timeout' | 'other'
  step: number
  send_at: string
  can_undo: boolean
  changed: number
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
  targets: TargetPace[]
  inbox: InboxItem | null
  can_plan_day: boolean
  left_min: number
  free_min: number
  budget_min: number
  adjust_min: number
  stop_by: string
  fit_text: string
  over: boolean
  next_too_long: boolean
  day_name: string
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
  link: string
  closed_at: string
  close_reason: string
}

export type Milestone = {
  id: number; label: string; value: number; total: number; note: string
  kind: 'manual' | 'fixed' | 'prep'; source: string; unit: string; source_text: string; can_add: boolean
}
export type RoutineItem = { days: number; when: string; what: string }
export type Budget = { weekday: number; saturday: number; sunday: number }
export type GoalDriver = { label: string; value: number; of: number; href: string; note: string }
export type Goal = {
  key: string; area: string; title: string; detail: string; target_date: string; status: 'active' | 'soon' | 'done'; measure: 'stage' | 'proof'
  when: string; stage_index: number; proven: number; proof_due: number; learning: number; total: number
  drivers: GoalDriver[]; next: string; next_href: string; segments: string[]
}

export type Career = {
  goal: string
  funnel: Record<string, number>
  open: number
  needs: (Application & { due: string })[]
  groups: Record<string, Application[] | undefined>
  closed: Application[]
  response_line: string
  milestones: Milestone[]
  routine: RoutineItem[]
  budget: Budget
  targets: Target[]
  goals: Goal[]
}

export type Seg = { t: string; k?: '' | 'b' | 'fill' | 'i' | 'code' }
export type Block = { type: 'answer' | 'notes' | 'para' | 'list' | 'table'; paras?: Seg[][]; items?: Seg[][]; head?: string[]; rows?: Seg[][][] }
export type Content = { blocks: Block[]; follow: { q: string; blocks: Block[] }[]; resources: string[] }
export type Question = Content & { id: string; title: string; tag: string }
export type Entry = Content & {
  id: string; kind: 'q' | 'advice' | 'topic' | 'practice' | 'intro'; title: string; tag: string
  questions?: Question[]; practice?: { id: string; name: string; idea: Seg[] }[]
}
export type PrepDoc = { sections: { id: string; title: string; entries: Entry[] }[] }
export type ReviewState = { id: number; rating: 'again' | 'shaky' | 'got'; due_on: string; due: boolean }
export type Prep = {
  path: string
  error?: string
  doc: PrepDoc
  reviews: Record<string, ReviewState>
  practice: Record<string, Record<string, boolean>>
  today: string
  rateable: number
  due_count: number
  confident: number
}

export type LearningItem = {
  key: string; goal_key: string; phase: string; kind: 'course' | 'book'; title: string; authors: string; project: string; details: string
  status: 'planned' | 'learning' | 'proof' | 'done'; finished_at: string; proof_url: string; proof_kind: '' | 'project' | 'blog'
}
export type LearningState = Pick<LearningItem, 'status' | 'finished_at' | 'proof_url' | 'proof_kind'>
export type AI = { goal: (Goal & Record<string, unknown>) | null; items: LearningItem[]; next: string; segments: string[] }

export type Pill = {
  has_data: boolean; session_pct: number | null; week_pct: number | null; pct: number; week: boolean
  tone: 'ok' | 'low' | 'out'; text: string; aria: string; stale: boolean; age_text: string; session_reset: string; week_reset: string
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
  pill: Pill
  left_label: string
}

// ---------- connection ----------

type Listener = (online: boolean) => void
const listeners = new Set<Listener>()
let online = true
let probe: ReturnType<typeof setInterval> | null = null

function setOnline(v: boolean) {
  if (v === online) return
  online = v
  listeners.forEach((l) => l(v))
  if (!v && !probe) {
    probe = setInterval(async () => {
      try {
        const r = await fetch('/api/meta', { cache: 'no-store' })
        if (r.ok) {
          clearInterval(probe!)
          probe = null
          setOnline(true)
        }
      } catch { /* still down */ }
    }, 5000)
  }
}

// How to start the server again: learnt from /api/meta while it is up, so the
// offline banner can show it once the server is gone.
export type Restart = { command: string; managed: boolean }
let restart: Restart = { command: './bin/north-star serve', managed: false }

export const connection = {
  online: () => online,
  restart: () => restart,
  subscribe(l: Listener) {
    listeners.add(l)
    return () => { listeners.delete(l) }
  },
  retry: async () => {
    try {
      const r = await fetch('/api/meta', { cache: 'no-store' })
      if (r.ok) setOnline(true)
    } catch { /* still down */ }
  },
}

export class OfflineError extends Error {
  constructor() { super("North Star isn't running, so this wasn't saved.") }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    setOnline(false)
    throw new OfflineError()
  }
  setOnline(true)
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error((data as { error?: string }).error || res.statusText)
  return data as T
}

export const api = {
  meta: () => call<{ app_name: string; display_name: string; restart?: Restart }>('GET', '/meta').then((m) => {
    if (m.restart?.command) restart = m.restart
    return m
  }),
  home: () => call<Home>('GET', '/home'),
  planDay: () => call<{ created: number }>('POST', '/plan-day'),
  setDone: (id: number, done: boolean) => call('POST', `/tasks/${id}/done`, { done }),
  skip: (id: number) => call('POST', `/tasks/${id}/skip`),
  unskip: (id: number, skippedAt: string) => call('POST', `/tasks/${id}/unskip`, { skipped_at: skippedAt }),
  dayTime: (b: { adjust_min?: number; stop_by?: string }) => call('POST', '/day-time', b),
  career: () => call<Career>('GET', '/career'),
  addApplication: (a: Partial<Application>) => call<{ id: number }>('POST', '/applications', a),
  saveApplication: (a: Application) => call('PUT', `/applications/${a.id}`, a),
  deleteApplication: (id: number) => call('DELETE', `/applications/${id}`),
  closeApplication: (id: number, reason: string) => call('POST', `/applications/${id}/close`, { reason }),
  completeNext: (id: number) => call('POST', `/applications/${id}/complete`),
  addMilestone: (id: number, delta: 1 | -1) => call<Milestone>('POST', `/milestones/${id}/add`, { delta }),
  saveRoutine: (items: RoutineItem[], budget: Budget) => call('PUT', '/routine', { items, budget }),
  logMetric: (key: string, value: number) => call('POST', '/metrics', { key, value }),
  prep: () => call<Prep>('GET', '/prep'),
  review: (entry_id: string, rating: string) => call<{ id: number; due_on: string }>('POST', '/prep/reviews', { entry_id, rating }),
  unreview: (id: number) => call('DELETE', `/prep/reviews/${id}`),
  practice: (entry_id: string, item: string, done: boolean) => call('POST', '/prep/practice', { entry_id, item, done }),
  ai: () => call<AI>('GET', '/ai'),
  setLearning: (key: string, s: LearningState) => call<LearningItem>('PUT', `/learning/${encodeURIComponent(key)}`, s),
  send: (note: string) => call<{ id: number }>('POST', '/inbox', { note }),
  inbox: (id: number) => call<InboxItem>('GET', `/inbox/${id}`),
  recent: () => call<InboxItem[]>('GET', '/inbox/recent'),
  apply: (id: number, picks: number[]) => call('POST', `/inbox/${id}/apply`, { picks }),
  undo: (id: number) => call('POST', `/inbox/${id}/undo`),
  dismiss: (id: number) => call('POST', `/inbox/${id}/dismiss`),
  cancel: (id: number) => call('POST', `/inbox/${id}/cancel`),
  queue: (id: number) => call<{ send_at: string; label: string }>('POST', `/inbox/${id}/queue`),
  unqueue: (id: number) => call('POST', `/inbox/${id}/unqueue`),
  limits: () => call<Pill>('GET', '/limits'),
  usage: () => call<Usage>('GET', '/usage'),
}
