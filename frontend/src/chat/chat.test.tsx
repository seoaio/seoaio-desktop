import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import type { bridge } from '../api'
import { App } from '../App'
import { install, type Mock } from '../mock/install'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const sent = () => mock.calls.filter((c) => c.name === 'Assistants.Chat').map((c) => c.args[1] as bridge.Message)
const chat = () => within(screen.getByRole('complementary', { name: 'Chat với AI' }))
const box = () => chat().getByRole('textbox', { name: 'Tin nhắn cho AI' }) as HTMLTextAreaElement
const body = () => screen.getByRole('textbox', { name: 'Nội dung' })
const title = () => screen.getByRole('textbox', { name: /^Tiêu đề/ }) as HTMLInputElement
const say = async (text: string) => {
  await waitFor(() => expect(chat().queryByText('Đang hỏi các công cụ trên máy…')).toBeNull())
  await user.type(box(), `${text}{Enter}`)
}
const quiet = () => waitFor(() => expect(chat().queryByRole('button', { name: 'Dừng' })).toBeNull(), { timeout: 4000 })

const pick = async (name: RegExp) => {
  await user.click(chat().getByRole('button', { name: /^Viết bằng/ }))
  await user.click(await chat().findByRole('menuitemradio', { name }))
}

const open = async () => {
  render(<App />)
  await user.click(within(await screen.findByRole('navigation')).getByRole('button', { name: /Đăng bài/ }))
  expect(mock.calls.some((c) => c.name === 'Assistants.List')).toBe(false) // no tool is started before it is wanted
  await user.click(await screen.findByRole('button', { name: 'Chat với AI' }))
}

test('a message writes the post, the next ones change it, and each can be taken back', async () => {
  await open()
  await say('Viết về V60')
  expect(box().value).toBe('')
  await chat().findByText('Đang xem')
  await chat().findByText(/^Đã viết vào bài/)
  expect(title().value).toBe('Bài do AI soạn')
  await waitFor(() => expect(within(body()).getByRole('heading', { name: 'Chuẩn bị' })).toBeTruthy())
  expect(sent()[0]).toMatchObject({ text: 'Viết về V60', selected: '', earlier: [], words: 0, body: '' })

  await say('Sửa mở bài')
  await chat().findByText('Đã sửa 1 đoạn')
  await waitFor(() => expect(body().textContent).toContain('Rõ hơn rồi.'))
  expect(sent()[1]!.earlier).toEqual([{ mine: true, text: 'Viết về V60' }, { mine: false, text: 'Mình đã viết bài theo yêu cầu.' }])
  expect(sent()[1]!.body).toContain('## Chuẩn bị')

  // The newest change goes first, then the one before.
  await user.click(chat().getByRole('button', { name: 'Hoàn tác' }))
  await waitFor(() => expect(body().textContent).not.toContain('Rõ hơn rồi.'))
  await user.click(chat().getByRole('button', { name: 'Hoàn tác' }))
  await waitFor(() => expect(title().value).toBe(''))
  expect(mock.calls.some((c) => c.name === 'Posts.Save')).toBe(false)
})

test('a question changes nothing, and the conversation stays when a new post is saved', async () => {
  await open()
  await user.type(title(), 'Của tôi')
  await user.click(screen.getByRole('button', { name: 'Markdown' }))
  await user.type(body(), 'Bản đầu.')
  await say('Còn thiếu gì?')
  await chat().findByText(/thời gian pha/)
  expect(chat().queryByRole('button', { name: 'Hoàn tác' })).toBeNull()
  expect((body() as HTMLTextAreaElement).value).toBe('Bản đầu.')

  await user.click(screen.getAllByRole('button', { name: 'Lưu' })[0]!)
  await waitFor(() => expect(mock.calls.some((c) => c.name === 'Posts.Save')).toBe(true))
  await waitFor(() => expect(mock.data.posts.some((p) => p.title === 'Của tôi')).toBe(true))
  chat().getByText(/thời gian pha/)
  screen.getByRole('button', { name: 'Thu nhỏ' }) // and the editor still fills the window
})

