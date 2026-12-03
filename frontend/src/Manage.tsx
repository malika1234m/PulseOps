import { Bell, ExternalLink, Mail, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import {
  api,
  type AlertDelivery,
  type Channel,
  type ChannelInput,
  type Incident,
  type Monitor,
  type PageInput,
  type StatusPage,
  useData,
} from './api'
import { ConfirmDelete } from './Monitors'
import { useWorkspace } from './session'
import { date, Empty, ErrorState, Field, Form, Heading, Loading, Modal } from './ui'

export function Incidents() {
  const { version } = useWorkspace()
  const query = useData<Incident[]>('/incidents', version)
  const [filter, setFilter] = useState('all')
  const incidents = query.data?.filter(
    (i) => filter === 'all' || Boolean(i.resolved_at) === (filter === 'resolved'),
  )
  return (
    <>
      <Heading title="Incidents" subtitle="Review detected outages and service recoveries.">
        <select aria-label="Filter incidents" value={filter} onChange={(e) => setFilter(e.target.value)}>
          <option value="all">All incidents</option>
          <option value="active">Active</option>
          <option value="resolved">Resolved</option>
        </select>
      </Heading>
      <article className="card">
        {query.error ? (
          <ErrorState error={query.error} retry={query.retry} />
        ) : !incidents ? (
          <Loading />
        ) : !incidents.length ? (
          <Empty title="No incidents to show">
            Detected outages will appear here when a monitor reaches its failure threshold.
          </Empty>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Service</th>
                  <th>Status</th>
                  <th>Started</th>
                  <th>Resolved</th>
                  <th>Duration</th>
                </tr>
              </thead>
              <tbody>
                {incidents.map((i) => (
                  <tr key={i.id}>
                    <td>
                      <Link className="table-link" to={`/app/monitors/${i.monitor_id}`}>
                        {i.name}
                      </Link>
                      <small>{i.reason}</small>
                    </td>
                    <td className={i.resolved_at ? 'positive' : 'negative'}>
                      {i.resolved_at ? 'Resolved' : 'Active'}
                    </td>
                    <td>{date(i.started_at)}</td>
                    <td>{date(i.resolved_at)}</td>
                    <td className="mono">
                      {Math.floor(i.duration_seconds / 60)}m {i.duration_seconds % 60}s
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </article>
    </>
  )
}

function ChannelEditor({ channel, close }: { channel?: Channel; close: () => void }) {
  const [kind, setKind] = useState<ChannelInput['kind']>(channel?.kind ?? 'email')
  const { refresh } = useWorkspace()
  return (
    <Modal
      title={channel ? 'Edit preferences' : 'Add notification channel'}
      description="Choose where to receive monitoring alerts."
      onClose={close}
    >
      <Form
        label={channel ? 'Save preferences' : 'Add channel'}
        onCancel={close}
        submit={async (form) => {
          await api(channel ? `/channels/${channel.id}` : '/channels', channel ? 'PUT' : 'POST', {
            kind,
            destination: form.get('destination') ?? '',
            downtime: form.has('downtime'),
            recovery: form.has('recovery'),
            ssl: form.has('ssl'),
          })
          refresh('Notification channel saved')
          close()
        }}
      >
        {!channel && (
          <>
            <Field label="Channel type">
              <select value={kind} onChange={(e) => setKind(e.target.value as ChannelInput['kind'])}>
                <option value="email">Email</option>
                <option value="discord">Discord webhook</option>
              </select>
            </Field>
            <Field label={kind === 'email' ? 'Email address' : 'Discord webhook URL'}>
              <input
                name="destination"
                type={kind === 'email' ? 'email' : 'url'}
                placeholder={kind === 'email' ? 'ops@example.com' : 'https://discord.com/api/webhooks/…'}
                required
              />
            </Field>
          </>
        )}
        <label className="check-field">
          <input type="checkbox" name="downtime" defaultChecked={channel?.downtime ?? true} /> Downtime
          alerts
        </label>
        <label className="check-field">
          <input type="checkbox" name="recovery" defaultChecked={channel?.recovery ?? true} /> Recovery
          alerts
        </label>
        <label className="check-field">
          <input type="checkbox" name="ssl" defaultChecked={channel?.ssl ?? true} /> TLS certificate
          expiration
        </label>
      </Form>
    </Modal>
  )
}

export function Notifications() {
  const { version } = useWorkspace()
  const query = useData<Channel[]>('/channels', version)
  const [edit, setEdit] = useState<Channel | 'new'>()
  const [remove, setRemove] = useState<Channel>()
  return (
    <>
      <Heading
        title="Notifications"
        subtitle="Send downtime, recovery, and certificate alerts to your team."
      >
        <button className="button primary" onClick={() => setEdit('new')}>
          <Plus size={17} /> Add channel
        </button>
      </Heading>
      <article className="card">
        {query.error ? (
          <ErrorState error={query.error} retry={query.retry} />
        ) : !query.data ? (
          <Loading />
        ) : !query.data.length ? (
          <Empty title="No notification channels">
            Add an email address or Discord webhook to receive alerts.
          </Empty>
        ) : (
          <div className="item-list">
            {query.data.map((ch) => (
              <div className="item" key={ch.id}>
                <div className="service-icon">
                  {ch.kind === 'email' ? <Mail size={17} /> : <Bell size={17} />}
                </div>
                <div className="item-info">
                  <strong>{ch.kind === 'email' ? 'Email' : 'Discord'}</strong>
                  <p>{ch.destination}</p>
                  <div className="pill-list">
                    {[ch.downtime && 'Downtime', ch.recovery && 'Recovery', ch.ssl && 'TLS']
                      .filter(Boolean)
                      .map((tag) => (
                        <span className="tag" key={String(tag)}>
                          {tag}
                        </span>
                      ))}
                  </div>
                </div>
                <button className="button secondary small" onClick={() => setEdit(ch)}>
                  Preferences
                </button>
                <button
                  className="icon-button"
                  aria-label="Delete channel"
                  onClick={() => setRemove(ch)}
                >
                  <Trash2 size={16} />
                </button>
              </div>
            ))}
          </div>
        )}
      </article>
      <DeliveryHistory version={version} />
      {edit && (
        <ChannelEditor channel={edit === 'new' ? undefined : edit} close={() => setEdit(undefined)} />
      )}
      {remove && (
        <ConfirmDelete
          title="Delete notification channel?"
          description="Alerts and delivery history for this channel will be removed."
          path={`/channels/${remove.id}`}
          onClose={() => setRemove(undefined)}
        />
      )}
    </>
  )
}

const deliveryLabel = {
  queued: 'Queued',
  retrying: 'Retrying',
  delivered: 'Delivered',
  failed: 'Failed',
}
const eventLabel = { downtime: 'Downtime', recovery: 'Recovery', ssl: 'TLS expiration' }

function DeliveryHistory({ version }: { version: number }) {
  const history = useData<AlertDelivery[]>('/notification-history', version)
  return (
    <article className="card">
      <div className="card-heading">
        <div>
          <h2>Delivery history</h2>
          <p>Latest 50 alerts across your channels.</p>
        </div>
      </div>
      {history.error ? (
        <ErrorState error={history.error} retry={history.retry} />
      ) : !history.data ? (
        <Loading />
      ) : history.data.length ? (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Monitor</th>
                <th>Event</th>
                <th>Channel</th>
                <th>Status</th>
                <th>Attempts</th>
                <th>Time</th>
              </tr>
            </thead>
            <tbody>
              {history.data.map((alert) => (
                <tr key={alert.id}>
                  <td>{alert.monitor}</td>
                  <td>{eventLabel[alert.event]}</td>
                  <td>{alert.channel === 'email' ? 'Email' : 'Discord'}</td>
                  <td>
                    {deliveryLabel[alert.status]}
                    {alert.last_error && <small>{alert.last_error}</small>}
                  </td>
                  <td className="mono">{alert.attempts}</td>
                  <td>{date(alert.sent_at ?? alert.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <Empty title="No alerts yet">Alerts appear here after a monitor triggers a notification.</Empty>
      )}
    </article>
  )
}

function PageEditor({
  page,
  monitors,
  close,
}: {
  page?: StatusPage
  monitors: Monitor[]
  close: () => void
}) {
  const { refresh } = useWorkspace()
  return (
    <Modal
      title={page ? 'Edit status page' : 'Create status page'}
      description="Choose the services and information that visitors can see."
      onClose={close}
    >
      <Form
        label="Save status page"
        onCancel={close}
        submit={async (form) => {
          const body: PageInput = {
            title: String(form.get('title')),
            slug: String(form.get('slug')),
            description: String(form.get('description')),
            published: form.has('published'),
            monitor_ids: form.getAll('monitors').map(Number),
          }
          await api(page ? `/status-pages/${page.id}` : '/status-pages', page ? 'PUT' : 'POST', body)
          refresh('Status page saved')
          close()
        }}
      >
        <Field label="Title">
          <input name="title" defaultValue={page?.title} maxLength={100} required />
        </Field>
        <Field label="URL slug">
          <input
            name="slug"
            placeholder="production-status"
            defaultValue={page?.slug}
            pattern="[a-z0-9]+(-[a-z0-9]+)*"
            maxLength={64}
            required
          />
        </Field>
        <Field label="Description">
          <textarea name="description" defaultValue={page?.description} maxLength={500} />
        </Field>
        <fieldset>
          <legend>Visible monitors</legend>
          {monitors.length ? (
            monitors.map((m) => (
              <label key={m.id} className="check-field">
                <input
                  name="monitors"
                  type="checkbox"
                  value={m.id}
                  defaultChecked={page?.monitor_ids.includes(m.id)}
                />
                {m.name}
              </label>
            ))
          ) : (
            <p className="muted">Create a monitor to list it here.</p>
          )}
        </fieldset>
        <label className="check-field">
          <input type="checkbox" name="published" defaultChecked={page?.published} /> Publish this page
        </label>
      </Form>
    </Modal>
  )
}
function MaintenanceEditor({ page, close }: { page: StatusPage; close: () => void }) {
  const { refresh } = useWorkspace()
  return (
    <Modal
      title="Schedule maintenance"
      description="The window uses your device’s time zone."
      onClose={close}
    >
      <Form
        label="Schedule maintenance"
        onCancel={close}
        submit={async (form) => {
          await api(`/status-pages/${page.id}/maintenance`, 'POST', {
            title: form.get('title'),
            body: form.get('body'),
            starts_at: new Date(String(form.get('start'))).toISOString(),
            ends_at: new Date(String(form.get('end'))).toISOString(),
          })
          refresh('Maintenance scheduled')
          close()
        }}
      >
        <Field label="Title">
          <input name="title" maxLength={100} required />
        </Field>
        <Field label="Announcement">
          <textarea name="body" maxLength={1000} />
        </Field>
        <Field label="Starts at">
          <input name="start" type="datetime-local" required />
        </Field>
        <Field label="Ends at">
          <input name="end" type="datetime-local" required />
        </Field>
      </Form>
    </Modal>
  )
}
export function StatusPages() {
  const { version } = useWorkspace()
  const query = useData<StatusPage[]>('/status-pages', version)
  const monitors = useData<Monitor[]>('/monitors', version)
  const [edit, setEdit] = useState<StatusPage | 'new'>()
  const [maintenance, setMaintenance] = useState<StatusPage>()
  const [remove, setRemove] = useState<{ title: string; path: string }>()
  return (
    <>
      <Heading
        title="Status Pages"
        subtitle="Share availability, outage updates, and planned maintenance."
      >
        <button className="button primary" disabled={!monitors.data} onClick={() => setEdit('new')}>
          <Plus size={17} /> Create page
        </button>
      </Heading>
      {monitors.error && <ErrorState error={monitors.error} retry={monitors.retry} />}
      {query.error ? (
        <ErrorState error={query.error} retry={query.retry} />
      ) : !query.data ? (
        <Loading />
      ) : !query.data.length ? (
        <article className="card">
          <Empty title="No status pages">Create a page to share the health of selected monitors.</Empty>
        </article>
      ) : (
        query.data.map((page) => (
          <article className="card" key={page.id}>
            <div className="card-heading">
              <div>
                <h2>{page.title}</h2>
                <p>
                  /status/{page.slug} · {page.monitor_ids.length} services
                </p>
              </div>
              <span className="tag">{page.published ? 'Published' : 'Draft'}</span>
            </div>
            <div className="card-actions">
              {page.published && (
                <Link className="button secondary small" to={`/status/${page.slug}`}>
                  Open page <ExternalLink size={14} />
                </Link>
              )}
              <button
                className="button secondary small"
                disabled={!monitors.data}
                onClick={() => setEdit(page)}
              >
                Edit page
              </button>
              <button className="button secondary small" onClick={() => setMaintenance(page)}>
                Schedule maintenance
              </button>
              <button
                className="icon-button"
                aria-label="Delete page"
                onClick={() =>
                  setRemove({ title: `Delete ${page.title}?`, path: `/status-pages/${page.id}` })
                }
              >
                <Trash2 size={16} />
              </button>
            </div>
            {page.maintenance.length > 0 && (
              <ul className="simple-list">
                {page.maintenance.map((a) => (
                  <li key={a.id}>
                    <strong>{a.title}</strong>
                    <span>
                      {date(a.starts_at)} → {date(a.ends_at)}
                    </span>
                    <button
                      className="icon-button"
                      aria-label="Delete announcement"
                      onClick={() =>
                        setRemove({
                          title: `Delete ${a.title}?`,
                          path: `/status-pages/${page.id}/maintenance/${a.id}`,
                        })
                      }
                    >
                      <Trash2 size={15} />
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </article>
        ))
      )}
      {edit && monitors.data && (
        <PageEditor
          page={edit === 'new' ? undefined : edit}
          monitors={monitors.data}
          close={() => setEdit(undefined)}
        />
      )}
      {maintenance && <MaintenanceEditor page={maintenance} close={() => setMaintenance(undefined)} />}
      {remove && (
        <ConfirmDelete
          title={remove.title}
          description="This change is permanent."
          path={remove.path}
          onClose={() => setRemove(undefined)}
        />
      )}
    </>
  )
}
export function Settings() {
  const { user, refresh } = useWorkspace()
  const [formVersion, setFormVersion] = useState(0)
  return (
    <>
      <Heading title="Settings" subtitle="Manage your account and sign-in credentials." />
      <article className="card account">
        <div className="card-heading">
          <div>
            <h2>Account</h2>
            <p>Workspace identity</p>
          </div>
        </div>
        <dl className="definition">
          <dt>Email address</dt>
          <dd>{user.email}</dd>
          <dt>Member since</dt>
          <dd>{date(user.created_at)}</dd>
        </dl>
      </article>
      <article className="card account">
        <div className="card-heading">
          <div>
            <h2>Change password</h2>
            <p>Use at least 12 characters.</p>
          </div>
        </div>
        <div className="card-body">
          <Form
            key={formVersion}
            label="Update password"
            submit={async (form) => {
              await api('/me/password', 'PUT', {
                current: form.get('current'),
                password: form.get('password'),
              })
              setFormVersion((v) => v + 1)
              refresh('Password updated')
            }}
          >
            <Field label="Current password">
              <input
                name="current"
                type="password"
                autoComplete="current-password"
                maxLength={72}
                required
              />
            </Field>
            <Field label="New password">
              <input
                name="password"
                type="password"
                autoComplete="new-password"
                minLength={12}
                maxLength={72}
                required
              />
            </Field>
          </Form>
        </div>
      </article>
    </>
  )
}
