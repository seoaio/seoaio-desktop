import { render, screen, within } from '@testing-library/react'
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

test('links go to SEOAIO only after a review and a click', async () => {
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

test('when SEOAIO no longer knows this computer, the review leads back to the sign-in screen', async () => {
  mock.failNext('SEOAIO.ReviewLinks', 'seoaio.signed_out')
  render(<App />)
  await go(/Theo dõi link/)
  await user.click(await screen.findByRole('button', { name: 'Gửi lên SEOAIO' }))
  const dialog = within(await screen.findByRole('dialog'))
  expect((await dialog.findByRole('alert')).textContent).toContain('đã bị đăng xuất')
  expect(dialog.queryByRole('button', { name: /^Gửi/ })).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Đăng nhập lại' }))
  await screen.findByRole('heading', { name: 'Đăng nhập SEOAIO để bắt đầu' })
  expect(screen.queryByRole('navigation')).toBeNull()
  expect(screen.getByText('Máy này đã bị đăng xuất khỏi SEOAIO. Hãy đăng nhập lại.')).toBeTruthy()
  expect(called('SEOAIO.SendLinks')).toHaveLength(0)
})
