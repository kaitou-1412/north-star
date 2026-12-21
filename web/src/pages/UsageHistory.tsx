import { useEffect, useRef, useState } from 'react'
import { api, type HistoryPoint } from '../api'
import { SectionError, useData } from '../ui'

type View = 'day' | 'week' | 'month'
const VIEWS: [View, string][] = [['day', 'Day'], ['week', 'Week'], ['month', 'Month']]

// Token counts, the same way the server writes them: 0, 45K, 2.1M, 17.9M, 271M, 1.2B.
export function fmtTokens(n: number): string {
  const f = (v: number, u: string) => (v >= 99.95 ? String(Math.round(v)) : String(Math.round(v * 10) / 10)) + u
  if (n >= 1e9) return f(n / 1e9, 'B')
  if (n >= 1e6) return f(n / 1e6, 'M')
  if (n >= 1e3) return Math.round(n / 1e3) + 'K'
  return String(Math.round(n))
}

// A round axis top and step, with at most four steps.
function niceScale(max: number): { top: number; step: number } {
  if (max <= 0) return { top: 1, step: 1 }
  const mag = Math.pow(10, Math.floor(Math.log10(max)))
  for (const m of [0.1, 0.2, 0.25, 0.5, 1, 2, 2.5, 5, 10]) {
    const step = m * mag
    if (max / step <= 4) return { top: Math.ceil(max / step) * step, step }
  }
  return { top: max, step: max }
}

// Which points get an axis label: the latest always, then every k back.
function tickEvery(view: View): number { return view === 'day' ? 7 : view === 'week' ? 3 : 1 }

