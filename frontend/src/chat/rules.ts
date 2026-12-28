import { useState } from 'react'
import { useAccount } from '../account/Account'
import { api } from '../api'
import { useLoad } from '../hooks'
import { useFlash } from '../ui/basics'

/** What the person wants in every text for the website the app works for. */
export function useHouseRules() {
  const { site } = useAccount()
  const kept = useLoad(api.assistants.Rules, site.id)
  const [typed, setTyped] = useState<string>()
  const [saved, flash] = useFlash()
  const changed = typed !== undefined && typed.trim() !== kept.data
  const keep = async () => {
    if (!changed) return
    await api.assistants.SaveRules(typed)
    await kept.reload()
    setTyped(undefined)
    flash()
  }
  return { value: typed ?? kept.data ?? '', ready: kept.data !== undefined, error: kept.error, setTyped, changed, saved, keep }
}
