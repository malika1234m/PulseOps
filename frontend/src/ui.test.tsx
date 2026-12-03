// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Badge, Form } from './ui'

afterEach(cleanup)

describe('monitor badge', () => {
  it('exposes readable state text', () => {
    render(<Badge state="down" />)
    expect(screen.getByText('Down').classList.contains('down')).toBe(true)
  })
})

describe('workspace form', () => {
  it('shows server errors and allows a retry', async () => {
    const submit = vi
      .fn()
      .mockRejectedValueOnce(new Error('Endpoint rejected'))
      .mockResolvedValueOnce(undefined)
    render(
      <Form label="Save" submit={submit}>
        <input name="endpoint" defaultValue="https://example.com" />
      </Form>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect((await screen.findByRole('alert')).textContent).toBe('Endpoint rejected')
    expect(submit.mock.calls[0][0].get('endpoint')).toBe('https://example.com')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await vi.waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
    expect(submit).toHaveBeenCalledTimes(2)
  })
})
