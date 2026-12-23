import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { install, type Mock } from './mock/install'
import { accountButton, fromMenu, openSettings } from './testing'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const go = async (name: RegExp) => user.click(within(await screen.findByRole('navigation')).getByRole('button', { name }))
const called = (name: string) => mock.calls.filter((c) => c.name === name)
const bar = async () => within((await screen.findByRole('combobox', { name: 'Website đang làm việc' })).parentElement!)
const parts = ['Posts.List', 'Talks.List', 'Directories.List', 'Links.List', 'Websites.List']

test('nothing opens before signing in, then the app works for the chosen website', async () => {
  mock = install({ signedOut: true })
  render(<App />)
  await screen.findByRole('heading', { name: 'Đăng nhập SEOAIO để bắt đầu' })
  expect(screen.queryByRole('navigation')).toBeNull()
  expect(mock.calls.filter((c) => parts.includes(c.name))).toEqual([])

  await user.click(screen.getByText(/^Địa chỉ SEOAIO/, { selector: 'summary' }))
  const address = screen.getByLabelText('Địa chỉ SEOAIO')
  await user.clear(address)
  await user.type(address, 'http://localhost:3000')
  await user.click(screen.getByRole('button', { name: 'Đăng nhập bằng trình duyệt' }))
  expect((await screen.findByRole('alert')).textContent).toContain('https://')

  await user.click(screen.getByRole('checkbox', { name: /mạng nội bộ/ }))
  await user.click(screen.getByRole('button', { name: 'Đăng nhập bằng trình duyệt' }))
  await screen.findByText(/Đã mở trình duyệt/)
  await screen.findByRole('heading', { name: 'Chọn website để làm việc' })
  expect(called('SEOAIO.SignIn').at(-1)?.args).toEqual(['http://localhost:3000', true])
  expect(screen.queryByRole('navigation')).toBeNull()

  await user.click(screen.getByRole('button', { name: /Blog pha chế/ }))
  const side = await bar()
  expect(called('SEOAIO.ChooseSite')[0]?.args).toEqual(['s2'])
  expect((side.getByRole('combobox') as HTMLSelectElement).value).toBe('s2')
  // The workspace and its credits are at the foot of the side bar.
  expect((await accountButton()).textContent).toBe('XXưởng Đồi Gió1.250 credit· Free')
})

test('signing out from the account menu lets go of unsaved text first, then goes back to the sign-in screen', async () => {
  render(<App />)
  await user.type(await screen.findByLabelText(/^Tiêu đề/), 'Bài mới')
  await fromMenu(user, /^Đăng xuất/)
  await user.click(within(await screen.findByRole('dialog', { name: /thay đổi/ })).getByRole('button', { name: 'Ở lại' }))
  expect(screen.queryByRole('dialog', { name: 'Đăng xuất khỏi SEOAIO?' })).toBeNull()
  expect((screen.getByLabelText(/^Tiêu đề/) as HTMLInputElement).value).toBe('Bài mới')

  await fromMenu(user, /^Đăng xuất/)
  await user.click(within(await screen.findByRole('dialog', { name: /thay đổi/ })).getByRole('button', { name: 'Bỏ thay đổi' }))
  const ask = within(await screen.findByRole('dialog', { name: 'Đăng xuất khỏi SEOAIO?' }))
  await user.click(ask.getByRole('button', { name: 'Đăng xuất' }))
  await screen.findByRole('heading', { name: 'Đăng nhập SEOAIO để bắt đầu' })
  expect(called('SEOAIO.SignOut')).toHaveLength(1)
})

test('signing out in Settings goes back to the sign-in screen', async () => {
  render(<App />)
  const settings = await openSettings(user)
  await user.click(settings.getByRole('button', { name: 'Đăng xuất' }))
  const ask = within(await screen.findByRole('dialog', { name: 'Đăng xuất khỏi SEOAIO?' }))
  await user.click(ask.getByRole('button', { name: 'Đăng xuất' }))
  await screen.findByRole('heading', { name: 'Đăng nhập SEOAIO để bắt đầu' })
  expect(screen.queryByRole('navigation')).toBeNull()
  expect(called('SEOAIO.SignOut')).toHaveLength(1)
})

