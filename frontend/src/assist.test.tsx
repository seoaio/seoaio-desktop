import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { install, type Mock } from './mock/install'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const called = (name: string) => mock.calls.filter((c) => c.name === name)
const go = async (name: RegExp) => user.click(within(await screen.findByRole('navigation')).getByRole('button', { name }))

test('for a place, a tool writes instead of SEOAIO and costs no credits', async () => {
  mock.data.credits = 20_000
  render(<App />)
  await go(/Directory/)
  await user.type(await screen.findByLabelText('Tìm directory'), 'kteam')
  await user.click(await screen.findByRole('button', { name: 'AI viết bài: How Kteam' }))
  const dialog = within(await screen.findByRole('dialog', { name: 'AI viết bài cho How Kteam' }))
  expect(dialog.getByRole('button', { name: 'SEOAIO', pressed: true })).toBeTruthy()
  await dialog.findByText(/^Khoảng .* credit/)
  const priced = called('SEOAIO.ReviewDraft').length

  await user.click(dialog.getByRole('button', { name: 'Claude Code' }))
  expect(dialog.queryByText(/^Khoảng .* credit/)).toBeNull()
  await dialog.findByText(/Không trừ credit SEOAIO/)
  await user.click(dialog.getByRole('button', { name: 'Viết bằng Claude Code' }))
  await dialog.findByText(/^Claude Code đang viết/)
  const result = within(await dialog.findByRole('region', { name: 'Bài AI đã viết' }, { timeout: 4000 }))
  result.getByText(/Viết bằng Claude Code/)
  expect(called('Assistants.WriteDraft')[0]?.args).toEqual(['claude', 'how-kteam', '', ''])
  expect(called('SEOAIO.WriteDraft')).toHaveLength(0)
  expect(called('SEOAIO.ReviewDraft')).toHaveLength(priced)
  expect(mock.data.credits).toBe(20_000)
})

test('Settings shows every tool and which account of Claude Code writes', async () => {
  render(<App />)
  await screen.findByRole('navigation')
  await user.keyboard('{Control>},{/Control}')
  await user.click(await screen.findByRole('tab', { name: 'Công cụ AI' }))
  const claude = within(await screen.findByRole('region', { name: 'Claude Code' }))
  claude.getByText('lan@doigio.example · max')
  await user.selectOptions(claude.getByRole('combobox'), 'congty')
  await screen.findByText('congty@doigio.example · max')
  expect(called('Assistants.ChooseProfile')[0]?.args).toEqual(['claude', '/Users/lan/.claude-congty'])
  within(screen.getByRole('region', { name: 'Cursor' })).getByText('Chưa đăng nhập')
  within(screen.getByRole('region', { name: 'Antigravity' })).getByText('Chưa cài')
})
