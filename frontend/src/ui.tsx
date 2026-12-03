import * as Dialog from '@radix-ui/react-dialog'
import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'
import { Activity, AlertCircle, ArrowUpRight, LoaderCircle, X } from 'lucide-react'
import { type FormEvent, type ReactNode, useState } from 'react'
import { Link } from 'react-router-dom'
import type { State } from './api'
import { Button } from './components/ui/button'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function Brand() {
  return (
    <Link to="/" className="brand">
      <span className="brand-mark">
        <Activity size={19} />
      </span>
      Pulse<span>Ops</span>
    </Link>
  )
}
export function Badge({ state }: { state: State }) {
  const names = { up: 'Operational', down: 'Down', pending: 'Pending', paused: 'Paused' }
  return (
    <span className={cn('badge', state)}>
      <span />
      {names[state]}
    </span>
  )
}
export function Empty({
  title,
  children,
  action,
}: {
  title: string
  children: ReactNode
  action?: ReactNode
}) {
  return (
    <div className="empty">
      <div className="empty-icon">
        <Activity size={21} />
      </div>
      <strong>{title}</strong>
      <p>{children}</p>
      {action}
    </div>
  )
}
export function ErrorState({ error, retry }: { error: Error; retry: () => void }) {
  return (
    <div className="error-state" role="alert">
      <AlertCircle size={18} />
      <span>{error.message}</span>
      <button onClick={retry} className="button secondary small">
        Retry
      </button>
    </div>
  )
}
export function Loading() {
  return (
    <div className="skeleton" aria-label="Loading" role="status">
      <div />
      <div />
      <div />
    </div>
  )
}
export function Heading({
  title,
  subtitle,
  children,
}: {
  title: string
  subtitle: string
  children?: ReactNode
}) {
  return (
    <div className="page-heading">
      <div>
        <h1>{title}</h1>
        <p>{subtitle}</p>
      </div>
      <div className="heading-actions">{children}</div>
    </div>
  )
}
export function Modal({
  title,
  description,
  onClose,
  children,
}: {
  title: string
  description: string
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="modal-overlay" />
        <Dialog.Content className="modal">
          <Dialog.Title>{title}</Dialog.Title>
          <Dialog.Description>{description}</Dialog.Description>
          <Dialog.Close className="icon-button modal-close" aria-label="Close">
            <X size={17} />
          </Dialog.Close>
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
export function Form({
  submit,
  children,
  label,
  onCancel,
  danger = false,
}: {
  submit: (data: FormData) => Promise<void>
  children?: ReactNode
  label: string
  onCancel?: () => void
  danger?: boolean
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function handle(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      await submit(new FormData(event.currentTarget))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Try again.')
    } finally {
      setBusy(false)
    }
  }
  return (
    <form onSubmit={handle} className="form-stack">
      {children}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div className="form-actions">
        {onCancel && (
          <Button type="button" variant="secondary" onClick={onCancel}>
            Cancel
          </Button>
        )}
        <Button type="submit" variant={danger ? 'destructive' : 'default'} disabled={busy}>
          {busy && <LoaderCircle className="spin" size={15} />} {label}
        </Button>
      </div>
    </form>
  )
}
export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="field">
      <span>{label}</span>
      {children}
    </label>
  )
}
export function External({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noreferrer" className="text-link">
      {children}
      <ArrowUpRight size={14} />
    </a>
  )
}
export function date(value: string | null) {
  return value
    ? new Intl.DateTimeFormat(undefined, {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
      }).format(new Date(value))
    : '—'
}
export function number(value: number | null, unit: string) {
  return value === null ? '—' : `${value}${unit}`
}
