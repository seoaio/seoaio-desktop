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

test('the app signs in to SEOAIO through the browser and signs out again', async () => {
  render(<App />)
  await go(/Cài đặt/)
  const address = await screen.findByLabelText('Địa chỉ SEOAIO')
  await user.clear(address)
  await user.type(address, 'http://localhost:3000')
  await user.click(screen.getByRole('button', { name: 'Đăng nhập bằng trình duyệt' }))
  expect((await screen.findByRole('alert')).textContent).toContain('https://')

  await user.click(screen.getByRole('checkbox', { name: /mạng nội bộ/ }))
  await user.click(screen.getByRole('button', { name: 'Đăng nhập bằng trình duyệt' }))
  await screen.findByText(/Đã mở trình duyệt/)
  await screen.findByText('Xưởng Đồi Gió')
  expect(called('SEOAIO.SignIn').at(-1)?.args).toEqual(['http://localhost:3000', true])

  await user.click(screen.getByRole('button', { name: 'Đăng xuất' }))
  const ask = within(await screen.findByRole('dialog', { name: 'Đăng xuất khỏi SEOAIO?' }))
  await user.click(ask.getByRole('button', { name: 'Đăng xuất' }))
  await screen.findByRole('button', { name: 'Đăng nhập bằng trình duyệt' })
  expect(called('SEOAIO.SignOut')).toHaveLength(1)
})

test('links go to SEOAIO only after a review and a click', async () => {
  mock.data.account = { signedIn: true, server: 'https://seoaio.example', allowLocal: false, workspaceId: 'ws1', workspaceName: 'Xưởng Đồi Gió', device: 'Máy', signedInAt: null }
  render(<App />)
  await go(/Theo dõi link/)
  await user.click(await screen.findByRole('button', { name: 'Gửi lên SEOAIO' }))
  const dialog = within(await screen.findByRole('dialog', { name: 'Xem lại rồi gửi link lên SEOAIO' }))
  await dialog.findByText('Cà phê Đồi Gió (doigio.example): 5 link')
  expect(dialog.getByText('https://seoaio.example')).toBeTruthy()
  expect(dialog.getByText('amthuc.example/xuong-rang-da-lat')).toBeTruthy()
  expect(called('SEOAIO.SendLinks')).toHaveLength(0)
  expect(document.activeElement).toBe(dialog.getByRole('button', { name: 'Hủy' }))

  await user.click(dialog.getByRole('button', { name: 'Gửi 5 link lên SEOAIO' }))
  await dialog.findByText('SEOAIO đã thêm 5 link mới vào trang Backlink, 0 link có sẵn.')
  expect(called('SEOAIO.SendLinks')).toHaveLength(1)
  expect(called('SEOAIO.SendLinks')[0]?.args).toHaveLength(1)
  expect(dialog.queryByRole('button', { name: /^Gửi/ })).toBeNull()
})

test('without an account the review says where to sign in, and nothing is sent', async () => {
  render(<App />)
  await go(/Theo dõi link/)
  await user.click(await screen.findByRole('button', { name: 'Gửi lên SEOAIO' }))
  const dialog = within(await screen.findByRole('dialog'))
  expect((await dialog.findByRole('alert')).textContent).toContain('Vào Cài đặt')
  const [cross, close] = dialog.getAllByRole('button', { name: 'Đóng' })
  expect(cross).toBeTruthy()
  await user.click(close ?? cross!)
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(called('SEOAIO.SendLinks')).toHaveLength(0)
})
