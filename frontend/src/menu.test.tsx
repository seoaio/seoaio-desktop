import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { install, type Mock } from './mock/install'
import { accountButton, openSettings } from './testing'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const called = (name: string) => mock.calls.filter((c) => c.name === name)
const focused = () => document.activeElement?.textContent

test('the side bar has the account at its foot, and Settings is no longer a part of the side bar', async () => {
  render(<App />)
  const nav = within(await screen.findByRole('navigation'))
  expect(nav.queryByRole('button', { name: /Cài đặt/ })).toBeNull()
  const button = await accountButton()
  expect([button.getAttribute('aria-haspopup'), button.getAttribute('aria-expanded')]).toEqual(['menu', 'false'])
  await user.click(button)
  const menu = within(await screen.findByRole('menu', { name: 'Tài khoản' }))
  expect(button.getAttribute('aria-expanded')).toBe('true')
  expect(menu.getAllByRole('menuitem').map((m) => m.textContent)).toEqual(['Cài đặtCtrl+,', 'Credit1.250', 'Tải lại credit và website', 'Ngôn ngữ', 'Trợ giúp', 'Đăng xuất'])
  screen.getByText('seoaio.example')
  // A click elsewhere closes it.
  await user.click(document.body)
  expect(screen.queryByRole('menu')).toBeNull()
})

test('the account menu works from the keys, and its side menu changes the language', async () => {
  const before = mock.data.settings
  render(<App />)
  const button = await accountButton()
  button.focus()
  await user.keyboard('{ArrowUp}')
  await screen.findByRole('menu', { name: 'Tài khoản' })
  expect(focused()).toBe('Cài đặtCtrl+,')
  await user.keyboard('{ArrowDown}')
  expect(focused()).toBe('Credit1.250')
  await user.keyboard('{End}')
  expect(focused()).toBe('Đăng xuất')
  await user.keyboard('{ArrowDown}')
  expect(focused()).toBe('Cài đặtCtrl+,')
  await user.keyboard('{Escape}')
  expect(screen.queryByRole('menu')).toBeNull()
  expect(document.activeElement).toBe(button)

  await user.keyboard('{Enter}')
  await user.keyboard('{ArrowDown}{ArrowDown}{ArrowDown}')
  expect(focused()).toBe('Ngôn ngữ')
  await user.keyboard('{ArrowRight}')
  const languages = within(await screen.findByRole('menu', { name: 'Ngôn ngữ' }))
  expect(languages.getAllByRole('menuitemradio').map((m) => [m.textContent, m.getAttribute('aria-checked')])).toEqual([
    ['Tiếng Việt', 'true'],
    ['English', 'false'],
  ])
  expect(focused()).toBe('Tiếng Việt')
  // Left goes back to the item that opened the side menu.
  await user.keyboard('{ArrowLeft}')
  expect(screen.queryByRole('menu', { name: 'Ngôn ngữ' })).toBeNull()
  expect(focused()).toBe('Ngôn ngữ')
  await user.keyboard('{ArrowRight}{ArrowDown}{Enter}')
  await waitFor(() => expect(document.documentElement.lang).toBe('en'))
  expect(screen.queryByRole('menu')).toBeNull()
  expect(mock.data.settings).toEqual({ ...before, language: 'en' })
  expect((await screen.findByRole('button', { name: /^Xưởng Đồi Gió/ })).textContent).toContain('1,250 credit')
})

test('Ctrl+, opens Settings at the account, with the credits and where to buy more', async () => {
  render(<App />)
  await user.type(await screen.findByLabelText(/^Tiêu đề/), 'Bài mới')
  await user.keyboard('{Control>},{/Control}')
  const settings = within(await screen.findByRole('dialog', { name: 'Cài đặt' }))
  const account = settings.getByRole('tab', { name: 'Tài khoản' })
  expect([account.getAttribute('aria-selected'), document.activeElement]).toEqual(['true', account])
  settings.getByText('1.250 credit')
  settings.getByText('MacBook của Lan')
  await user.click(settings.getByRole('button', { name: 'Nạp credit' }))
  expect(called('App.Open').at(-1)?.args).toEqual(['https://seoaio.example/app/ws1/billing'])

  // The arrows go from one part to the next.
  account.focus()
  await user.keyboard('{ArrowDown}')
  expect(settings.getByRole('tab', { name: 'Giao diện' }).getAttribute('aria-selected')).toBe('true')
  settings.getByRole('group', { name: 'Chế độ màu' })
  await user.keyboard('{End}')
  settings.getByRole('heading', { name: 'Cập nhật' })

  // Escape closes it; the page under it stays as it was.
  fireEvent(screen.getByRole('dialog', { name: 'Cài đặt' }), new Event('cancel', { cancelable: true }))
  await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Cài đặt' })).toBeNull())
  expect((screen.getByLabelText(/^Tiêu đề/) as HTMLInputElement).value).toBe('Bài mới')
})

test('Help opens SEOAIO on the web and the place to report a problem', async () => {
  render(<App />)
  for (const [item, address] of [
    ['Mở SEOAIO trên web', 'https://seoaio.example/app/ws1'],
    ['Báo lỗi hoặc góp ý', 'https://github.com/seoaio/seoaio-desktop/issues'],
  ] as const) {
    await user.click(await accountButton())
    await user.click(screen.getByRole('menuitem', { name: 'Trợ giúp' }))
    await user.click(within(await screen.findByRole('menu', { name: 'Trợ giúp' })).getByRole('menuitem', { name: item }))
    expect(called('App.Open').at(-1)?.args).toEqual([address])
    expect(screen.queryByRole('menu')).toBeNull()
  }
})

test('the credits shown in Settings are read again on demand', async () => {
  render(<App />)
  const settings = await openSettings(user)
  mock.data.credits = 40
  const reads = called('SEOAIO.Overview').length
  await user.click(settings.getByRole('button', { name: 'Tải lại' }))
  await settings.findByText('40 credit')
  expect(called('SEOAIO.Overview')).toHaveLength(reads + 1)
})
