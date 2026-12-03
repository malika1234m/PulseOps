import '@fontsource/inter/400.css'
import '@fontsource/inter/500.css'
import '@fontsource/inter/600.css'
import '@fontsource/inter/700.css'
import '@fontsource/ibm-plex-mono/500.css'
import './style.css'
import {
  Activity,
  ArrowRight,
  Bell,
  CircleCheck,
  ExternalLink,
  Globe2,
  LayoutDashboard,
  LogOut,
  Menu,
  Radio,
  Server,
  Settings2,
  Siren,
  X,
} from 'lucide-react'
import { StrictMode, useCallback, useEffect, useEffectEvent, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  BrowserRouter,
  Link,
  Navigate,
  NavLink,
  Outlet,
  Route,
  Routes,
  useLocation,
  useNavigate,
  useParams,
} from 'react-router-dom'
import { api, APIError, type PublicPage, type User, useData } from './api'
import { Incidents, Notifications, Settings, StatusPages } from './Manage'
import Monitors, { MonitorDetail } from './Monitors'
import Overview from './Overview'
import { Workspace } from './session'
import { Badge, Brand, date, Empty, ErrorState, Field, Form, Loading } from './ui'

const navigation = [
  ['Overview', '/app', LayoutDashboard],
  ['Monitors', '/app/monitors', Server],
  ['Incidents', '/app/incidents', Siren],
  ['Status Pages', '/app/status-pages', Globe2],
  ['Notifications', '/app/notifications', Bell],
  ['Settings', '/app/settings', Settings2],
] as const

function Landing() {
  return (
    <div className="marketing">
      <header className="marketing-header">
        <Brand />
        <nav>
          <Link className="button secondary" to="/login">
            Sign in
          </Link>
          <Link className="button primary" to="/register">
            Get started <ArrowRight size={15} />
          </Link>
        </nav>
      </header>
      <main className="marketing-main">
        <section className="hero">
          <div className="hero-copy">
            <h1>
              Know when your
              <br />
              services go down.
            </h1>
            <p>
              Monitor your websites and APIs, measure response times, and keep your team informed when
              service is interrupted.
            </p>
            <div className="hero-actions">
              <Link className="button primary" to="/register">
                Start monitoring <ArrowRight size={16} />
              </Link>
              <Link className="button secondary" to="/app">
                Open workspace
              </Link>
            </div>
          </div>
          <div className="hero-visual" aria-hidden="true">
            <div className="visual-grid" />
            <span className="visual-node node-one">
              <Globe2 size={26} />
            </span>
            <span className="visual-node node-two">
              <Server size={26} />
            </span>
            <span className="visual-node node-three">
              <Radio size={26} />
            </span>
            <div className="visual-core">
              <Activity size={62} />
            </div>
            <div className="connector c1" />
            <div className="connector c2" />
            <div className="connector c3" />
          </div>
        </section>
        <section className="feature-grid" aria-label="Platform features">
          <article className="card feature">
            <Activity />
            <h2>Endpoint monitoring</h2>
            <p>
              Schedule HTTP checks with your own methods, expected responses, timeouts, and intervals.
            </p>
          </article>
          <article className="card feature">
            <Bell />
            <h2>Incident alerts</h2>
            <p>Get downtime, recovery, and certificate expiry alerts through email or Discord.</p>
          </article>
          <article className="card feature">
            <Globe2 />
            <h2>Public status pages</h2>
            <p>
              Give customers one place to see service health, uptime history, and maintenance windows.
            </p>
          </article>
        </section>
      </main>
      <footer className="marketing-footer">
        <Brand />
        <a
          href="https://github.com/malika1234m/PulseOps"
          target="_blank"
          rel="noreferrer"
          className="text-link"
        >
          GitHub <ExternalLink size={14} />
        </a>
      </footer>
    </div>
  )
}

function SignIn({ register = false }: { register?: boolean }) {
  const navigate = useNavigate()
  return (
    <div className="auth-page">
      <header>
        <Brand />
        <Link className="text-link" to={register ? '/login' : '/register'}>
          {register ? 'Sign in' : 'Create an account'} <ArrowRight size={15} />
        </Link>
      </header>
      <main className="auth-main">
        <article className="card auth-card">
          <div className="auth-icon">
            <Activity size={25} />
          </div>
          <h1>{register ? 'Create your workspace' : 'Sign in to PulseOps'}</h1>
          <p>
            {register
              ? 'Create an account to monitor your first endpoint.'
              : 'Access your monitoring workspace.'}
          </p>
          <Form
            key={String(register)}
            label={register ? 'Create account' : 'Sign in'}
            submit={async (data) => {
              await api(register ? '/register' : '/login', 'POST', {
                email: data.get('email'),
                password: data.get('password'),
              })
              navigate('/app', { replace: true })
            }}
          >
            <Field label="Email address">
              <input
                type="email"
                name="email"
                autoComplete="email"
                required
                placeholder="you@example.com"
              />
            </Field>
            <Field label="Password">
              <input
                type="password"
                name="password"
                autoComplete={register ? 'new-password' : 'current-password'}
                minLength={register ? 12 : undefined}
                maxLength={72}
                required
                placeholder={register ? 'At least 12 characters' : 'Your password'}
              />
            </Field>
          </Form>
        </article>
      </main>
    </div>
  )
}

