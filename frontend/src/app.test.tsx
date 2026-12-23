import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { plain } from './directories/DirectoriesPage'
import { readLines } from './links/LinksPage'
import { install, type Mock } from './mock/install'
import { accountButton, openSettings } from './testing'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const go = async (name: RegExp) => user.click(within(await screen.findByRole('navigation')).getByRole('button', { name }))
const called = (name: string) => mock.calls.filter((c) => c.name === name)

test('language and colors change at once and are saved', async () => {
  render(<App />)
  const settings = await openSettings(user, 'Giao diện')
  await user.click(settings.getByRole('button', { name: 'English' }))
  await screen.findByRole('dialog', { name: 'Settings' })
  expect(document.documentElement.lang).toBe('en')
  await user.click(settings.getByRole('button', { name: 'Dark' }))
  await waitFor(() => expect(document.documentElement.dataset['theme']).toBe('dark'))
  expect(mock.data.settings).toEqual({ language: 'en', theme: 'dark' })
})

test('leaving with unsaved text asks first', async () => {
  render(<App />)
  await user.type(await screen.findByLabelText(/^Tiêu đề/), 'Bài mới')
  await go(/Theo dõi link/)
  const ask = within(await screen.findByRole('dialog'))
  expect(called('Links.List')).toHaveLength(0)
  await user.click(ask.getByRole('button', { name: 'Ở lại' }))
  expect((screen.getByLabelText(/^Tiêu đề/) as HTMLInputElement).value).toBe('Bài mới')
  await go(/Theo dõi link/)
  await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Bỏ thay đổi' }))
  await waitFor(() => expect(called('Links.List').length).toBeGreaterThan(0))
})

test('every part shows how to begin when there is no data', async () => {
  mock = install({ empty: true })
  render(<App />)
  for (const [part, text] of [
    [/Đăng bài/, /Chưa có website nào/],
    [/Tìm cuộc trò chuyện/, /Chưa lưu cuộc trò chuyện nào/],
    [/Theo dõi link/, /Chưa theo dõi link nào/],
    [/Website của tôi/, /Thêm website/],
  ] as const) {
    await go(part)
    expect((await screen.findAllByText(text)).length).toBeGreaterThan(0)
  }
})

test('a load error shows a text and can be tried again', async () => {
  mock.failNext('Links.List', 'store.newer')
  render(<App />)
  await go(/Theo dõi link/)
  await user.click(within(await screen.findByRole('alert')).getByRole('button', { name: 'Thử lại' }))
  await screen.findByText('amthuc.example/xuong-rang-da-lat')
})

test('searches are opened one by one in the browser', async () => {
  render(<App />)
  await go(/Tìm cuộc trò chuyện/)
  await user.type(await screen.findByLabelText(/^Từ khóa/), 'cà phê{Enter}')
  const search = await screen.findByRole('button', { name: /Reddit/ })
  expect(called('App.Open')).toHaveLength(0)
  await user.click(search)
  expect(called('App.Open')).toHaveLength(1)
})

test('directories: search without accents, status with a day, profile to copy', async () => {
  render(<App />)
  await go(/Directory/)
  await user.type(await screen.findByLabelText('Tìm directory'), 'trang vang viet')
  await waitFor(() => expect(screen.getAllByRole('button', { name: /^Mở trang: / })).toHaveLength(1))
  await user.clear(screen.getByLabelText('Tìm directory'))
  await user.type(screen.getByLabelText('Tìm directory'), 'ecvn')
  const state = await screen.findByRole('combobox', { name: /ECVN/ })
  expect(state.title).toBe('')
  await user.selectOptions(state, 'sent')
  await waitFor(() => expect(called('Directories.SaveMark')).toHaveLength(1))
  expect(called('Directories.SaveMark')[0]?.args[1]).toEqual({ state: 'sent', day: expect.stringMatching(/^\d{4}-\d\d-\d\d$/) })
  // The day shows only when the pointer rests on the status; there is no field for notes.
  await waitFor(() => expect(screen.getByRole('combobox', { name: /ECVN/ }).title).toMatch(/^Từ ngày /))
  expect(screen.queryByLabelText(/Ghi chú/)).toBeNull()
  await user.click(screen.getByRole('button', { name: /Copy.*Email/i }))
  expect(mock.copied).toEqual(['lienhe@doigio.example'])
  expect(called('App.Open')).toHaveLength(0)
})

