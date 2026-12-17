import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { formErrors } from '../lib/errors'
import { TextField } from './TextField'
import { Form } from './Form'

function setup(busy: boolean) {
  const onSubmit = vi.fn()
  render(
    <Form onSubmit={onSubmit} onCancel={() => {}} submitLabel="Save" busy={busy}>
      <label>
        Name <input />
      </label>
    </Form>,
  )
  return { onSubmit, field: screen.getByRole('textbox', { name: 'Name' }) }
}

describe('Form', () => {
  it('submits on Ctrl+Enter, but not again from a held key', () => {
    const { onSubmit, field } = setup(false)
    fireEvent.keyDown(field, { key: 'Enter', ctrlKey: true })
    expect(onSubmit).toHaveBeenCalledTimes(1)
    fireEvent.keyDown(field, { key: 'Enter', ctrlKey: true, repeat: true })
    expect(onSubmit).toHaveBeenCalledTimes(1)
  })

  it('does not submit while busy', () => {
    const { onSubmit, field } = setup(true)
    fireEvent.keyDown(field, { key: 'Enter', metaKey: true })
    fireEvent.submit(field.closest('form')!)
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('moves focus to the first marked field after a failed save (#157)', () => {
    const view = (error?: string, fieldError?: string) => (
      <Form onSubmit={() => {}} onCancel={() => {}} submitLabel="Save" error={error}>
        <TextField label="Name" />
        <TextField label="Date" error={fieldError} />
      </Form>
    )
    const { rerender } = render(view())
    const save = () => fireEvent.click(screen.getByRole('button', { name: /^Save/ }))
    save()
    rerender(view(undefined, 'is not a date'))
    expect(screen.getByRole('textbox', { name: 'Date' })).toHaveFocus()
    fireEvent.input(screen.getByRole('textbox', { name: 'Date' }), { target: { value: '1900' } })
    save()
    rerender(view('Could not save: offline'))
    expect(screen.getByRole('alert')).toHaveFocus()
    // Errors that appear without a save, e.g. while typing, leave the focus alone.
    screen.getByRole('textbox', { name: 'Name' }).focus()
    rerender(view(undefined, 'is not a date'))
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveFocus()
  })
})

describe('formErrors', () => {
  it('shows errors of fields the form does not show above the form (#157)', () => {
    const fail = (fields: Record<string, string>) => new ApiError(422, 'invalid input', fields)
    const msg = (m: string) => `Could not save: ${m}`
    expect(formErrors(fail({ date: 'is not a date' }), msg, ['date'])).toEqual({
      fields: { date: 'is not a date' },
      form: null,
    })
    expect(formErrors(fail({ date: 'is not a date', partner1Id: 'already a partner' }), msg, ['date']).form).toBe(
      'Could not save: already a partner',
    )
  })
})
