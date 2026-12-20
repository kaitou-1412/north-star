import { icons } from '../ui'

const content = {
  health: {
    title: 'Health', tint: 'var(--health-tint)', color: 'var(--health)',
    body: 'Once the career habit sticks, sleep, movement and energy get tracked here, with one health action in Next up each day.',
    rows: ['Sleep hours and bedtime', 'Workouts and daily steps', 'Weight, weekly', 'Morning energy check-in, 1 to 5'],
  },
  finances: {
    title: 'Finances', tint: 'var(--good-tint)', color: 'var(--good)',
    body: 'The next offer changes the numbers anyway. After that, savings, investments and money goals get a calm monthly check-in here.',
    rows: ['Net worth, monthly snapshot', 'Savings rate and monthly spend', 'SIPs and investments', 'Goals: emergency fund and CTC target'],
  },
} as const

export default function Soon({ area }: { area: keyof typeof content }) {
  const c = content[area]
  return (
    <div className="soon-wrap">
      <div className="soon-box">
        <div className="soon-hero">
          <span className="soon-icon" style={{ background: c.tint, color: c.color }}>
            <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={icons[area]} /></svg>
          </span>
          <div className="stack" style={{ gap: 6 }}>
            <h1>{c.title}</h1>
            <p className="sub">Unlocks after 3 weeks of using Career daily</p>
          </div>
          <p>{c.body}</p>
        </div>
        <section aria-labelledby={`${area}-plan`} className="stack">
          <h2 id={`${area}-plan`} className="section" style={{ padding: '0 4px' }}>What it will track</h2>
          <div className="card padded">
            {c.rows.map((r) => <div key={r} className="soon-row">{r}</div>)}
          </div>
        </section>
      </div>
    </div>
  )
}