test('directories: kinds of places, shown in steps, with their rules and where they come from', async () => {
  render(<App />)
  await go(/Directory/)
  const rows = () => screen.queryAllByRole('button', { name: /^Mở trang: / }).length
  await waitFor(() => expect(rows()).toBe(50))
  await user.click(screen.getByRole('button', { name: /^Hiện thêm 50/ }))
  await waitFor(() => expect(rows()).toBe(100))
  expect(screen.getByText(/^577 nơi từ danh sách backlink-launchpad của Wriai/)).toBeTruthy()

  await user.selectOptions(screen.getByLabelText('Loại'), 'forum')
  await waitFor(() => expect(rows()).toBe(50))
  expect(screen.getByRole('button', { name: 'Hiện thêm 32 (còn 32)' })).toBeTruthy()
  await user.selectOptions(screen.getByLabelText('Loại'), '')
  await user.type(screen.getByLabelText('Tìm directory'), 'brands vietnam')
  await waitFor(() => expect(rows()).toBe(1))
  const item = screen.getByRole('button', { name: /^Mở trang: Brands Vietnam/ }).closest('li')!
  const row = within(item)
  // A logo, a name and one short line; the rules wait under the pointer.
  expect(item.querySelector('img')?.getAttribute('src')).toMatch(/brands-vietnam-cong-dong\.png/)
  expect(row.getByText('brandsvietnam.com · Cộng đồng')).toBeTruthy()
  expect(row.getByLabelText('Chưa kiểm chứng')).toBeTruthy()
  expect(row.getByTitle(/^Free community posts for marketers/).textContent).toBe('Brands Vietnam (Cộng đồng)')
  expect(row.getByRole('button', { name: 'Đăng ký hộ: Brands Vietnam (Cộng đồng)' })).toBeTruthy()
})

test('a password is never filled in again, only replaced', async () => {
  render(<App />)
  await go(/Website của tôi/)
  const password = (await screen.findByLabelText(/^Mật khẩu ứng dụng/)) as HTMLInputElement
  expect([password.type, password.value]).toEqual(['password', ''])
})

test('every field and button of every part has a name', async () => {
  render(<App />)
  const named = (where: string, within: Pick<typeof screen, 'queryAllByRole'>) => {
    for (const role of ['button', 'textbox', 'combobox', 'checkbox', 'menuitem', 'tab'] as const) {
      const all = within.queryAllByRole(role).length
      expect([where, role, within.queryAllByRole(role, { name: /\S/ }).length]).toEqual([where, role, all])
    }
  }
  for (const part of [/Đăng bài/, /Tìm cuộc trò chuyện/, /Directory/, /Theo dõi link/, /Website của tôi/]) {
    await go(part)
    await waitFor(() => expect(screen.queryByRole('status', { name: /Đang tải/ })).toBeNull())
    named(String(part), screen)
  }
  await user.click(await accountButton())
  named('menu', screen)
  await user.keyboard('{Escape}')
  const settings = await openSettings(user)
  for (const tab of ['Tài khoản', 'Giao diện', 'Tài khoản đăng bài', 'Quyền riêng tư', 'Cập nhật']) {
    await user.click(settings.getByRole('tab', { name: tab }))
    await waitFor(() => expect(settings.queryByRole('status', { name: /Đang tải/ })).toBeNull())
    named(tab, settings)
  }
})

test('pasted lines become links', () => {
  expect(readLines('https://a.example/1\n\n https://b.example/2 ; https://me.example/x ; forum, ký tên \nhttps://c.example\thttps://me.example/y', 'https://me.example')).toEqual([
    { source: 'https://a.example/1', target: 'https://me.example', note: '' },
    { source: 'https://b.example/2', target: 'https://me.example/x', note: 'forum, ký tên' },
    { source: 'https://c.example', target: 'https://me.example/y', note: '' },
  ])
})

test('names are found without accents', () => {
  expect(plain(' Đồ Uống Việt ')).toBe('do uong viet')
})
