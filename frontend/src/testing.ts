import { screen, within } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'

/** The button of the account at the foot of the side bar, for the workspace of the mock. */
export const accountButton = () => screen.findByRole('button', { name: /^Xưởng Đồi Gió/ })

/** Opens the account menu and chooses an item of it. */
export async function fromMenu(user: UserEvent, item: RegExp) {
  await user.click(await accountButton())
  await user.click(within(await screen.findByRole('menu', { name: 'Tài khoản' })).getByRole('menuitem', { name: item }))
}

/** Opens the settings from the account menu, at a tab when one is named. */
export async function openSettings(user: UserEvent, tab?: string) {
  await fromMenu(user, /^Cài đặt/)
  const dialog = within(await screen.findByRole('dialog', { name: 'Cài đặt' }))
  if (tab) await user.click(dialog.getByRole('tab', { name: tab }))
  return dialog
}
