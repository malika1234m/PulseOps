import { Activity, ArrowRight, CircleCheck, Clock3, Globe, Plus, Radio, Siren } from 'lucide-react'
import { lazy, Suspense } from 'react'
import { Link } from 'react-router-dom'
import { type Check, type Overview as OverviewData, type Point, useData } from './api'
import { useWorkspace } from './session'
import { Badge, date, Empty, ErrorState, Heading, Loading, number } from './ui'

const ChartPlot = lazy(() => import('./Chart'))

export function Chart({ points, uptime = false }: { points: Point[]; uptime?: boolean }) {
  return (
    <Suspense
      fallback={
        <div className="chart-empty" role="status">
          Loading chart…
        </div>
      }
    >
      <ChartPlot points={points} uptime={uptime} />
    </Suspense>
  )
}

export function Checks({ checks }: { checks: Check[] }) {
  if (checks.length === 0)
    return (
      <Empty title="No checks yet">Results appear automatically after the first scheduled check.</Empty>
    )
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            {checks.some((c) => c.name) && <th>Monitor</th>}
            <th>Result</th>
            <th>HTTP</th>
            <th>Response</th>
            <th>Checked at</th>
          </tr>
        </thead>
        <tbody>
          {checks.map((check) => (
            <tr key={check.id} title={check.error}>
              {check.name && <td className="emphasis">{check.name}</td>}
              <td>
                <span className={check.success ? 'positive' : 'negative'}>
                  {check.success ? 'Passed' : 'Failed'}
                </span>
                {check.error && <small>{check.error}</small>}
              </td>
              <td className="mono">{check.status_code || '—'}</td>
              <td className="mono">{check.latency_ms} ms</td>
              <td>{date(check.checked_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export default function Overview() {
  const { version } = useWorkspace()
  const query = useData<OverviewData>('/overview', version)
  const d = query.data
  const stats = d
    ? [
        {
          title: 'Total monitors',
          value: d.total,
          icon: Globe,
          tone: 'neutral',
          caption: 'Across your workspace',
        },
        {
          title: 'Operational',
          value: d.up,
          icon: CircleCheck,
          tone: 'positive',
          caption: 'Responding as expected',
        },
        {
          title: 'Down services',
          value: d.down,
          icon: Siren,
          tone: 'negative',
          caption: 'Above failure threshold',
        },
        {
          title: 'Avg. response',
          value: number(d.latency_ms, ' ms'),
          icon: Clock3,
          tone: 'amber',
          caption: 'Successful checks · 24h',
        },
        {
          title: 'Overall uptime',
          value: number(d.uptime, '%'),
          icon: Activity,
          tone: 'positive',
          caption: 'All checks · 24h',
        },
      ]
    : []
  return (
    <>
      <Heading
        title="Overview"
        subtitle="Track availability, performance, and incidents across your services."
      >
        <Link className="button primary" to="/app/monitors?add=1">
          <Plus size={17} /> Add monitor
        </Link>
      </Heading>
      {query.error ? (
        <ErrorState error={query.error} retry={query.retry} />
      ) : !d ? (
        <Loading />
      ) : (
        <>
          <div className="stats-grid">
            {stats.map(({ title, value, icon: Icon, tone, caption }) => (
              <article className="card stat" key={title}>
                <div>
                  <span>{title}</span>
                  <Icon size={16} className={tone} />
                </div>
                <strong>{value}</strong>
                <small>{caption}</small>
              </article>
            ))}
          </div>
          <div className="two-column">
            <article className="card">
              <div className="card-heading">
                <div>
                  <h2>Response time</h2>
                  <p>Hourly average for successful checks</p>
                </div>
                <span className="tag">Last 24h</span>
              </div>
              <Chart points={d.series} />
            </article>
            <article className="card">
              <div className="card-heading">
                <div>
                  <h2>Uptime history</h2>
                  <p>Share of checks that passed</p>
                </div>
                <span className="tag">Last 24h</span>
              </div>
              <Chart points={d.series} uptime />
            </article>
          </div>
          <div className="activity-grid">
            <article className="card">
              <div className="card-heading">
                <div>
                  <h2>Recent activity</h2>
                  <p>Latest monitoring results</p>
                </div>
                <Link to="/app/monitors" className="text-link">
                  Monitors <ArrowRight size={15} />
                </Link>
              </div>
              <Checks checks={d.recent} />
            </article>
            <div className="overview-side">
              <article className="card">
                <div className="card-heading">
                  <div>
                    <h2>Active incidents</h2>
                    <p>Incidents awaiting recovery</p>
                  </div>
                  <Radio size={17} className={d.active_incidents ? 'negative' : 'positive'} />
                </div>
                <div className="incident-summary">
                  <strong>{d.active_incidents}</strong>
                  <Link to="/app/incidents" className="text-link">
                    View incidents <ArrowRight size={15} />
                  </Link>
                </div>
              </article>
              <article className="card">
                <div className="card-heading">
                  <div>
                    <h2>Service health</h2>
                    <p>Recently checked monitors</p>
                  </div>
                </div>
                {d.services.length ? (
                  <ul className="service-list">
                    {d.services.map((service) => (
                      <li key={service.id}>
                        <Link to={`/app/monitors/${service.id}`}>{service.name}</Link>
                        <Badge state={service.paused ? 'paused' : service.state} />
                      </li>
                    ))}
                  </ul>
                ) : (
                  <div className="card-body muted">No monitors yet.</div>
                )}
              </article>
            </div>
          </div>
        </>
      )}
    </>
  )
}
