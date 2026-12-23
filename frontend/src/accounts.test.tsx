import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { install, type Mock } from './mock/install'
import { accountButton } from './testing'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const go = async (name: RegExp) => user.click(within(await screen.findByRole('navigation')).getByRole('button', { name }))
const called = (name: string) => mock.calls.filter((c) => c.name === name)

/** Opens the accounts of the website at one place of the list. */
const openAccounts = async (search: string, name: string) => {
  await go(/Directory/)
  const box = await screen.findByLabelText('Tìm directory')
  await user.clear(box)
  await user.type(box, search)
  await user.click(await screen.findByRole('button', { name: `Tài khoản: ${name}` }))
  return within(await screen.findByRole('dialog', { name: `Tài khoản ở ${name}` }))
}

test('on the Free plan a place keeps one account; a paid plan opens more', async () => {
  render(<App />)
  expect((await accountButton()).textContent).toContain('· Free')
  const dialog = await openAccounts('trang vang', 'Trang Vàng Việt Nam')
  await dialog.findByText('doigio')
  expect(dialog.getByText('lienhe@doigio.example')).toBeTruthy()

  // The password goes from the keychain to the clipboard, never into the window.
  await user.click(dialog.getByRole('button', { name: 'Chép mật khẩu: doigio' }))
  await dialog.findByText('Đã chép')
  const password = mock.data.placeAccounts[0]!.password
  expect(mock.copied).toEqual([password])
  expect(document.body.innerHTML).not.toContain(password)

  // A second account needs a paid plan: the way there and back.
  expect(dialog.getByRole('button', { name: 'Thêm tài khoản' })).toHaveProperty('disabled', true)
  dialog.getByText(/Gói Free lưu được một tài khoản ở mỗi nơi cho mỗi website/)
  await user.click(dialog.getByRole('button', { name: 'Xem các gói' }))
  expect(called('App.Open').at(-1)?.args).toEqual(['https://seoaio.example/app/ws1/billing'])
  mock.data.plan = { code: 'growth', name: 'Growth', paid: true }
  await user.click(dialog.getByRole('button', { name: 'Kiểm tra lại' }))
  await waitFor(() => expect(dialog.getByRole('button', { name: 'Thêm tài khoản' })).toHaveProperty('disabled', false))
  expect(dialog.queryByText(/Gói Free/)).toBeNull()
  expect((await accountButton()).textContent).toContain('· Growth')

  await user.click(dialog.getByRole('button', { name: 'Thêm tài khoản' }))
  const form = within(await screen.findByRole('dialog', { name: 'Thêm tài khoản ở Trang Vàng Việt Nam' }))
  await user.type(form.getByLabelText('Tên đăng nhập'), 'doigio-2')
  await user.click(form.getByRole('button', { name: 'Lưu' }))
  const again = within(await screen.findByRole('dialog', { name: 'Tài khoản ở Trang Vàng Việt Nam' }))
  await again.findByText('doigio-2')
  expect(again.getByText(/không lưu mật khẩu/)).toBeTruthy()
  expect(again.queryByRole('button', { name: 'Chép mật khẩu: doigio-2' })).toBeNull()
  await user.click(again.getByRole('button', { name: 'Đóng' }))
  await waitFor(() => expect(screen.getByRole('button', { name: 'Tài khoản: Trang Vàng Việt Nam' }).textContent).toBe('Tài khoản (2)'))
})

