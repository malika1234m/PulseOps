import { ExternalLink, Globe, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { api, type Detail, type Monitor, type MonitorInput, useData } from './api'
import { Chart, Checks } from './Overview'
import { useWorkspace } from './session'
import { Badge, date, Empty, ErrorState, Field, Form, Heading, Loading, Modal, number } from './ui'

const defaults: MonitorInput = {
  name: '',
  url: '',
  method: 'GET',
  expected: 200,
  interval_seconds: 60,
  timeout_seconds: 10,
  threshold: 2,
  paused: false,
}

export function EditMonitor({ monitor, onClose }: { monitor?: Monitor; onClose: () => void }) {
  const { refresh } = useWorkspace()
  const initial = monitor ?? defaults
  return (
    <Modal
      title={monitor ? 'Edit monitor' : 'Add monitor'}
      description="Schedule HTTP checks for a public website or API."
      onClose={onClose}
    >
      <Form
        label={monitor ? 'Save monitor' : 'Create monitor'}
        onCancel={onClose}
        submit={async (data) => {
          const body: MonitorInput = {
            name: String(data.get('name')),
            url: String(data.get('url')),
            method: String(data.get('method')),
            expected: Number(data.get('expected')),
            interval_seconds: Number(data.get('interval_seconds')),
            timeout_seconds: Number(data.get('timeout_seconds')),
            threshold: Number(data.get('threshold')),
            paused: data.has('paused'),
          }
          await api(monitor ? `/monitors/${monitor.id}` : '/monitors', monitor ? 'PUT' : 'POST', body)
          refresh(monitor ? 'Monitor updated' : 'Monitor created')
          onClose()
        }}
      >
        <Field label="Monitor name">
          <input
            name="name"
            defaultValue={initial.name}
            placeholder="Production API"
            maxLength={100}
            required
            autoFocus
          />
        </Field>
        <Field label="Endpoint URL">
          <input
            name="url"
            type="url"
            defaultValue={initial.url}
            placeholder="https://api.example.com/health"
            maxLength={2048}
            required
          />
        </Field>
        <div className="fields-grid">
          <Field label="HTTP method">
            <select name="method" defaultValue={initial.method}>
              {['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'].map((method) => (
                <option key={method}>{method}</option>
              ))}
            </select>
          </Field>
          <Field label="Expected status">
            <input
              name="expected"
              type="number"
              min={100}
              max={599}
              defaultValue={initial.expected}
              required
            />
          </Field>
          <Field label="Interval (seconds)">
            <input
              name="interval_seconds"
              type="number"
              min={15}
              max={86400}
              defaultValue={initial.interval_seconds}
              required
            />
          </Field>
          <Field label="Timeout (seconds)">
            <input
              name="timeout_seconds"
              type="number"
              min={1}
              max={30}
              defaultValue={initial.timeout_seconds}
              required
            />
          </Field>
          <Field label="Failures before incident">
            <input
              name="threshold"
              type="number"
              min={1}
              max={10}
              defaultValue={initial.threshold}
              required
            />
          </Field>
        </div>
        <label className="check-field">
          <input name="paused" type="checkbox" defaultChecked={initial.paused} /> Pause scheduled checks
        </label>
      </Form>
    </Modal>
  )
}

export function ConfirmDelete({
  title,
  description,
  path,
  onClose,
  onDone,
}: {
  title: string
  description: string
  path: string
  onClose: () => void
  onDone?: () => void
}) {
  const { refresh } = useWorkspace()
  return (
    <Modal title={title} description={description} onClose={onClose}>
      <Form
        danger
        label="Delete"
        onCancel={onClose}
        submit={async () => {
          await api(path, 'DELETE')
          refresh('Deleted')
          onClose()
          onDone?.()
        }}
      />
    </Modal>
  )
}

export default function Monitors() {
  const { version } = useWorkspace()
  const query = useData<Monitor[]>('/monitors', version)
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('all')
  const [editing, setEditing] = useState<Monitor>()
  const visible = query.data?.filter(
    (m) =>
      `${m.name} ${m.url}`.toLowerCase().includes(search.toLowerCase()) &&
      (filter === 'all' || (m.paused ? 'paused' : m.state) === filter),
  )
  return (
    <>
      <Heading title="Monitors" subtitle="Manage the websites and APIs PulseOps checks.">
        <button className="button primary" onClick={() => setParams({ add: '1' })}>
          <Plus size={17} /> Add monitor
        </button>
      </Heading>
      <article className="card">
        <div className="toolbar">
          <label className="search">
            <Search size={16} />
            <input
              aria-label="Search monitors"
              placeholder="Search monitors…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </label>
          <select
            aria-label="Filter monitors by health"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          >
            <option value="all">All statuses</option>
            <option value="up">Operational</option>
            <option value="down">Down</option>
            <option value="pending">Pending</option>
            <option value="paused">Paused</option>
          </select>
        </div>
        {query.error ? (
          <ErrorState error={query.error} retry={query.retry} />
        ) : !visible ? (
          <Loading />
        ) : visible.length === 0 ? (
          <Empty
            title={query.data?.length ? 'No matching monitors' : 'No monitors yet'}
            action={
              !query.data?.length && (
                <button className="button primary" onClick={() => setParams({ add: '1' })}>
                  <Plus size={16} /> Add your first monitor
                </button>
              )
            }
          >
            {query.data?.length
              ? 'Try changing your search or status filter.'
              : 'Add a public endpoint to start collecting availability and response times.'}
          </Empty>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Monitor</th>
                  <th>Status</th>
                  <th>Uptime · 24h</th>
                  <th>Avg. response</th>
                  <th>Last check</th>
                  <th>
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {visible.map((m) => (
                  <tr key={m.id}>
                    <td>
                      <Link className="monitor-link" to={`/app/monitors/${m.id}`}>
                        <span className="service-icon">
                          <Globe size={16} />
                        </span>
                        <span>
                          <strong>{m.name}</strong>
                          <small>{m.url}</small>
                        </span>
                      </Link>
                    </td>
                    <td>
                      <Badge state={m.paused ? 'paused' : m.state} />
                    </td>
                    <td className="mono">{number(m.uptime, '%')}</td>
                    <td className="mono">{number(m.latency_ms, ' ms')}</td>
                    <td>{date(m.last_check)}</td>
                    <td>
                      <button
                        className="icon-button"
                        aria-label={`Edit ${m.name}`}
                        onClick={() => setEditing(m)}
                      >
                        <Pencil size={15} />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </article>
      {params.get('add') === '1' && <EditMonitor onClose={() => setParams({})} />}
      {editing && <EditMonitor monitor={editing} onClose={() => setEditing(undefined)} />}
    </>
  )
}

export function MonitorDetail() {
  const { id } = useParams()
  const { version } = useWorkspace()
  const navigate = useNavigate()
  const query = useData<Detail>(`/monitors/${id}`, version)
  const [edit, setEdit] = useState(false)
  const [remove, setRemove] = useState(false)
  const m = query.data
  const points =
    m?.results
      .slice()
      .reverse()
      .map((check) => ({ at: check.checked_at, latency_ms: check.success ? check.latency_ms : null })) ??
    []
  return (
    <>
      <Link to="/app/monitors" className="text-link">
        ← All monitors
      </Link>
      {query.error ? (
        <ErrorState error={query.error} retry={query.retry} />
      ) : !m ? (
        <Loading />
      ) : (
        <>
          <Heading title={m.name} subtitle={m.url}>
            <Badge state={m.paused ? 'paused' : m.state} />
            <button className="button secondary" onClick={() => setEdit(true)}>
              <Pencil size={15} /> Edit monitor
            </button>
            <button className="icon-button" aria-label="Delete monitor" onClick={() => setRemove(true)}>
              <Trash2 size={17} />
            </button>
          </Heading>
          <div className="detail-grid">
            <article className="card">
              <div className="card-heading">
                <div>
                  <h2>Response time</h2>
                  <p>Latest successful requests</p>
                </div>
                <span className="tag">{number(m.uptime, '%')} uptime · 24h</span>
              </div>
              <Chart points={points} />
            </article>
            <article className="card">
              <div className="card-heading">
                <h2>Configuration</h2>
                <a
                  className="icon-button"
                  href={m.url}
                  target="_blank"
                  rel="noreferrer"
                  aria-label="Open monitored site"
                >
                  <ExternalLink size={16} />
                </a>
              </div>
              <dl className="definition">
                <dt>Request</dt>
                <dd className="mono">
                  {m.method} → {m.expected}
                </dd>
                <dt>Interval / Timeout</dt>
                <dd className="mono">
                  {m.interval_seconds}s / {m.timeout_seconds}s
                </dd>
                <dt>Last check</dt>
                <dd>{date(m.last_check)}</dd>
                <dt>Next check</dt>
                <dd>{m.paused ? 'Paused' : date(m.next_check)}</dd>
                <dt>TLS expiration</dt>
                <dd>{date(m.tls_expires)}</dd>
                <dt>Failure threshold</dt>
                <dd>
                  {m.failures} / {m.threshold}
                </dd>
              </dl>
            </article>
          </div>
          <article className="card">
            <div className="card-heading">
              <h2>Check history</h2>
            </div>
            <Checks checks={m.results} />
          </article>
          <article className="card">
            <div className="card-heading">
              <h2>Incident history</h2>
            </div>
            {m.incidents.length ? (
              <ul className="simple-list">
                {m.incidents.map((i) => (
                  <li key={i.id}>
                    <strong>{i.resolved_at ? 'Resolved' : 'Active'}</strong>
                    <span>
                      {date(i.started_at)} · {i.reason}
                    </span>
                  </li>
                ))}
              </ul>
            ) : (
              <Empty title="No incidents">
                Incidents are recorded when the failure threshold is reached.
              </Empty>
            )}
          </article>
        </>
      )}
      {edit && m && <EditMonitor monitor={m} onClose={() => setEdit(false)} />}
      {remove && m && (
        <ConfirmDelete
          title={`Delete ${m.name}?`}
          description="This permanently deletes the monitor, its check results and incident history."
          path={`/monitors/${m.id}`}
          onClose={() => setRemove(false)}
          onDone={() => navigate('/app/monitors')}
        />
      )}
    </>
  )
}
