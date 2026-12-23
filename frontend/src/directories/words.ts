import type { register } from '../api'
import { useI18n } from '../i18n'

/** The lines the browser of SEOAIO shows on the page of a place, in the language of the app. */
export function useRegisterWords(): register.Words {
  const { t } = useI18n()
  return {
    filled: t('register.panel_filled'),
    missing: t('register.panel_missing'),
    check: t('register.panel_check'),
    find: t('register.panel_find'),
    none: t('register.panel_none'),
  }
}