test('a key SEOAIO has revoked leads to the sign-in screen with the reason', async () => {
  mock.failNext('SEOAIO.Overview', 'seoaio.signed_out')
  render(<App />)
  await screen.findByRole('heading', { name: 'Đăng nhập SEOAIO để bắt đầu' })
  expect(screen.getByText('Máy này đã bị đăng xuất khỏi SEOAIO. Hãy đăng nhập lại.')).toBeTruthy()
})

test('another website shows its own data, after asking about unsaved text', async () => {
  render(<App />)
  await go(/Theo dõi link/)
  await screen.findByText('amthuc.example/xuong-rang-da-lat')
  await go(/Đăng bài/)
  await user.type(await screen.findByLabelText(/^Tiêu đề/), 'Bài mới')

  await user.selectOptions((await bar()).getByRole('combobox'), 's2')
  await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Ở lại' }))
  expect(called('SEOAIO.ChooseSite')).toHaveLength(0)
  expect((screen.getByLabelText(/^Tiêu đề/) as HTMLInputElement).value).toBe('Bài mới')

  await user.selectOptions((await bar()).getByRole('combobox'), 's2')
  await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Bỏ thay đổi' }))
  await waitFor(() => expect(called('SEOAIO.ChooseSite')[0]?.args).toEqual(['s2']))
  await go(/Theo dõi link/)
  await screen.findAllByText(/Chưa theo dõi link nào/)
  expect(screen.queryByText('amthuc.example/xuong-rang-da-lat')).toBeNull()
})

test('without SEOAIO the app still opens, says so and can read again', async () => {
  mock.data.credits = null
  render(<App />)
  expect((await accountButton()).textContent).toContain('Ngoại tuyến')
  await user.click(await accountButton())
  await screen.findByText(/^Không kết nối được SEOAIO/)
  expect(within(screen.getByRole('menu', { name: 'Tài khoản' })).getByRole('menuitem', { name: /^Credit/ }).textContent).toBe('Credit—')
  mock.data.credits = 900
  await user.click(screen.getByRole('menuitem', { name: 'Tải lại credit và website' }))
  await waitFor(async () => expect((await accountButton()).textContent).toContain('900 credit'))
})

test('a workspace without websites says where to add one', async () => {
  mock.data.sites = []
  render(<App />)
  await screen.findByRole('heading', { name: 'Chưa có website nào' })
  await user.click(screen.getByRole('button', { name: 'Thêm website trên SEOAIO' }))
  expect(called('App.Open')[0]?.args).toEqual(['https://seoaio.example/app/ws1/sites/new'])
  mock.data.sites = [{ id: 's1', name: 'Cà phê Đồi Gió', domain: 'doigio.example', url: 'https://doigio.example' }]
  await user.click(screen.getByRole('button', { name: 'Tải lại' }))
  await screen.findByRole('navigation')
})

test('what was kept before moves only when asked', async () => {
  mock.data.earlier = { posts: 2, threads: 1, links: 3, websites: 1 }
  render(<App />)
  await screen.findByText(/2 bài viết, 1 cuộc trò chuyện, 3 link, hồ sơ và tiến độ directory của 1 website/)
  expect(called('SEOAIO.Adopt')).toHaveLength(0)
  await user.click(screen.getByRole('button', { name: 'Chuyển vào Cà phê Đồi Gió' }))
  await screen.findByText('Đã chuyển xong. Link và hồ sơ đi theo website có cùng tên miền; phần còn lại vào Cà phê Đồi Gió.')
  expect(called('SEOAIO.Adopt')).toHaveLength(1)
  await user.selectOptions((await bar()).getByRole('combobox'), 's2')
  await waitFor(() => expect(screen.queryByText(/Đã chuyển xong/)).toBeNull())
})