function Shell({ user }: { user: User }) {
  const [version, setVersion] = useState(0)
  const [live, setLive] = useState(false)
  const [toast, setToast] = useState('')
  const [mobile, setMobile] = useState(false)
  const [signingOut, setSigningOut] = useState(false)
  const navigate = useNavigate()
  const redirectExpiredSession = useEffectEvent(() => {
    if (!signingOut) navigate('/login', { replace: true })
  })
  const location = useLocation()
  const title =
    [...navigation]
      .reverse()
      .find(([, path]) => location.pathname === path || location.pathname.startsWith(path + '/'))?.[0] ??
    'Overview'
  const refresh = useCallback((message?: string) => {
    setVersion((value) => value + 1)
    if (message) setToast(message)
  }, [])
  useEffect(() => {
    const stream = new EventSource('/api/events')
    let disposed = false
    stream.onopen = () => setLive(true)
    stream.onerror = () => {
      setLive(false)
      api('/me').catch((error) => {
        if (!disposed && error instanceof APIError && error.status === 401) redirectExpiredSession()
      })
    }
    let pending: ReturnType<typeof setTimeout> | undefined
    stream.addEventListener('changed', () => {
      if (pending !== undefined) return
      pending = setTimeout(() => {
        pending = undefined
        refresh()
      }, 250)
    })
    return () => {
      disposed = true
      clearTimeout(pending)
      stream.close()
    }
  }, [refresh])
  useEffect(() => {
    if (!toast) return
    const timer = setTimeout(() => setToast(''), 3800)
    return () => clearTimeout(timer)
  }, [toast])
  async function logout() {
    setSigningOut(true)
    try {
      await api('/logout', 'POST')
      navigate('/login', { replace: true })
    } catch {
      setToast('Could not sign out. Try again.')
    } finally {
      setSigningOut(false)
    }
  }
  return (
    <Workspace.Provider value={{ user, refresh, version }}>
      <div className="app-shell">
        {mobile && (
          <button
            className="mobile-overlay"
            aria-label="Close navigation"
            onClick={() => setMobile(false)}
          />
        )}
        <aside className={`sidebar ${mobile ? 'mobile-open' : ''}`}>
          <div className="sidebar-brand">
            <Brand />
          </div>
          <div className="workspace-label">Workspace</div>
          <nav aria-label="Workspace navigation">
            {navigation.map(([label, path, Icon]) => (
              <NavLink key={path} to={path} end={path === '/app'} onClick={() => setMobile(false)}>
                <Icon size={17} />
                {label}
              </NavLink>
            ))}
          </nav>
          <div className="sidebar-account">
            <div className="avatar">{user.email.slice(0, 2).toUpperCase()}</div>
            <div className="sidebar-identity">
              <strong>{user.email.split('@')[0]}</strong>
              <small>{user.email}</small>
            </div>
            <button
              className="icon-button"
              onClick={logout}
              disabled={signingOut}
              aria-label="Sign out"
              title="Sign out"
            >
              <LogOut size={15} />
            </button>
          </div>
        </aside>
        <div className="app-body">
          <header className="topbar">
            <div>
              <button
                className="icon-button mobile-toggle"
                aria-label="Open navigation"
                aria-expanded={mobile}
                onClick={() => setMobile(true)}
              >
                <Menu size={20} />
              </button>
              <span className="muted">Workspace</span>
              <span className="breadcrumb-slash">/</span>
              <strong>{title}</strong>
            </div>
            <span className={`live ${live ? 'connected' : ''}`}>
              <span />
              {live ? 'Live updates' : 'Connecting'}
            </span>
          </header>
          <main className="content">
            <Outlet />
          </main>
        </div>
      </div>
      {toast && (
        <div className="toast" role="status">
          <CircleCheck size={16} />
          {toast}
          <button className="icon-button" aria-label="Dismiss message" onClick={() => setToast('')}>
            <X size={15} />
          </button>
        </div>
      )}
    </Workspace.Provider>
  )
}

function Protected() {
  const query = useData<User>('/me')
  if (query.error instanceof APIError && query.error.status === 401)
    return <Navigate to="/login" replace />
  if (query.error)
    return (
      <div className="standalone">
        <Brand />
        <ErrorState error={query.error} retry={query.retry} />
      </div>
    )
  if (!query.data)
    return (
      <div className="standalone">
        <Brand />
        <Loading />
      </div>
    )
  return <Shell user={query.data} />
}

