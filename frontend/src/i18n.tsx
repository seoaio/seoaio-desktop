import { createContext, use, useMemo, type ReactNode } from 'react'
import en from './messages/en.json'
import vi from './messages/vi.json'

export type Language = 'vi' | 'en'
export type MessageKey = keyof typeof vi

const messages: Record<Language, Record<MessageKey, string>> = { vi, en }

export interface I18n {
  language: Language
  t: (key: MessageKey, ...args: unknown[]) => string
  /** For keys that are put together from data, such as error codes. */
  has: (key: string) => key is MessageKey
  date: (iso: string) => string
  dateTime: (iso: string) => string
  country: (code: string) => string
  languageName: (code: string) => string
}

export function createI18n(language: Language): I18n {
  const own = messages[language]
  const day = new Intl.DateTimeFormat(language, { dateStyle: 'medium' })
  const time = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' })
  const regions = new Intl.DisplayNames([language], { type: 'region' })
  const languages = new Intl.DisplayNames([language], { type: 'language' })
  return {
    language,
    t: (key, ...args) => own[key].replace(/\{(\d)\}/g, (_, i: string) => String(args[Number(i)] ?? '')),
    has: (key): key is MessageKey => Object.hasOwn(own, key),
    date: (iso) => day.format(new Date(iso)),
    dateTime: (iso) => time.format(new Date(iso)),
    country: (code) => (code === 'INT' ? own['dirs.international'] : (regions.of(code) ?? code)),
    languageName: (code) => languages.of(code) ?? code,
  }
}

const Context = createContext<I18n>(createI18n('vi'))

export function I18nProvider({ language, children }: { language: Language; children: ReactNode }) {
  const value = useMemo(() => createI18n(language), [language])
  return <Context value={value}>{children}</Context>
}

export const useI18n = () => use(Context)
