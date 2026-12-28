import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from '../App'
import { install, type Mock } from '../mock/install'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const body = () => screen.getByRole('textbox', { name: 'Nội dung' })
const press = (name: string | RegExp) => user.click(screen.getByRole('button', { name }))
const saved = () => mock.calls.filter((c) => c.name === 'Posts.Save').map((c) => (c.args[0] as { body: string }).body)

/** Pastes into the editor, as jsdom cannot type there. */
const paste = (text: string) => {
  const event = new Event('paste', { bubbles: true, cancelable: true })
  Object.assign(event, { clipboardData: { getData: (type: string) => (type === 'text/plain' ? text : ''), files: [], items: [], types: ['text/plain'] } })
  act(() => void body().dispatchEvent(event))
}
const openPosts = async () => {
  render(<App />)
  await user.click(within(await screen.findByRole('navigation')).getByRole('button', { name: /Đăng bài/ }))
  await screen.findByRole('textbox', { name: 'Nội dung' })
}

test('opening a post shows its text formatted and changes nothing', async () => {
  mock.data.posts[0]!.body = 'Mở bài\nhai dòng\n\n## Mục\n\n* a\n* b'
  await openPosts()
  await user.click(screen.getByRole('button', { name: new RegExp(mock.data.posts[0]!.title) }))
  await waitFor(() => expect(within(body()).getByRole('heading', { name: 'Mục', level: 2 })).toBeTruthy())
  expect(within(body()).getAllByRole('listitem')).toHaveLength(2)
  expect(screen.queryByText(/chưa lưu/i)).toBeNull()
  await press('Markdown')
  expect((body() as HTMLTextAreaElement).value).toBe('Mở bài\nhai dòng\n\n## Mục\n\n* a\n* b')
})

test('pasted Markdown is formatted, tools work on it, and it is saved as Markdown', async () => {
  await openPosts()
  await user.type(screen.getByRole('textbox', { name: /^Tiêu đề/ }), 'Bài mới')
  paste('## Chuẩn bị\n\n| Dụng cụ | Cỡ |\n|---|---|\n| Phễu | 01 |')
  expect(within(body()).getByRole('heading', { name: 'Chuẩn bị' })).toBeTruthy()
  expect(within(body()).getByRole('table')).toBeTruthy()
  // Inside the table only the table and the letters change.
  await waitFor(() => expect((screen.getByRole('button', { name: 'Danh sách' }) as HTMLButtonElement).disabled).toBe(true))
  await press('Thêm hàng')
  await user.keyboard('{Control>}s{/Control}')
  await waitFor(() => expect(saved()).toHaveLength(1))
  expect(saved()[0]).toContain('## Chuẩn bị\n\n| Dụng cụ | Cỡ |\n| --- | --- |\n| Phễu | 01 |\n| | |')
})

test('a text with HTML is edited as Markdown only', async () => {
  await openPosts()
  await press('Markdown')
  await user.type(body(), '<iframe src="https://x.vn"></iframe> a')
  await press('Soạn thảo')
  screen.getByText(/^Bài này có HTML/)
  expect((body() as HTMLTextAreaElement).value).toBe('<iframe src="https://x.vn"></iframe> a')
  await user.clear(body())
  await press('Soạn thảo')
  expect(body().getAttribute('contenteditable')).toBe('true')
})

test('the editor fills the window with a way to save and out', async () => {
  await openPosts()
  expect(screen.getAllByRole('button', { name: 'Lưu' })).toHaveLength(1)
  await press('Toàn màn hình')
  expect(screen.getAllByRole('button', { name: 'Lưu' })).toHaveLength(2)
  await user.keyboard('{Escape}')
  screen.getByRole('button', { name: 'Toàn màn hình' })
  expect(screen.getAllByRole('button', { name: 'Lưu' })).toHaveLength(1)
})
