import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { install, type Mock } from './mock/install'
import { openSettings } from './testing'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const called = (name: string) => mock.calls.filter((c) => c.name === name)
const newer = (required: boolean, installable = false) => {
  mock.data.release = {
    ...mock.data.release,
    latest: '1.1.0',
    newer: true,
    required,
    installable,
    notes: required ? 'Đăng nhập trước khi dùng. [bắt buộc]' : 'Sửa lỗi nhỏ.',
    published: '2026-12-23T08:00:00Z',
  }
}

test('the app asks for a new version once when it starts, and says nothing when there is none', async () => {
  render(<App />)
  await screen.findByRole('navigation')
  await waitFor(() => expect(called('App.CheckUpdate')).toHaveLength(1))
  expect(screen.queryByText(/Đã có SEOAIO Desktop/)).toBeNull()
  expect(screen.queryByRole('alertdialog')).toBeNull()
})

test('a newer version is offered and can wait', async () => {
  newer(false)
  render(<App />)
  const banner = await screen.findByText('Đã có SEOAIO Desktop 1.1.0. Bạn đang dùng 1.0.1.')
  const notice = within(banner.closest('[role=status]') as HTMLElement)
  await user.click(notice.getByRole('button', { name: 'Tải bản mới' }))
  expect(called('App.Open').at(-1)?.args).toEqual([mock.data.release.download])
  await user.click(notice.getByRole('button', { name: 'Để sau' }))
  expect(screen.queryByText(/Đã có SEOAIO Desktop/)).toBeNull()
  // The rest of the app works as before.
  await openSettings(user)
  expect(called('App.CheckUpdate')).toHaveLength(1)
})

test('a required version closes the app until it is installed', async () => {
  newer(true)
  render(<App />)
  const gate = await screen.findByRole('alertdialog', { name: 'Cần cập nhật SEOAIO Desktop' })
  expect((gate as HTMLDialogElement).open).toBe(true)
  within(gate).getByText('Đăng nhập trước khi dùng. [bắt buộc]')
  expect(document.activeElement).toBe(within(gate).getByRole('button', { name: 'Tải bản 1.1.0' }))
  // Escape does not close it, and there is no button that would.
  fireEvent(gate, new Event('cancel', { cancelable: true }))
  expect((gate as HTMLDialogElement).open).toBe(true)
  expect(within(gate).queryByRole('button', { name: /Đóng|Để sau/ })).toBeNull()

  await user.click(within(gate).getByRole('button', { name: 'Xem thay đổi' }))
  expect(called('App.Open').at(-1)?.args).toEqual([mock.data.release.page])

  // Once the release is no longer required (for example the mark was a mistake), checking again opens the app.
  mock.data.release = { ...mock.data.release, required: false }
  await user.click(within(gate).getByRole('button', { name: 'Kiểm tra lại' }))
  await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
  await screen.findByText(/Đã có SEOAIO Desktop 1.1.0/)
})

test('Settings shows the version and checks on demand; a failed check at the start stays quiet', async () => {
  mock.failNext('App.CheckUpdate', 'update.unreachable')
  render(<App />)
  await screen.findByRole('navigation')
  await waitFor(() => expect(called('App.CheckUpdate')).toHaveLength(1))
  expect(screen.queryByRole('alert')).toBeNull()

  // Help leads to the same place.
  await user.click(await screen.findByRole('button', { name: /^Xưởng Đồi Gió/ }))
  await user.click(screen.getByRole('menuitem', { name: 'Trợ giúp' }))
  await user.click(screen.getByRole('menuitem', { name: 'Kiểm tra cập nhật' }))
  const settings = within(await screen.findByRole('dialog', { name: 'Cài đặt' }))
  expect(settings.getByRole('tab', { name: 'Cập nhật' }).getAttribute('aria-selected')).toBe('true')
  const card = within(settings.getByRole('heading', { name: 'Cập nhật' }).closest('section') as HTMLElement)
  await card.findByText('Phiên bản 1.0.1')
  card.getByText('Không kết nối được GitHub để hỏi hoặc tải bản mới. Kiểm tra mạng rồi thử lại.')
  await user.click(card.getByRole('button', { name: 'Kiểm tra cập nhật' }))
  await card.findByText('Bạn đang dùng bản mới nhất.')
  expect(called('App.CheckUpdate')).toHaveLength(2)
  await user.click(settings.getByRole('tab', { name: 'Quyền riêng tư' }))
  settings.getByText(/^Đến GitHub: .*khi bạn bấm Cập nhật ngay, để tải bản mới/)
})

