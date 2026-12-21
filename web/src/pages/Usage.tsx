import { useState } from 'react'
import { api, type WindowStat } from '../api'
import { Ring, SectionError, Skeleton, useData } from '../ui'
import UsageHistory from './UsageHistory'

export default function Usage() {
  const { data: u, error, refresh, slow } = useData(api.usage)
  const [loading, setLoading] = useState(false)
  const [checked, setChecked] = useState(false)
  const reload = async () => {
    setLoading(true)
    await refresh()
    setLoading(false)
    setChecked(true)
  }
  if (!u) {
    if (error) return <div className="page"><SectionError what="your Claude usage" error={error} retry={refresh} /></div>
    return <div className="page">{slow && <Skeleton blocks={2} />}</div>
  }
  const stale = u.pill.stale
  const updated = stale ? (checked ? `Checked again: still ${u.pill.age_text} old` : u.updated) : u.updated

  return (
    <div className="page">
      <header className="header-row">
        <div className="stack" style={{ gap: 6 }}>
          <h1 className="title">Claude usage</h1>
          <p className="lede" style={{ margin: 0 }}>Pro plan · <span className={stale ? 'warn-text' : undefined}>{updated}</span></p>
        </div>
        <button className="pill secondary" onClick={reload} disabled={loading}>{loading ? 'Refreshing…' : 'Refresh'}</button>
      </header>
      {stale && (
        <div className="banner" role="status">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="var(--warn)" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></svg>
          <div className="banner-body">
            <p className="title2">These numbers are {u.pill.age_text} old</p>
            <p>They update whenever Claude Code runs, through its status line. Anything you’ve used since isn’t counted, so you may have less left than this shows. Refresh only re-reads the last snapshot.</p>
          </div>
        </div>
      )}

      <section aria-labelledby="sum-h" className="card stand">
        <div className="stack" style={{ gap: 8 }}>
          <h2 id="sum-h" className="small-label">Where you stand</h2>
          <p className="stand-head">{u.headline}</p>
          {u.detail && <p style={{ margin: 0, fontSize: 15, lineHeight: 1.55, color: 'var(--ink-2)' }}>{u.detail}</p>}
        </div>
        {u.has_limits && (
          <div className="stack" style={{ gap: 10 }}>
            <span className="meta" style={{ fontWeight: 600 }}>{u.left_label}</span>
            <div className="caps">
              {u.capacity.map((c) => (
                <div key={c.unit} className="cap">
                  <strong>{c.value || <span style={{ fontSize: 17 }}>No estimate</span>}{c.value && <span> {c.unit}</span>}</strong>
                  <span>{c.what}</span>
                </div>
              ))}
            </div>
          </div>
        )}
      </section>

      <section aria-labelledby="lim-h" className="stack">
        <h2 id="lim-h" className="section" style={{ padding: '0 4px' }}>Limits</h2>
        <div className="limits">
          <LimitCard w={u.session} stale={stale} />
          <LimitCard w={u.week} stale={stale} />
          <div className="card limit">
            <div className="limit-top" style={{ flexDirection: 'column', alignItems: 'flex-start', justifyContent: 'center', gap: 4 }}>
              <h3>This month</h3>
              <span>Pro has no monthly limit, so this is a trend, not a cap.</span>
            </div>
            <div className="limit-tokens">
              <span>Tokens used</span>
              <strong>{u.month.tokens}</strong>
              <span>{u.month.tokens_note}</span>
            </div>
          </div>
        </div>
      </section>

      <UsageHistory />

      <section aria-labelledby="src-h" className="stack">
        <div className="section-head">
          <h2 id="src-h" className="section">Where it goes this week</h2>
          <span className="meta">{u.send_avg}</span>
        </div>
        <div className="card" style={{ overflowX: 'auto' }}>
          <table className="t">
            <thead>
              <tr>
                <th scope="col" style={{ width: '36%' }}>Where</th>
                <th scope="col" style={{ width: '18%' }}>Tokens</th>
                <th scope="col" style={{ width: '46%' }}>Share</th>
              </tr>
            </thead>
            <tbody>
              {u.sources.map((s) => (
                <tr key={s.name}>
                  <th scope="row" style={{ fontWeight: 500 }}>{s.name}</th>
                  <td>{s.tokens}</td>
                  <td>
                    <div className="share">
                      <div className="bar"><div style={{ width: `${s.share}%` }} /></div>
                      <span>{s.share_label}</span>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <p className="footnote">
        Percentages and reset times come from Claude Code's own limit data and update whenever Claude Code runs. Token counts are
        added up from Claude Code's logs on this Mac. Anthropic doesn't publish a token total for Pro, so tokens are shown as used,
        not out of a total. Estimates use your own average cost per send, per coding hour and per chat message. Nothing leaves your Mac.
      </p>
    </div>
  )
}

function LimitCard({ w, stale }: { w: WindowStat; stale: boolean }) {
  const p = w.percent ?? 0
  const color = p >= 95 ? 'var(--bad)' : p >= 80 ? 'var(--warn)' : 'var(--accent)'
  const ink = p >= 95 ? 'var(--bad)' : p >= 80 ? 'var(--warn-text)' : undefined
  return (
    <div className="card limit">
      <div className={'limit-top' + (stale ? ' stale' : '')}>
        <div className="ring-wrap" role="img" aria-label={w.percent === null ? 'No data yet' : `${w.percent}% used`}>
          <Ring pct={p / 100} size={88} stroke={10} color={color} />
          <div className="ring-label"><strong style={{ fontSize: 22, color: ink }}>{w.percent === null ? 'No data' : `${w.percent}%`}</strong></div>
        </div>
        <div className="stack" style={{ gap: 4, minWidth: 0 }}>
          <h3>{w.title}</h3>
          <span>{w.reset_label}</span>
        </div>
      </div>
      <div className="limit-tokens">
        <span>Tokens used</span>
        <strong>{w.tokens}</strong>
        <span>{w.tokens_note}</span>
      </div>
    </div>
  )
}
