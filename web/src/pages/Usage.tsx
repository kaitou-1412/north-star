import { useState } from 'react'
import { api, type WindowStat } from '../api'
import { Problem, Ring, useData } from '../ui'

export default function Usage() {
  const { data: u, error, refresh } = useData(api.usage)
  const [loading, setLoading] = useState(false)
  const reload = async () => {
    setLoading(true)
    await refresh()
    setLoading(false)
  }
  if (!u) return <div className="page"><Problem error={error} />{!error && <p className="meta">Reading your Claude Code logs…</p>}</div>

  return (
    <div className="page">
      <header className="header-row">
        <div className="stack" style={{ gap: 6 }}>
          <h1 className="title">Claude usage</h1>
          <p className="lede" style={{ margin: 0 }}>Pro plan · {u.updated}</p>
        </div>
        <button className="pill secondary" onClick={reload} disabled={loading}>{loading ? 'Refreshing…' : 'Refresh'}</button>
      </header>
      <Problem error={error} />

      <section aria-labelledby="sum-h" className="card stand">
        <div className="stack" style={{ gap: 8 }}>
          <h2 id="sum-h" className="next-label">Where you stand</h2>
          <p className="stand-head">{u.headline}</p>
          {u.detail && <p style={{ margin: 0, fontSize: 15, lineHeight: 1.55, color: 'var(--ink-2)' }}>{u.detail}</p>}
        </div>
        {u.has_limits && (
          <div className="stack" style={{ gap: 10 }}>
            <span className="meta" style={{ fontWeight: 600 }}>Left in this session, roughly</span>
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
          <LimitCard w={u.session} />
          <LimitCard w={u.week} />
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

      <section aria-labelledby="src-h" className="stack">
        <div className="section-head">
          <h2 id="src-h" className="section">Where it goes this week</h2>
          <span className="meta">{u.send_avg}</span>
        </div>
        <div className="card" style={{ overflowX: 'auto' }}>
          <table className="t" style={{ minWidth: 560 }}>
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

function LimitCard({ w }: { w: WindowStat }) {
  return (
    <div className="card limit">
      <div className="limit-top">
        <div className="ring-wrap" role="img" aria-label={w.percent === null ? 'No data yet' : `${w.percent}% used`}>
          <Ring pct={(w.percent ?? 0) / 100} size={88} stroke={10} />
          <div className="ring-label"><strong style={{ fontSize: 22 }}>{w.percent === null ? 'No data' : `${w.percent}%`}</strong></div>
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