test('"Cập nhật ngay" asks first, then installs the release, which the Go side checks again', async () => {
  newer(false, true)
  render(<App />)
  const banner = within((await screen.findByText(/Đã có SEOAIO Desktop 1.1.0/)).closest('[role=status]') as HTMLElement)
  await user.click(banner.getByRole('button', { name: 'Cập nhật ngay' }))
  const ask = within(await screen.findByRole('dialog', { name: 'Cập nhật lên bản 1.1.0?' }))
  ask.getByText(/kiểm tra chữ ký của SEOAIO, thay bản đang dùng rồi tự mở lại/)
  expect(document.activeElement).toBe(ask.getByRole('button', { name: 'Để sau' }))
  await user.click(ask.getByRole('button', { name: 'Để sau' }))
  expect(called('App.InstallUpdate')).toHaveLength(0)

  // A failure stays in the dialog; the app goes on as it was.
  mock.failNext('App.InstallUpdate', 'update.bad_signature', '1.1.0')
  await user.click(banner.getByRole('button', { name: 'Cập nhật ngay' }))
  let dialog = within(await screen.findByRole('dialog', { name: 'Cập nhật lên bản 1.1.0?' }))
  await user.click(dialog.getByRole('button', { name: 'Cập nhật và mở lại' }))
  await dialog.findByText('Gói của bản 1.1.0 không có chữ ký đúng của SEOAIO, nên không được cài. Ứng dụng vẫn giữ nguyên.')
  await user.click(dialog.getByRole('button', { name: 'Cập nhật và mở lại' }))
  await waitFor(() => expect(called('App.InstallUpdate')).toHaveLength(2))
  expect(called('App.InstallUpdate')[1]?.args).toEqual([])

  // In Settings too, and the text being written is not lost unasked.
  await user.click(dialog.getByRole('button', { name: 'Để sau' }))
  await user.type(await screen.findByLabelText(/^Tiêu đề/), 'Bài mới')
  await user.click(banner.getByRole('button', { name: 'Cập nhật ngay' }))
  const leave = within(await screen.findByRole('dialog'))
  await user.click(leave.getByRole('button', { name: 'Bỏ thay đổi' }))
  dialog = within(await screen.findByRole('dialog', { name: 'Cập nhật lên bản 1.1.0?' }))
  await user.click(dialog.getByRole('button', { name: 'Cập nhật và mở lại' }))
  await waitFor(() => expect(called('App.InstallUpdate')).toHaveLength(3))
})

test('without signed checksums the release is only offered for download', async () => {
  newer(false, false)
  render(<App />)
  const banner = within((await screen.findByText(/Đã có SEOAIO Desktop 1.1.0/)).closest('[role=status]') as HTMLElement)
  expect(banner.queryByRole('button', { name: 'Cập nhật ngay' })).toBeNull()
  banner.getByRole('button', { name: 'Tải bản mới' })
})

test('a required version can be installed from the gate', async () => {
  newer(true, true)
  render(<App />)
  const gate = within(await screen.findByRole('alertdialog', { name: 'Cần cập nhật SEOAIO Desktop' }))
  expect(document.activeElement).toBe(gate.getByRole('button', { name: 'Cập nhật ngay' }))
  gate.getByRole('button', { name: 'Tải bản 1.1.0' })
  await user.click(gate.getByRole('button', { name: 'Cập nhật ngay' }))
  const ask = within(await screen.findByRole('dialog', { name: 'Cập nhật lên bản 1.1.0?' }))
  await user.click(ask.getByRole('button', { name: 'Cập nhật và mở lại' }))
  await waitFor(() => expect(called('App.InstallUpdate')).toHaveLength(1))
})
