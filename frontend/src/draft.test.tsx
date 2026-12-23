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
const findKteam = async () => {
  render(<App />)
  await go(/Directory/)
  await user.type(await screen.findByLabelText('Tìm directory'), 'kteam')
  return openKteam()
}

test('the AI writes about the website from its profile, once the price shows and the person clicks', async () => {
  mock.data.credits = 20_000
  let dialog = await findKteam()
  expect(dialog.getByText('Tiếng Việt · Markdown · tối đa 3.000 ký tự')).toBeTruthy()
  expect(dialog.getByRole('button', { name: 'Hồ sơ website', pressed: true })).toBeTruthy()

  // The price comes by itself and costs nothing; nothing is written before the click.
  await dialog.findByText('Khoảng 1.560 credit, tối đa 3.300. Chỉ trừ phần AI thực sự viết.')
  expect(called('SEOAIO.ReviewDraft').map((c) => c.args)).toEqual([['how-kteam', '', '']])
  expect(called('SEOAIO.WriteDraft')).toHaveLength(0)

  // A wish is priced again once the person stops typing.
  await user.type(dialog.getByLabelText(/^Mong muốn thêm/), 'Giọng thân mật')
  expect(dialog.queryByRole('button', { name: /^Viết · / })).toBeNull()
  await waitFor(() => expect(called('SEOAIO.ReviewDraft').at(-1)?.args).toEqual(['how-kteam', '', 'Giọng thân mật']))

  // A refusal spends the token; it stays in sight while the next price comes.
  mock.failNext('SEOAIO.WriteDraft', 'seoaio.refused', '402', 'Không đủ credit.')
  await user.click(await dialog.findByRole('button', { name: 'Viết · tối đa 3.300 credit' }))
  await dialog.findByText('SEOAIO từ chối (mã 402). Không đủ credit.')
  await user.click(await dialog.findByRole('button', { name: 'Viết · tối đa 3.300 credit' }))
  expect(called('SEOAIO.WriteDraft')[1]?.args.slice(1)).toEqual(['how-kteam', '', 'Giọng thân mật'])

  const result = within(await dialog.findByRole('region', { name: 'Bài AI đã viết' }))
  const draft = mock.data.drafts[0]!
  expect(draft.postId).toBe('')
  expect(draft.body).toContain('Đồi Gió là xưởng rang nhỏ ở Đà Lạt')
  expect(draft.body).toContain('(https://doigio.example)')
  expect(result.getByText(`${draft.characters.toLocaleString('vi')} / 3.000 ký tự`)).toBeTruthy()
  expect(result.getByText(new RegExp(`Đã dùng ${draft.credits} credit`))).toBeTruthy()
  expect(result.getByText('Khi bạn bấm Đăng ký hộ, SEOAIO điền tiêu đề và nội dung này vào form.')).toBeTruthy()
  await user.click(result.getByRole('button', { name: 'Copy nội dung' }))
  expect(mock.copied).toContain(draft.body)
  // The credits of the workspace are read again.
  await screen.findByText(`${(20_000 - draft.credits).toLocaleString('vi')} credit`)

  // The text stays on this computer; writing again has its own price.
  await user.click(dialog.getAllByRole('button', { name: 'Đóng' }).at(-1)!)
  dialog = await openKteam()
  await dialog.findByRole('region', { name: 'Bài AI đã viết' })
  await dialog.findByRole('button', { name: 'Viết lại · tối đa 3.300 credit' })
  expect(called('SEOAIO.WriteDraft')).toHaveLength(2)
}, 20_000) // many steps, each answered after 150 ms

test('a post can be what the AI writes from; without posts the website is told so', async () => {
  mock.data.credits = 20_000
  const dialog = await findKteam()
  await dialog.findByText(/^Khoảng 1.560 credit/)
  await user.click(dialog.getByRole('button', { name: /^Bài viết/ }))
  expect(((await dialog.findByLabelText('Bài gốc')) as HTMLSelectElement).value).toBe('p1')
  const title = mock.data.posts[0]!.title
  await dialog.findByText(`Khoảng ${(600 + [...title].length).toLocaleString('vi')} credit, tối đa 3.300. Chỉ trừ phần AI thực sự viết.`)
  expect(called('SEOAIO.ReviewDraft').at(-1)?.args).toEqual(['how-kteam', 'p1', ''])
  await user.click(dialog.getByRole('button', { name: 'Viết · tối đa 3.300 credit' }))
  await dialog.findByRole('region', { name: 'Bài AI đã viết' })
  expect(mock.data.drafts[0]?.body).toContain('[hướng dẫn pha V60 có hình](https://doigio.example/pha-v60)')

  mock.data.posts = []
  await user.click(dialog.getAllByRole('button', { name: 'Đóng' }).at(-1)!)
  const again = await openKteam()
  await user.click(again.getByRole('button', { name: /^Bài viết/ }))
  await again.findByText('Chưa có bài viết nào. Soạn ở trang Bài viết, hoặc viết từ hồ sơ website.')
  expect(again.queryByRole('button', { name: /^Viết/ })).toBeNull()
}, 20_000)

test('without credits for the most it can cost, nothing is written', async () => {
  const dialog = await findKteam()
  await dialog.findByText('Số dư không đủ cho mức tối đa. Hãy nạp thêm credit trên SEOAIO.')
  expect((dialog.getByRole('button', { name: 'Viết · tối đa 3.300 credit' }) as HTMLButtonElement).disabled).toBe(true)
})

test('a profile without a description says so before anything is written', async () => {
  mock.data.profiles = {}
  const dialog = await findKteam()
  await dialog.findByText(/^Hồ sơ website chưa có mô tả/)
})