export default function UsageHistory() {
  const [view, setView] = useState<View>('day')
  const [hover, setHover] = useState<number | null>(null)
  const [table, setTable] = useState(false)
  const { data: h, error, refresh } = useData(() => api.usageHistory(view))
  const first = useRef(true)
  useEffect(() => {
    if (first.current) { first.current = false; return }
    setHover(null)
    refresh()
  }, [view, refresh])

  const pts: HistoryPoint[] = h?.view === view ? h.points ?? [] : []
  const n = pts.length
  const H = 240
  const { top, step } = niceScale(Math.max(1, ...pts.map((p) => p.total), h?.avg_value ?? 0))
  const xPct = (i: number) => (n <= 1 ? 50 : (i / (n - 1)) * 100)
  const yPx = (v: number) => H - (v / top) * (H - 8)
  const line = pts.map((p, i) => `${i ? 'L' : 'M'}${(xPct(i) * 10).toFixed(1)} ${yPx(p.total).toFixed(1)}`).join(' ')
  const ticks: number[] = []
  for (let t = 0; t <= top + step / 1000; t += step) ticks.push(t)
  const hv = hover != null && hover < n ? hover : null
  const last = n - 1
  const endFromAbove = n > 1 && pts[last - 1].total > pts[last].total
  const tipText = (p: HistoryPoint) => `${p.label}: ${fmtTokens(p.total)} tokens, ${fmtTokens(p.lean)} excluding cache reads`
  const every = tickEvery(view)

  const pick = (clientX: number, el: HTMLElement) => {
    if (n === 0) return
    const r = el.getBoundingClientRect()
    setHover(Math.max(0, Math.min(last, Math.round(((clientX - r.left) / r.width) * last))))
  }
  const onKey = (e: React.KeyboardEvent) => {
    if (n === 0) return
    const cur = hv ?? last
    if (e.key === 'ArrowLeft') { e.preventDefault(); setHover(Math.max(0, cur - 1)) }
    else if (e.key === 'ArrowRight') { e.preventDefault(); setHover(Math.min(last, cur + 1)) }
    else if (e.key === 'Home') { e.preventDefault(); setHover(0) }
    else if (e.key === 'End') { e.preventDefault(); setHover(last) }
    else if (e.key === 'Escape') setHover(null)
  }

  return (
    <section aria-labelledby="hist-h" className="stack">
      <div className="section-head">
        <h2 id="hist-h" className="section">History</h2>
        <div className="segmented" role="group" aria-label="Show each point as">
          {VIEWS.map(([v, label]) => (
            <button key={v} type="button" aria-pressed={view === v} onClick={() => setView(v)} style={{ minWidth: 76 }}>{label}</button>
          ))}
        </div>
      </div>
      {error && !h ? <SectionError what="your usage history" error={error} retry={refresh} /> : (
        <div className="card hist">
          <div className="hist-head">
            <div className="stack" style={{ gap: 2 }}>
              <span className="meta">{h?.range ?? ' '}</span>
              <span className="hist-total">{h?.total || '0'} <span>tokens</span></span>
            </div>
            <div className="hist-stats">
              <div className="stack" style={{ gap: 2 }}>
                <span className="meta hist-key"><svg width="16" height="2" aria-hidden="true"><path d="M0 1 H16" stroke="var(--muted)" strokeWidth="1.5" strokeDasharray="4 3" /></svg>{h?.avg_label ?? 'Average'}</span>
                <strong>{h?.avg || 'Not enough yet'}</strong>
              </div>
              <div className="stack" style={{ gap: 2 }}>
                <span className="meta">Busiest</span>
                <strong>{h?.peak || 'Not enough yet'}</strong>
              </div>
            </div>
          </div>

          {n === 0 ? (
            <p className="meta" style={{ margin: 0, padding: '48px 0', textAlign: 'center' }}>{h ? 'No Claude Code activity recorded yet.' : 'Loading…'}</p>
          ) : (
            <div className="hist-chart">
              <div className="hist-y" aria-hidden="true">
                {ticks.map((t) => <span key={t} style={{ top: `${(yPx(t) / H) * 100}%` }}>{t === 0 ? '0' : fmtTokens(t)}</span>)}
              </div>
              <div className="hist-main">
                <div
                  className="hist-plot" tabIndex={0} role="img"
                  aria-label={`Line chart of Claude tokens per ${h!.unit.toLowerCase()}, ${h!.range.toLowerCase()}: ${h!.total} in all${h!.avg ? `, ${h!.avg} on average, busiest ${h!.peak}` : ''}. Use the left and right arrow keys to read each point.`}
                  onPointerMove={(e) => pick(e.clientX, e.currentTarget)}
                  onPointerDown={(e) => pick(e.clientX, e.currentTarget)}
                  onPointerLeave={() => setHover(null)}
                  onKeyDown={onKey} onBlur={() => setHover(null)}
                >
                  <svg width="100%" height={H} viewBox={`0 0 1000 ${H}`} preserveAspectRatio="none" aria-hidden="true">
                    <path d={ticks.map((t) => `M0 ${yPx(t).toFixed(1)} H1000`).join(' ')} fill="none" stroke="var(--hairline)" strokeWidth="1" vectorEffect="non-scaling-stroke" />
                    {n > 1 && <path d={`${line} L1000 ${H} L0 ${H} Z`} className="hist-area" />}
                    {h!.avg_value > 0 && <path d={`M0 ${yPx(h!.avg_value).toFixed(1)} H1000`} fill="none" stroke="var(--muted)" strokeWidth="1.5" strokeDasharray="6 4" vectorEffect="non-scaling-stroke" />}
                    <path d={line} fill="none" stroke="var(--accent)" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" vectorEffect="non-scaling-stroke" />
                    {hv != null && <path d={`M${(xPct(hv) * 10).toFixed(1)} 0 V${H}`} stroke="var(--muted)" strokeWidth="1" vectorEffect="non-scaling-stroke" />}
                  </svg>
                  <span className="hist-dot" style={{ left: `${xPct(last)}%`, top: yPx(pts[last].total) }} />
                  {hv == null && (
                    <span className="hist-end" style={{ left: `${xPct(last)}%`, top: yPx(pts[last].total), transform: endFromAbove ? 'translate(calc(-100% - 10px), -50%)' : 'translate(-100%, -170%)' }}>
                      {fmtTokens(pts[last].total)} so far
                    </span>
                  )}
                  {hv != null && (
                    <>
                      <span className="hist-dot" style={{ left: `${xPct(hv)}%`, top: yPx(pts[hv].total) }} />
                      <div className="hist-tip" style={{
                        left: `${xPct(hv)}%`, top: yPx(pts[hv].total) < H * 0.45 ? H - 84 : 4,
                        transform: hv < n * 0.2 ? 'translateX(8px)' : hv > n * 0.8 ? 'translateX(calc(-100% - 8px))' : 'translateX(-50%)',
                      }}>
                        <span className="meta">{pts[hv].label}</span>
                        <strong><i aria-hidden="true" />{fmtTokens(pts[hv].total)} tokens</strong>
                        <span className="meta">{fmtTokens(pts[hv].lean)} excluding cache reads</span>
                      </div>
                    </>
                  )}
                </div>
                <div className="hist-x" aria-hidden="true">
                  {pts.map((p, i) => (last - i) % every === 0 && (
                    <span key={i} className={((last - i) / every) % 2 === 1 ? 'minor' : undefined}
                      style={{ left: `${xPct(i)}%`, transform: n > 1 && i === 0 ? 'none' : i === last && n > 1 ? 'translateX(-100%)' : 'translateX(-50%)' }}>{p.tick}</span>
                  ))}
                </div>
              </div>
              <p className="sr-only" aria-live="polite">{hv != null ? tipText(pts[hv]) : ''}</p>
            </div>
          )}

          <div className="hist-foot">
            <span className="meta">
              Each point is one {h?.unit.toLowerCase() ?? 'day'}; the last is still running. Includes cache reads, like the cards above.
              {h?.since ? ` Recorded since ${h.since}.` : ''}
            </span>
            {n > 0 && <button type="button" className="link-btn" aria-expanded={table} onClick={() => setTable(!table)}>{table ? 'Hide table' : 'Show as a table'}</button>}
          </div>
          {table && n > 0 && (
            <div className="hist-table">
              <table className="t">
                <thead><tr><th scope="col">{h!.unit}</th><th scope="col">Tokens</th><th scope="col">Excluding cache reads</th></tr></thead>
                <tbody>
                  {[...pts].reverse().map((p) => (
                    <tr key={p.label}><th scope="row" style={{ fontWeight: 500 }}>{p.label}</th><td>{fmtTokens(p.total)}</td><td>{fmtTokens(p.lean)}</td></tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </section>
  )
}
