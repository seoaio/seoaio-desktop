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
const find = async (text: string) => {
  render(<App />)
  await go(/Directory/)
  await user.type(await screen.findByLabelText('Tìm directory'), text)
}

test('signing up opens the place with a new account made from the profile', async () => {
  await find('dev community')
  await user.click(await screen.findByRole('button', { name: 'Đăng ký hộ: DEV Community' }))
  await screen.findByText(/^Đã mở trong Google Chrome với tài khoản caphedoigio\. .* Tài khoản mới đã lưu, mật khẩu nằm trong keychain\.$/)
  const [place, account, signingIn, words] = called('Directories.Register')[0]!.args
  expect([place, account, signingIn]).toEqual(['dev-community', '', false])
  // The page of the place speaks the language of the app.
  expect(words).toMatchObject({ filled: 'SEOAIO đã điền {n} ô.', check: 'Xem lại, giải CAPTCHA nếu có, đánh dấu đồng ý rồi tự bấm gửi.' })
  expect(mock.data.placeAccounts.at(-1)).toMatchObject({ directoryId: 'dev-community', login: 'caphedoigio', email: 'lienhe@doigio.example', passwordSet: true })

  // Its sign-up form did not go out yet, so the button still signs up. Once it did, it signs in.
  expect(screen.getByRole('button', { name: 'Đăng ký hộ: DEV Community' })).toBeTruthy()
  mock.data.placeAccounts.at(-1)!.joined = true
  mock.emit('directories:changed', 'dev-community')
  const signIn = await screen.findByRole('button', { name: 'Đăng nhập hộ: DEV Community' })
  expect(screen.getByRole('button', { name: 'Tài khoản: DEV Community' }).textContent).toBe('1')
  await user.click(signIn)
  await screen.findByText('Đã mở trong Google Chrome với tài khoản caphedoigio. Giải CAPTCHA nếu có rồi tự bấm đăng nhập.')
  const second = called('Directories.Register')
  expect(second).toHaveLength(2)
  expect(second[1]!.args[2]).toBe(true)
  expect(second[1]!.args[3]).toMatchObject({ find: 'Bấm vào nút đăng nhập có viền xanh.' })
  expect(mock.data.placeAccounts.filter((a) => a.directoryId === 'dev-community')).toHaveLength(1)
})

test('a profile without an email has the email of the person who signed in on SEOAIO', async () => {
  mock.data.profiles = {}
  await find('dev community')
  const edit = await screen.findByRole<HTMLButtonElement>('button', { name: 'Sửa hồ sơ' })
  await waitFor(() => expect(edit.disabled).toBe(false))
  await user.click(edit)
  const dialog = within(await screen.findByRole('dialog', { name: /^Hồ sơ của/ }))
  expect(dialog.getByLabelText<HTMLInputElement>('Email').value).toBe('lan@doigio.example')
  await user.click(dialog.getByRole('button', { name: 'Hủy' }))

  await user.click(await screen.findByRole('button', { name: 'Đăng ký hộ: DEV Community' }))
  await screen.findByText(/^Đã mở trong Google Chrome/)
  expect(mock.data.placeAccounts.at(-1)).toMatchObject({ directoryId: 'dev-community', email: 'lan@doigio.example' })
})

test('without an email in the profile or from SEOAIO, nothing opens', async () => {
  mock.data.profiles = {}
  mock.data.email = ''
  await find('dev community')
  await user.click(await screen.findByRole('button', { name: 'Đăng ký hộ: DEV Community' }))
  await screen.findByText('Hồ sơ website chưa có email. Điền email trong hồ sơ rồi thử lại.')
  expect(mock.data.placeAccounts.filter((a) => a.directoryId === 'dev-community')).toEqual([])
})

test('the app sends the form itself once the person turned that on', async () => {
  await find('dev community')
  const box = screen.getByRole<HTMLInputElement>('checkbox', { name: 'Tự đồng ý điều khoản và tự bấm gửi' })
  expect(box.checked).toBe(false)
  await user.click(box)
  await waitFor(() => expect(mock.data.settings.autoSend).toBe(true))
  await user.click(await screen.findByRole('button', { name: 'Đăng ký hộ: DEV Community' }))
  await screen.findByText(/SEOAIO tự điền và gửi form/)
  expect(called('Directories.Register')[0]!.args[3]).toMatchObject({ stop: 'Dừng', captcha: 'Bạn giải CAPTCHA giúp, SEOAIO sẽ tự gửi ngay sau đó.' })
})

test('one account of several signs in from the accounts of a place', async () => {
  await find('trang vang')
  await user.click(await screen.findByRole('button', { name: 'Tài khoản: Trang Vàng Việt Nam' }))
  const dialog = within(await screen.findByRole('dialog', { name: 'Tài khoản ở Trang Vàng Việt Nam' }))
  await user.click(await dialog.findByRole('button', { name: 'Đăng nhập hộ: doigio' }))
  await dialog.findByText(/^Đã mở trong Google Chrome với tài khoản doigio\./)
  expect(called('Directories.Register')[0]?.args.slice(0, 3)).toEqual(['trang-vang', 'pa1', true])
  // An account saved before it was made at the place still signs up.
  await user.click(dialog.getByRole('button', { name: 'Đăng ký hộ: doigio' }))
  await dialog.findByText(/đánh dấu đồng ý rồi tự bấm gửi\.$/)
  expect(called('Directories.Register')[1]?.args.slice(0, 3)).toEqual(['trang-vang', 'pa1', false])
})

test('a form sent in the browser of SEOAIO shows in the list at once', async () => {
  await find('dev community')
  const state = (await screen.findByLabelText('Trạng thái của DEV Community')) as HTMLSelectElement
  expect(state.value).toBe('to_do')
  mock.data.marks['s1/dev-community'] = { state: 'sent', day: '2026-12-23' }
  mock.emit('directories:changed', 'dev-community')
  await waitFor(() => expect((screen.getByLabelText('Trạng thái của DEV Community') as HTMLSelectElement).value).toBe('sent'))
})
