import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { install, type Mock } from './mock/install'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const go = async (name: RegExp) => user.click(within(await screen.findByRole('navigation')).getByRole('button', { name }))
const called = (name: string) => mock.calls.filter((c) => c.name === name)

const openKteam = async () => {
  await user.click(await screen.findByRole('button', { name: 'AI viết bài: How Kteam' }))
  return within(await screen.findByRole('dialog', { name: 'AI viết bài cho How Kteam' }))
}

test('the AI writes a post for one place only after the price was shown and the person clicked', async () => {
  mock.data.credits = 20_000
  render(<App />)
  await go(/Directory/)
  await user.type(await screen.findByLabelText('Tìm directory'), 'kteam')
  let dialog = await openKteam()
  expect(dialog.getByText('How Kteam · Hỏi đáp · Tiếng Việt · Markdown · tối đa 3.000 ký tự')).toBeTruthy()
  expect(((await dialog.findByLabelText('Bài gốc')) as HTMLSelectElement).value).toBe('p1')
  await user.type(dialog.getByLabelText(/^Mong muốn thêm/), 'Giọng thân mật')
  expect(called('SEOAIO.ReviewDraft')).toHaveLength(0)
  expect(dialog.getByText('SEOAIO đọc bài để tính chi phí. Chưa viết gì và chưa trừ credit.')).toBeTruthy()

  // The price says what it can cost at most; changing the wish asks for a new price.
  await user.click(dialog.getByRole('button', { name: 'Xem chi phí' }))
  const title = mock.data.posts[0]!.title
  await dialog.findByText(`Khoảng ${(600 + [...title].length).toLocaleString('vi')} credit, tối đa 3.300 credit.`)
  expect(called('SEOAIO.ReviewDraft')[0]?.args).toEqual(['how-kteam', 'p1', 'Giọng thân mật'])
  expect(dialog.getByText('Số dư hiện tại: 20.000 credit.')).toBeTruthy()
  await user.type(dialog.getByLabelText(/^Mong muốn thêm/), '!')
  expect(dialog.queryByRole('button', { name: /^Viết bằng AI/ })).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Xem chi phí' }))

  // A refusal spends the token: the person looks at the price again.
  mock.failNext('SEOAIO.WriteDraft', 'seoaio.refused', '402', 'Không đủ credit.')
  await user.click(await dialog.findByRole('button', { name: 'Viết bằng AI (tối đa 3.300 credit)' }))
  await dialog.findByText('SEOAIO từ chối (mã 402). Không đủ credit.')
  await user.click(dialog.getByRole('button', { name: 'Xem chi phí' }))
  await user.click(await dialog.findByRole('button', { name: 'Viết bằng AI (tối đa 3.300 credit)' }))
  expect(called('SEOAIO.WriteDraft')[1]?.args.slice(1)).toEqual(['how-kteam', 'p1', 'Giọng thân mật!'])

  const result = within(await dialog.findByRole('region', { name: 'Bài AI đã viết' }))
  const draft = mock.data.drafts[0]!
  expect(draft.body).toContain('[hướng dẫn pha V60 có hình](https://doigio.example/pha-v60)')
  expect(result.getByText(`${draft.characters.toLocaleString('vi')} / 3.000 ký tự`)).toBeTruthy()
  expect(result.getByText(new RegExp(`Đã dùng ${draft.credits} credit`))).toBeTruthy()
  await user.click(result.getByRole('button', { name: 'Copy nội dung' }))
  expect(mock.copied).toContain(draft.body)
  // The credits of the workspace are read again.
  await screen.findByText(`${(20_000 - draft.credits).toLocaleString('vi')} credit`)

  // The post stays on this computer; writing again first shows the price again.
  await user.click(dialog.getAllByRole('button', { name: 'Đóng' }).at(-1)!)
  dialog = await openKteam()
  await dialog.findByRole('region', { name: 'Bài AI đã viết' })
  await user.click(dialog.getByRole('button', { name: 'Viết lại' }))
  await dialog.findByText('Bài mới sẽ thay bài AI đã viết trước đó cho bài gốc này.')
  expect(called('SEOAIO.WriteDraft')).toHaveLength(2)
}, 20_000) // many steps, each answered after 150 ms

test('a website without posts is told to write one first', async () => {
  render(<App />)
  await go(/Directory/)
  mock.data.posts = []
  await user.type(await screen.findByLabelText('Tìm directory'), 'kteam')
  const dialog = await openKteam()
  await dialog.findByText('Website này chưa có bài viết. Hãy soạn một bài ở trang Bài viết trước.')
  expect(dialog.queryByRole('button', { name: 'Xem chi phí' })).toBeNull()
  await waitFor(() => expect(called('SEOAIO.Drafts')).toHaveLength(1))
})

test('without credits for the most it can cost, nothing is written', async () => {
  render(<App />)
  await go(/Directory/)
  await user.type(await screen.findByLabelText('Tìm directory'), 'kteam')
  const dialog = await openKteam()
  await user.click(await dialog.findByRole('button', { name: 'Xem chi phí' }))
  await dialog.findByText('Số dư không đủ cho mức tối đa. Hãy nạp thêm credit trên SEOAIO.')
  expect((dialog.getByRole('button', { name: 'Viết bằng AI (tối đa 3.300 credit)' }) as HTMLButtonElement).disabled).toBe(true)
})
