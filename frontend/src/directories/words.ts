import type { register } from '../api'
import { useI18n } from '../i18n'

/** The lines the browser of SEOAIO shows on the page of a place, in the language of the app. */
export function useRegisterWords(): (signIn: boolean) => register.Words {
  const { t } = useI18n()
  return (signIn) => ({
    filled: t('register.panel_filled'),
    missing: t('register.panel_missing'),
    check: t(signIn ? 'register.panel_check_in' : 'register.panel_check'),
    find: t(signIn ? 'register.panel_find_in' : 'register.panel_find'),
    none: t(signIn ? 'register.panel_none_in' : 'register.panel_none'),
    other: t('register.panel_other'),
    sending: t('register.panel_sending'),
    stop: t('register.panel_stop'),
    stopped: t('register.panel_stopped'),
    wait: t('register.panel_wait'),
    captcha: t('register.panel_captcha'),
    hand: t('register.panel_hand'),
    refused: t('register.panel_refused'),
    done: t('register.panel_done'),
  })
}

/** What to say once a place opened: who sends the form, and which one it is. */
export const openedText = (signIn: boolean, auto: boolean) => (auto ? 'register.opened_auto' : signIn ? 'register.opened_in' : 'register.opened')
