import { render, screen, waitFor, within } from '@testing-library/react'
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
const go = async (name: RegExp) => user.click(within(await screen.findByRole('navigation')).getByRole('button', { name }))
const called = (name: string) => mock.calls.filter((c) => c.name === name)

const openPlace = async (search: string, name: string) => {
  await go(/Directory/)
  const box = await screen.findByLabelText('Tìm directory')
  await user.clear(box)
  await user.type(box, search)
  await user.click(await screen.findByRole('button', { name: `Đăng bài: ${name}` }))
  return within(await screen.findByRole('dialog', { name: `Đăng bài lên ${name}` }))
}

test('a post goes to a place only as the person reviewed it, with a key that stays on this computer', async () => {
  render(<App />)
  let dialog = await openPlace('dev community', 'DEV Community')

  // The key is checked by the place; a wrong one is said so.
  const form = within(await dialog.findByRole('form', { name: 'Kết nối tài khoản DEV' }))
  expect(form.getByRole('button', { name: 'Lấy khóa ở dev.to' })).toBeTruthy()
  await user.type(form.getByLabelText('Khóa API'), 'wrong')
  await user.click(form.getByRole('button', { name: 'Kết nối' }))
  await form.findByText('Nơi đăng không nhận khóa hoặc mật khẩu. Kết nối lại tài khoản.')
  await user.clear(form.getByLabelText('Khóa API'))
  await user.type(form.getByLabelText('Khóa API'), 'dev-key-123')
  await user.click(form.getByRole('button', { name: 'Kết nối' }))
  await dialog.findByText('Đăng bằng tài khoản doigio trên dev.to.')
  expect(called('Publish.Connect')[1]?.args).toEqual(['dev-community', { username: '', secret: 'dev-key-123', appKey: '', appSecret: '' }])

  // Without a text for this place, the person takes the post itself, and edits it.
  await dialog.findByText('Chưa có bài cho nơi này. Dùng bài gốc như đang có, hoặc nhờ AI viết lại cho hợp nơi này.')
  expect(dialog.queryByRole('button', { name: 'Xem lại trước khi đăng' })).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Dùng bài gốc' }))
  const body = (await dialog.findByLabelText('Nội dung · Markdown')) as HTMLTextAreaElement
  expect(called('SEOAIO.OwnDraft')[0]?.args).toEqual(['dev-community', 'p1'])
  expect((dialog.getByLabelText('Tiêu đề') as HTMLInputElement).value).toBe(mock.data.posts[0]!.title)
  await user.type(body, ' Cảm ơn đã đọc.')
  await dialog.findByText('Đã sửa. Thay đổi được lưu khi bấm Xem lại.')

  // The review keeps the edit first, then shows exactly what goes, and where.
  expect(called('Publish.Send')).toHaveLength(0)
  await user.click(dialog.getByRole('button', { name: 'Xem lại trước khi đăng' }))
  const review = within(await dialog.findByRole('region', { name: 'Sẽ gửi đúng nội dung này' }))
  expect(called('SEOAIO.EditDraft')[0]?.args.slice(0, 2)).toEqual(['dev-community', 'p1'])
  expect(called('SEOAIO.EditDraft')[0]?.args[3]).toMatch(/Cảm ơn đã đọc\.$/)
  expect(review.getByText('https://dev.to')).toBeTruthy()
  expect(review.getByText('doigio')).toBeTruthy()
  expect(review.getByText('cà phê, V60, pha chế')).toBeTruthy()
  expect(review.getByText(/Cảm ơn đã đọc\.$/)).toBeTruthy()

  // A change after the review takes the review away.
  await user.type(body, '!')
  expect(dialog.queryByRole('button', { name: 'Đăng lên DEV Community' })).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Xem lại trước khi đăng' }))
  await user.click(await dialog.findByRole('button', { name: 'Đăng lên DEV Community' }))
  await dialog.findByText('Đã đăng lên DEV Community.')
  const sent = called('Publish.Send')
  expect(sent).toHaveLength(1)
  expect(sent[0]?.args.slice(1)).toEqual(['dev-community', 'p1', ''])
  const url = mock.data.publications[0]!.url
  expect(dialog.getByText(url)).toBeTruthy()
  await user.click(dialog.getByRole('button', { name: 'Copy địa chỉ' }))
  expect(mock.copied).toContain(url)
  expect(within(await dialog.findByRole('region', { name: 'Đã đăng ở đây' })).getByText('Đã đăng')).toBeTruthy()

  // The place is marked as sent, from today.
  await user.click(dialog.getAllByRole('button', { name: 'Đóng' }).at(-1)!)
  await waitFor(() => expect((screen.getByLabelText('Trạng thái của DEV Community') as HTMLSelectElement).value).toBe('sent'))
  expect(screen.getByLabelText('Trạng thái của DEV Community').title).toMatch(/^Từ ngày /)

  // Posting the same text again is said before it happens.
  await user.click(screen.getByRole('button', { name: 'Đăng bài: DEV Community' }))
  dialog = within(await screen.findByRole('dialog', { name: 'Đăng bài lên DEV Community' }))
  await user.click(await dialog.findByRole('button', { name: 'Xem lại trước khi đăng' }))
  await dialog.findByText(/^Bài này đã đăng ở đây lúc .+ Đăng nữa sẽ tạo thêm một bài mới\.$/)
}, 30_000)

