import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { install, type Mock } from './mock/install'

let mock: Mock
beforeEach(() => {
  mock = install()
})
const user = userEvent.setup()
const called = (name: string) => mock.calls.filter((c) => c.name === name)

async function openReview() {
  render(<App />)
  await user.click(await screen.findByRole('button', { name: /Pha V60/ }))
  const card = await screen.findByRole('article', { name: 'Blog pha chế' })
  await user.click(await within(card).findByRole('button', { name: 'Xem lại trước khi gửi' }))
  const dialog = await screen.findByRole('dialog', { name: 'Xem lại rồi gửi lên Blog pha chế' })
  await within(dialog).findByText('Gửi đến')
  return within(dialog)
}

test('the confirmation shows what is sent and where, and sends only after the click', async () => {
  const dialog = await openReview()
  expect(dialog.getByText('https://blog.phache.example/?rest_route=%2Fwp%2Fv2%2Fposts')).toBeTruthy()
  expect(dialog.getByText('Biên tập viên (bien-tap)')).toBeTruthy()
  expect(dialog.getByText('Bản nháp')).toBeTruthy()
  expect(dialog.getByText('Pha V60 tại nhà: tỉ lệ, nhiệt độ và ba lỗi hay gặp')).toBeTruthy()
  expect(dialog.getByText(/V60 \(tạo mới trên website\)/)).toBeTruthy()
  await user.click(dialog.getByRole('button', { name: 'HTML gửi đi' }))
  expect(dialog.getByLabelText('HTML gửi đi', { selector: 'pre' }).textContent).toContain('<strong>15 g cà phê cho 250 g nước</strong>')
  expect(called('Posts.Send')).toHaveLength(0)

  await user.click(dialog.getByRole('button', { name: 'Gửi lên Blog pha chế' }))
  await dialog.findByText('Đã tạo bài trên Blog pha chế.')
  expect(called('Posts.Send')).toHaveLength(1)
  expect(called('Posts.Send')[0]?.args.slice(1)).toEqual(['p1', 'w2', 'draft'])
  expect(dialog.queryByRole('button', { name: /^Gửi/ })).toBeNull()
})

test('cancel, the cross and Escape send nothing', async () => {
  const close = [
    (d: ReturnType<typeof within>) => user.click(d.getByRole('button', { name: 'Hủy' })),
    (d: ReturnType<typeof within>) => user.click(d.getByRole('button', { name: 'Đóng' })),
    // What the browser does on Escape; jsdom does not.
    () => Promise.resolve(fireEvent(screen.getByRole('dialog'), new Event('cancel', { cancelable: true }))),
  ]
  const dialog = await openReview()
  for (const [i, leave] of close.entries()) {
    if (i > 0) await user.click(within(screen.getByRole('article', { name: 'Blog pha chế' })).getByRole('button', { name: 'Xem lại trước khi gửi' }))
    const now = i > 0 ? within(await screen.findByRole('dialog')) : dialog
    await now.findByText('Gửi đến')
    await leave(now)
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  }
  expect(called('Posts.Review')).toHaveLength(3)
  expect(called('Posts.Send')).toHaveLength(0)
})

test('the safe button has the focus, so Enter alone sends nothing', async () => {
  const dialog = await openReview()
  expect(document.activeElement).toBe(dialog.getByRole('button', { name: 'Hủy' }))
  await user.keyboard('{Enter}')
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(called('Posts.Send')).toHaveLength(0)
})

test('after an error the person has to review again', async () => {
  const dialog = await openReview()
  mock.failNext('Posts.Send', 'confirm.changed')
  await user.click(dialog.getByRole('button', { name: 'Gửi lên Blog pha chế' }))
  await dialog.findByRole('alert')
  expect(dialog.queryByRole('button', { name: 'Gửi lên Blog pha chế' })).toBeNull()
  await user.click(dialog.getByRole('button', { name: 'Xem lại từ đầu' }))
  await dialog.findByRole('button', { name: 'Gửi lên Blog pha chế' })
  expect(called('Posts.Review')).toHaveLength(2)
  expect(called('Posts.Send')).toHaveLength(1)
})

test('equal texts are named before sending', async () => {
  const dialog = await openReview()
  expect(dialog.getByText(/Trùng nội dung: bài cho Blog pha chế và Trang Blogspot giống hệt nhau/)).toBeTruthy()
})

test('unsaved text cannot be reviewed, and there is one review button per website', async () => {
  render(<App />)
  await user.click(await screen.findByRole('button', { name: /Pha V60/ }))
  await screen.findByRole('article', { name: 'Blog pha chế' })
  await waitFor(() => expect(screen.getAllByRole('button', { name: 'Xem lại trước khi gửi' })).toHaveLength(2)) // two WordPress sites
  await user.type(screen.getByLabelText(/^Tiêu đề/), ' mới')
  await screen.findByText('Lưu bài để gửi hoặc copy nội dung mới nhất.')
  for (const b of screen.queryAllByRole('button', { name: 'Xem lại trước khi gửi' })) expect((b as HTMLButtonElement).disabled).toBe(true)
  expect(called('Posts.Review')).toHaveLength(0)
})
