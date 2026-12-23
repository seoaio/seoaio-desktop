import { ChevronsUpDown, CircleHelp, Coins, Languages, LogOut, RefreshCw, Settings as Gear, WifiOff } from 'lucide-react'
import { useState } from 'react'
import { api, toFault, type Fault, type settings } from '../api'
import { useI18n } from '../i18n'
import { useSignOut, webPage } from '../settings/SeoaioCard'
import { useShell } from '../shell'
import { FaultNotice, shortAddress, useFaultText } from '../ui/basics'
import { MenuButton, type MenuEntry } from '../ui/menu'
import { usePlanName } from '../directories/AccountsDialog'
import { useAccount } from './Account'

/** Where people report a problem with the app. */
export const issues = 'https://github.com/seoaio/seoaio-desktop/issues'

/** The shortcut of the settings, as the system writes it. */
export const settingsKey = () => (navigator.userAgent.includes('Mac') ? '⌘,' : 'Ctrl+,')

/**
 * The account at the foot of the side bar: the workspace and its credits. It opens a menu with the
 * settings, the language, help and signing out.
 */
export function AccountMenu({ settings: s, onSettings }: { settings: settings.Settings; onSettings: (s: settings.Settings) => void }) {
  const { t, language } = useI18n()
  const text = useFaultText()
  const { overview, reload } = useAccount()
  const shell = useShell()
  const signOut = useSignOut()
  // Every choice runs, even right after another one; the last failure is shown.
  const [fault, setFault] = useState<Fault>()
  const run = (work: () => Promise<unknown>) => {
    setFault(undefined)
    work().catch((e: unknown) => setFault(toFault(e)))
  }
  const browse = (address: string) => run(() => api.app.Open(address))
  const account = overview.account
  const credits = overview.credits
  const online = credits !== null && credits !== undefined
  const name = account.workspaceName || shortAddress(account.server)
  const plan = usePlanName()

  const entries: MenuEntry[] = [
    { label: t('menu.settings'), icon: Gear, end: settingsKey(), onSelect: () => shell.settings('account') },
    { label: t('menu.credits'), icon: Coins, end: online ? credits.toLocaleString(language) : '—', onSelect: () => shell.settings('account') },
    { label: t('menu.reload'), icon: RefreshCw, onSelect: () => void reload() },
    {
      label: t('settings.language'),
      icon: Languages,
      items: (
        [
          ['vi', 'Tiếng Việt'],
          ['en', 'English'],
        ] as const
      ).map(([value, label]) => ({
        label,
        checked: s.language === value,
        onSelect: () => run(() => api.app.SaveSettings({ ...s, language: value }).then(() => onSettings({ ...s, language: value }))),
      })),
    },
    {
      label: t('menu.help'),
      icon: CircleHelp,
      items: [
        { label: t('menu.open_web'), onSelect: () => browse(webPage(account.server, account.workspaceId, language)) },
        { label: t('update.check'), onSelect: () => shell.settings('update') },
        { label: t('menu.report'), onSelect: () => browse(issues) },
      ],
    },
    null,
    { label: t('seoaio.sign_out'), icon: LogOut, onSelect: signOut.ask },
  ]

  return (
    <div className="mt-auto space-y-2 pt-4">
      <FaultNotice fault={fault} />
      <MenuButton
        label={t('menu.account')}
        entries={entries}
        header={
          <div className="px-2.5 pt-1.5 pb-2 text-[13px]">
            <p className="truncate text-faint" title={account.server}>
              {shortAddress(account.server)}
            </p>
            {!online && (
              <p className="mt-1 flex items-start gap-1.5 leading-snug text-warn-text">
                <WifiOff aria-hidden className="mt-0.5 size-3.5 shrink-0" />
                <span>{overview.problem ? text({ code: overview.problem, args: [] }) : t('account.offline')}</span>
              </p>
            )}
          </div>
        }
        className="flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left transition hover:bg-page aria-expanded:bg-page"
      >
        <span aria-hidden className="flex size-8 shrink-0 items-center justify-center rounded-full bg-accent text-[13px] font-semibold text-page">
          {initial(name)}
        </span>
        <span className="min-w-0 flex-1 leading-tight">
          <span className="block truncate font-medium">{name}</span>
          {online ? (
            <span className="flex gap-1 text-[12px] text-faint">
              <span className="truncate">{t('account.credits', credits.toLocaleString(language))}</span>
              <span className="shrink-0">· {plan}</span>
            </span>
          ) : (
            <span className="flex items-center gap-1 text-[12px] text-warn-text">
              <WifiOff aria-hidden className="size-3 shrink-0" />
              <span className="truncate">{t('account.offline_short')}</span>
            </span>
          )}
        </span>
        <ChevronsUpDown aria-hidden className="size-4 shrink-0 text-faint" />
      </MenuButton>
      {signOut.dialog}
    </div>
  )
}

/** The first letter of a name, for the round badge. */
export function initial(name: string): string {
  const letter = [...name.trim()].find((c) => /\p{L}|\p{N}/u.test(c))
  return (letter ?? '?').toLocaleUpperCase()
}