test('a forum lets the app post through the browser, in the category its address names', async () => {
  render(<App />)
  const dialog = await openPlace('arduino', 'Arduino Forum')
  const form = within(await dialog.findByRole('form', { name: 'Kết nối tài khoản Discourse' }))
  expect(form.queryByLabelText('Đoạn mã forum hiện')).toBeNull()
  await user.click(form.getByRole('button', { name: 'Mở trang cấp quyền' }))
  expect(called('Publish.Ask')[0]?.args).toEqual(['arduino-forum'])
  await user.type(await form.findByLabelText('Đoạn mã forum hiện'), 'ngắn')
  await user.click(form.getByRole('button', { name: 'Kết nối' }))
  await form.findByText(/^Đoạn mã dán vào không đúng\./)
  await user.type(form.getByLabelText('Đoạn mã forum hiện'), 'Qk9YGq3W1d8mZp0fT2sLx7bE4vN6hJ')
  await user.click(form.getByRole('button', { name: 'Kết nối' }))
  await dialog.findByText('Đăng bằng tài khoản doigio trên forum.arduino.cc.')

  const category = (await dialog.findByLabelText('Chuyên mục')) as HTMLSelectElement
  expect(category.value).toBe('5')
  expect(category.selectedOptions[0]?.text).toBe('Showcase')
  await user.selectOptions(category, '12')
  await user.click(await dialog.findByRole('button', { name: 'Dùng bài gốc' }))
  await user.click(await dialog.findByRole('button', { name: 'Xem lại trước khi đăng' }))
  const review = within(await dialog.findByRole('region', { name: 'Sẽ gửi đúng nội dung này' }))
  expect(review.getByText('Community › Projects')).toBeTruthy()
  await user.click(dialog.getByRole('button', { name: 'Đăng lên Arduino Forum' }))
  await dialog.findByText('Arduino Forum đã nhận bài; bài đang chờ người quản lý duyệt.')
  expect(called('Publish.Send')[0]?.args.slice(1)).toEqual(['arduino-forum', 'p1', '12'])
  expect(within(await dialog.findByRole('region', { name: 'Đã đăng ở đây' })).getByText('Chờ duyệt')).toBeTruthy()
}, 30_000)

test('an anonymous page needs no account, and an unclear answer is not taken for a post', async () => {
  render(<App />)
  const dialog = await openPlace('rentry', 'Rentry')
  await dialog.findByText('Rentry không cần tài khoản: bài được đăng ẩn danh, ai có địa chỉ cũng xem được.')
  expect(dialog.queryByRole('form')).toBeNull()
  await user.click(await dialog.findByRole('button', { name: 'Dùng bài gốc' }))
  await user.click(await dialog.findByRole('button', { name: 'Xem lại trước khi đăng' }))
  const review = within(await dialog.findByRole('region', { name: 'Sẽ gửi đúng nội dung này' }))
  expect(review.getByText('Ẩn danh')).toBeTruthy()

  mock.failNext('Publish.Send', 'publish.unsure')
  await user.click(dialog.getByRole('button', { name: 'Đăng lên Rentry' }))
  await dialog.findByText('Đã gửi nhưng nơi đăng không trả lời rõ ràng. Bài có thể đã lên. Vào trang kiểm tra trước khi gửi lại.')
  expect(dialog.queryByRole('button', { name: 'Đăng lên Rentry' })).toBeNull()

  await user.click(dialog.getByRole('button', { name: 'Xem lại trước khi đăng' }))
  await user.click(await dialog.findByRole('button', { name: 'Đăng lên Rentry' }))
  await dialog.findByText('Mã sửa bài: k8Fq2mXa. Giữ mã này nếu muốn sửa hoặc xoá bài sau này.')
  await user.click(dialog.getByRole('button', { name: 'Copy mã' }))
  expect(mock.copied).toContain('k8Fq2mXa')
}, 30_000)

test('only places with an API offer to post, and accounts can be disconnected in Settings', async () => {
  mock.data.accounts = [{ id: 'a1', kind: 'devto', host: 'dev.to', name: 'doigio', targets: [], createdAt: '2026-12-20T08:00:00Z' }]
  render(<App />)
  await go(/Directory/)
  // The rarer filters wait behind one button.
  expect(screen.queryByLabelText('Cách đăng')).toBeNull()
  await user.click(await screen.findByRole('button', { name: 'Bộ lọc' }))
  const how = (await screen.findByLabelText('Cách đăng')) as HTMLSelectElement
  const api = [...how.options].find((o) => o.value === 'api')!
  expect(api.text).toMatch(/^Đăng qua API \(\d+\)$/)
  await user.type(await screen.findByLabelText('Tìm directory'), 'kteam')
  await screen.findByRole('button', { name: 'AI viết bài: How Kteam' })
  expect(screen.queryByRole('button', { name: 'Đăng bài: How Kteam' })).toBeNull()
  await user.selectOptions(how, 'api')
  await screen.findByText('Không có directory nào khớp bộ lọc.')
  expect(screen.getByRole('button', { name: 'Bộ lọc (1)' })).toBeTruthy()

  const settings = await openSettings(user, 'Tài khoản đăng bài')
  const card = within(settings.getByRole('region', { name: 'Tài khoản đăng bài' }))
  expect(await card.findByText(/^DEV · dev\.to · kết nối/)).toBeTruthy()
  await user.click(card.getByRole('button', { name: 'Ngắt kết nối: doigio (dev.to)' }))
  const ask = within(await screen.findByRole('dialog', { name: 'Ngắt kết nối doigio?' }))
  await user.click(ask.getByRole('button', { name: 'Ngắt kết nối' }))
  await card.findByText('Chưa kết nối tài khoản nào. Bấm Đăng bài ở một nơi trong trang Directory để kết nối.')
  expect(called('Publish.Disconnect')[0]?.args).toEqual(['a1'])
})