test('a new account starts with the email of the profile and a strong password', async () => {
  render(<App />)
  let dialog = await openAccounts('dev community', 'DEV Community')
  await dialog.findByText(/Chưa có tài khoản nào ở nơi này/)
  await user.click(dialog.getByRole('button', { name: 'Thêm tài khoản' }))
  const form = within(await screen.findByRole('dialog', { name: 'Thêm tài khoản ở DEV Community' }))
  await waitFor(() => expect(form.getByLabelText('Email đăng ký (không bắt buộc)')).toHaveProperty('value', 'lienhe@doigio.example'))
  await user.type(form.getByLabelText('Tên đăng nhập'), 'doigio')
  await user.click(form.getByRole('button', { name: 'Tạo mật khẩu mạnh' }))
  const field = form.getByLabelText('Mật khẩu (không bắt buộc)') as HTMLInputElement
  await waitFor(() => expect(field.value).toHaveLength(20))
  expect(field.type).toBe('text')
  const made = field.value
  // The person copies it to sign up at the place.
  await user.click(form.getByRole('button', { name: 'Chép mật khẩu vừa nhập' }))
  expect(mock.copied).toEqual([made])
  await user.click(form.getByRole('button', { name: 'Ẩn mật khẩu' }))
  expect(field.type).toBe('password')
  await user.click(form.getByRole('button', { name: 'Lưu' }))

  dialog = within(await screen.findByRole('dialog', { name: 'Tài khoản ở DEV Community' }))
  await dialog.findByText('doigio')
  expect(called('Directories.SaveAccount')[0]?.args).toEqual([{ id: '', directoryId: 'dev-community', login: 'doigio', email: 'lienhe@doigio.example', note: '', password: made }])
  expect(document.body.innerHTML).not.toContain(made)
})

test('editing keeps the password, a login is saved once, and deleting asks first', async () => {
  const saved = mock.data.placeAccounts[0]!
  mock.data.plan = { code: 'growth', name: 'Growth', paid: true }
  render(<App />)
  let dialog = await openAccounts('trang vang', 'Trang Vàng Việt Nam')

  // An edit without a password keeps the one in the keychain.
  await user.click(await dialog.findByRole('button', { name: 'Sửa: doigio' }))
  let form = within(await screen.findByRole('dialog', { name: 'Sửa tài khoản ở Trang Vàng Việt Nam' }))
  expect(form.getByText('Để trống để giữ mật khẩu đã lưu.')).toBeTruthy()
  await user.type(form.getByLabelText('Ghi chú (không bắt buộc)'), 'Nhân viên đã gọi')
  await user.click(form.getByRole('button', { name: 'Lưu' }))
  dialog = within(await screen.findByRole('dialog', { name: 'Tài khoản ở Trang Vàng Việt Nam' }))
  await dialog.findByText('Nhân viên đã gọi')
  expect(called('Directories.SaveAccount')[0]?.args[0]).toMatchObject({ id: saved.id, password: '' })
  await user.click(dialog.getByRole('button', { name: 'Chép mật khẩu: doigio' }))
  await waitFor(() => expect(mock.copied).toEqual([saved.password]))

  // A login the place already has for this website is refused.
  await user.click(dialog.getByRole('button', { name: 'Thêm tài khoản' }))
  form = within(await screen.findByRole('dialog', { name: 'Thêm tài khoản ở Trang Vàng Việt Nam' }))
  await user.type(form.getByLabelText('Tên đăng nhập'), 'DOIGIO')
  await user.click(form.getByRole('button', { name: 'Lưu' }))
  await form.findByText('Tên đăng nhập này đã được lưu ở nơi này cho website.')
  await user.click(form.getByRole('button', { name: 'Hủy' }))

  // Deleting asks first and removes it from this computer.
  dialog = within(await screen.findByRole('dialog', { name: 'Tài khoản ở Trang Vàng Việt Nam' }))
  await user.click(await dialog.findByRole('button', { name: 'Xóa: doigio' }))
  const ask = within(await screen.findByRole('dialog', { name: 'Xóa tài khoản này?' }))
  expect(ask.getByText(/Tài khoản ở Trang Vàng Việt Nam vẫn còn/)).toBeTruthy()
  await user.click(ask.getByRole('button', { name: 'Xóa' }))
  await dialog.findByText(/Chưa có tài khoản nào ở nơi này/)
  expect(mock.data.placeAccounts).toEqual([])
})

test('the plan shows in the settings', async () => {
  mock.data.plan = { code: 'growth', name: 'Growth', paid: true }
  render(<App />)
  await user.click(await accountButton())
  await user.click(within(await screen.findByRole('menu', { name: 'Tài khoản' })).getByRole('menuitem', { name: /^Cài đặt/ }))
  const settings = within(await screen.findByRole('dialog', { name: 'Cài đặt' }))
  expect(settings.getByText('Growth')).toBeTruthy()
  expect(settings.getByText('· trả phí')).toBeTruthy()
})