test('every answer carries the logo of the tool that gave it', async () => {
  mock.data.tools.tools[1]!.state = 'ready'
  await open()
  await say('Một?')
  await chat().findByText(/thời gian pha/)
  await pick(/^Cursor/)
  expect(chat().getByRole('button', { name: /^Viết bằng/ }).querySelector('[data-logo]')?.getAttribute('data-logo')).toBe('cursor')
  await say('Hai?')
  await waitFor(() => expect(chat().getAllByText(/thời gian pha/)).toHaveLength(2), { timeout: 4000 })
  const shown = [...chat().getByRole('log').querySelectorAll('[data-logo]')].map((x) => x.getAttribute('data-logo'))
  expect(shown).toEqual(['claude', 'cursor'])
})

test('what is selected goes along with the message', async () => {
  await open()
  await user.click(screen.getByRole('button', { name: 'Markdown' }))
  await user.type(body(), 'Một hai ba')
  await user.pointer([{ target: body(), offset: 4, keys: '[MouseLeft>]' }, { offset: 7 }, { keys: '[/MouseLeft]' }])
  await chat().findByText('Đang chọn: hai')
  await say('Sửa chỗ này')
  expect(sent()[0]).toMatchObject({ selected: 'hai' })
  expect(chat().queryByText('Đang chọn: hai')).toBeNull()
  await quiet()
})

test('a new text waits when the person typed on, and does not wipe that out', async () => {
  await open()
  await say('Viết về V60')
  await user.click(screen.getByRole('button', { name: 'Markdown' }))
  await user.type(body(), 'Tôi tự viết')
  await chat().findByText(/^Bạn đã sửa bài trong lúc AI viết/)
  expect((body() as HTMLTextAreaElement).value).toBe('Tôi tự viết')
  await user.click(chat().getByRole('button', { name: 'Đưa vào bài' }))
  expect((body() as HTMLTextAreaElement).value).toContain('Bài mới theo yêu cầu')
})

test('an answer can be stopped, and what failed can be sent again', async () => {
  await open()
  await say('x')
  await user.click(chat().getByRole('button', { name: 'Dừng' }))
  await chat().findByText('Đã dừng.', undefined, { timeout: 4000 })
  mock.failNext('Assistants.Chat', 'assistant.signed_out', 'Claude Code')
  await user.click(chat().getByRole('button', { name: 'Gửi lại' }))
  expect((await chat().findByRole('alert')).textContent).toContain('Claude Code chưa đăng nhập')
  await user.click(chat().getByRole('button', { name: 'Gửi lại' }))
  await chat().findByText(/^Đã viết vào bài/)
  expect(sent()).toHaveLength(3)
  expect(sent()[2]!.earlier).toEqual([])
})

test('length and rules of the website count for the next message', async () => {
  await open()
  await user.click(chat().getByRole('button', { name: 'Độ dài và luật viết' }))
  const rules = () => chat().getByRole('textbox', { name: /^Luật riêng của website/ }) as HTMLTextAreaElement
  await waitFor(() => expect(rules().disabled).toBe(false))
  await user.type(rules(), 'Xưng mình')
  await user.selectOptions(chat().getByRole('combobox', { name: 'Độ dài' }), 'Khoảng 2.500 từ')
  await say('x')
  await quiet()
  expect(mock.data.rules).toEqual({ s1: 'Xưng mình' })
  expect(sent()[0]).toMatchObject({ words: 2500 })
  const names = mock.calls.map((c) => c.name)
  expect(names.lastIndexOf('Assistants.SaveRules')).toBeLessThan(names.indexOf('Assistants.Chat'))
})

test('a tool nobody is signed in to offers its own sign-in, in the browser', async () => {
  await open()
  await pick(/^Cursor/)
  const cursor = within(await chat().findByRole('region', { name: 'Cursor' }))
  await user.click(cursor.getByRole('button', { name: 'Đăng nhập Cursor' }))
  await cursor.findByText(/^Đã mở trình duyệt để đăng nhập Cursor/)
  cursor.getByText('cursor-agent login')
  await waitFor(() => expect(chat().queryByRole('region', { name: 'Cursor' })).toBeNull(), { timeout: 4000 })

  await pick(/^Antigravity.*Chưa cài/)
  const missing = within(await chat().findByRole('region', { name: 'Antigravity' }))
  await user.click(missing.getByRole('button', { name: 'Cách cài' }))
  expect(mock.calls.find((c) => c.name === 'App.Open')?.args).toEqual(['https://antigravity.google/docs/cli/install'])
  await user.type(box(), 'x{Enter}')
  expect(sent()).toHaveLength(0)
})