function PublicStatus() {
  const { slug } = useParams()
  const [version, setVersion] = useState(0)
  useEffect(() => {
    const interval = setInterval(() => setVersion((v) => v + 1), 30000)
    return () => clearInterval(interval)
  }, [])
  const query = useData<PublicPage>(`/public/${slug}`, version)
  const page = query.data
  const state = page?.monitors.some((m) => m.state === 'down')
    ? 'down'
    : page?.monitors.length && page.monitors.every((m) => m.state === 'up')
      ? 'up'
      : 'pending'
  const summary = {
    down: 'Service disruption detected',
    up: 'All systems operational',
    pending: 'Availability data pending',
  }
  return (
    <div className="status-shell">
      <header className="status-header">
        <Brand />
        <span className="tag">Public status</span>
      </header>
      <main className="status-content">
        {query.error ? (
          <ErrorState error={query.error} retry={query.retry} />
        ) : !page ? (
          <Loading />
        ) : (
          <>
            <div className="status-title">
              <h1>{page.title}</h1>
              <p>{page.description}</p>
            </div>
            <div className={`system-banner ${state}`}>
              <Activity size={21} />
              <strong>{summary[state]}</strong>
            </div>
            <article className="card">
              <div className="card-heading">
                <div>
                  <h2>Service availability</h2>
                  <p>Daily uptime · Last 30 days · UTC</p>
                </div>
              </div>
              {page.monitors.length === 0 ? (
                <Empty title="No published services">
                  Service information will appear here when available.
                </Empty>
              ) : (
                <div className="item-list">
                  {page.monitors.map((m) => (
                    <div className="public-monitor" key={m.id}>
                      <div>
                        <strong>{m.name}</strong>
                        <Badge state={m.state} />
                      </div>
                      <div className="uptime-bars" aria-label="Daily uptime history">
                        {Array.from({ length: 30 }, (_, index) => {
                          const day = new Date()
                          day.setUTCDate(day.getUTCDate() - 29 + index)
                          const key = day.toISOString().slice(0, 10)
                          const history = m.history.find(
                            (h) => new Date(h.at).toISOString().slice(0, 10) === key,
                          )
                          return (
                            <span
                              key={key}
                              className={
                                history
                                  ? history.uptime === 100
                                    ? 'bar-up'
                                    : history.uptime === 0
                                      ? 'bar-down'
                                      : 'bar-warning'
                                  : 'bar-empty'
                              }
                              title={`${key}: ${history ? history.uptime + '%' : 'No data'}`}
                            />
                          )
                        })}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </article>
            <article className="card">
              <div className="card-heading">
                <h2>Active incidents</h2>
              </div>
              {page.incidents.length ? (
                <ul className="simple-list">
                  {page.incidents.map((i) => (
                    <li key={i.id}>
                      <strong>{i.name}</strong>
                      <span>Started {date(i.started_at)}</span>
                    </li>
                  ))}
                </ul>
              ) : (
                <div className="card-body muted">No active incidents.</div>
              )}
            </article>
            {page.maintenance.length > 0 && (
              <article className="card">
                <div className="card-heading">
                  <h2>Maintenance</h2>
                </div>
                <ul className="simple-list">
                  {page.maintenance.map((a) => (
                    <li key={a.id}>
                      <strong>{a.title}</strong>
                      <span>
                        {date(a.starts_at)} → {date(a.ends_at)}
                      </span>
                      <p>{a.body}</p>
                    </li>
                  ))}
                </ul>
              </article>
            )}
          </>
        )}
      </main>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/login" element={<SignIn />} />
        <Route path="/register" element={<SignIn register />} />
        <Route path="/status/:slug" element={<PublicStatus />} />
        <Route path="/app" element={<Protected />}>
          <Route index element={<Overview />} />
          <Route path="monitors" element={<Monitors />} />
          <Route path="monitors/:id" element={<MonitorDetail />} />
          <Route path="incidents" element={<Incidents />} />
          <Route path="status-pages" element={<StatusPages />} />
          <Route path="notifications" element={<Notifications />} />
          <Route path="settings" element={<Settings />} />
          <Route
            path="*"
            element={
              <Empty
                title="Page not found"
                action={
                  <Link className="button secondary" to="/app">
                    Back to overview
                  </Link>
                }
              >
                This workspace route does not exist.
              </Empty>
            }
          />
        </Route>
        <Route
          path="*"
          element={
            <div className="standalone">
              <Brand />
              <Empty
                title="Page not found"
                action={
                  <Link className="button secondary" to="/">
                    Back to home
                  </Link>
                }
              >
                Check the address and try again.
              </Empty>
            </div>
          }
        />
      </Routes>
    </BrowserRouter>
  </StrictMode>,
)
