import { ExternalLink, LogIn, RotateCw } from 'lucide-react'
import { useEffect } from 'react'
import { api, type assistant } from '../api'
import { useAction, useLoad } from '../hooks'
import { useI18n } from '../i18n'
import { ToolLogo } from './ToolLogo'
import { Badge, Button, Card, CopyButton, FaultNotice, Loading, Notice, Select } from '../ui/basics'

export type ToolId = assistant.Tool['id']

/** The AI tools the app can start, in the order they are offered. */
export const toolNames: Record<ToolId, string> = { claude: 'Claude Code', cursor: 'Cursor', antigravity: 'Antigravity' }
export const toolIds = Object.keys(toolNames) as ToolId[]

/** Whether a tool can be asked to write. One that does not say who is signed in is tried. */
export const usable = (tool: assistant.Tool | undefined) => tool?.state === 'ready' || tool?.state === 'unknown'

const tones = { ready: 'good', signed_out: 'warn', missing: 'plain', unknown: 'warn' } as const

/**
 * One tool: whether it is here, who is signed in, and what to do about it. The sign-in is the
 * tool's own; it opens the browser and the app waits until the tool says it is done.
 */
export function ToolStatus({ tool, onChange }: { tool: assistant.Tool; onChange: () => Promise<void> }) {
  const { t } = useI18n()
  const signIn = useAction(async () => {
    await api.assistants.SignIn(tool.id)
    await onChange()
  })
  const check = useAction(onChange)
  const install = useAction(() => api.app.Open(tool.page))
  const choose = useAction(async (dir: string) => {
    await api.assistants.ChooseProfile(tool.id, dir)
    await onChange()
  })
  // Whoever leaves no longer waits for the browser.
  const waiting = signIn.busy
  useEffect(() => {
    if (!waiting) return
    return () => void api.assistants.CancelSignIn()
  }, [waiting])
  const fault = signIn.error?.code === 'assistant.stopped' ? undefined : signIn.error
  return (
    <section aria-label={tool.name} className="space-y-3 rounded-md border border-line p-3">
      <div className="flex flex-wrap items-center gap-2">
        <ToolLogo id={tool.id} className="size-5" />
        <h3 className="font-semibold">{tool.name}</h3>
        <Badge tone={tones[tool.state]}>{t(`assist.state.${tool.state}`)}</Badge>
        <span className="min-w-0 flex-1 truncate text-[13px] text-soft">{[tool.account, tool.plan].filter(Boolean).join(' · ')}</span>
        {tool.state === 'missing' ? (
          <Button small icon={ExternalLink} onClick={() => void install.run()}>
            {t('assist.install')}
          </Button>
        ) : (
          !waiting && (
            <Button small kind={tool.state === 'signed_out' ? 'primary' : 'secondary'} icon={LogIn} onClick={() => void signIn.run()}>
              {tool.state === 'signed_out' ? t('assist.sign_in', tool.name) : t('assist.switch')}
            </Button>
          )
        )}
        <Button small icon={RotateCw} busy={check.busy} disabled={waiting} onClick={() => void check.run()}>
          {t('assist.check')}
        </Button>
      </div>
      {tool.switched && <Notice tone="warn">{t('assist.switched', 'cursor-agent update --channel cursor')}</Notice>}
      {tool.profiles.length > 1 && (
        <Select label={t('assist.profile')} hint={t('assist.profile_hint')} value={tool.profile} disabled={choose.busy || waiting} onChange={(e) => void choose.run(e.target.value)}>
          {tool.profiles.map((p) => (
            <option key={p.dir} value={p.dir}>
              {p.name || t('assist.profile_usual')}
            </option>
          ))}
        </Select>
      )}
      {waiting && (
        <Notice
          action={
            <Button small onClick={() => void api.assistants.CancelSignIn()}>
              {t('do.cancel')}
            </Button>
          }
        >
          {t('assist.waiting', tool.name)}
        </Notice>
      )}
      <FaultNotice fault={fault ?? choose.error ?? install.error} />
      {(waiting || fault) && (
        <div className="flex flex-wrap items-center gap-2 text-[13px] text-soft">
          <span className="basis-full">{t('assist.by_hand')}</span>
          <code className="min-w-0 flex-1 rounded-sm bg-plane px-2 py-1 font-mono break-all">{tool.command}</code>
          <CopyButton text={tool.command} what={t('assist.command')} />
        </div>
      )}
    </section>
  )
}

/** What the person has to know about the chosen tool before it writes: it is ready, or what is missing. */
export function ToolNote({ id, tools }: { id: ToolId; tools: ReturnType<typeof useTools> }) {
  const { t } = useI18n()
  const tool = tools.data?.tools.find((x) => x.id === id)
  if (tools.error) return <FaultNotice fault={tools.error} retry={() => void tools.reload()} />
  if (!tool) return <Loading>{t('assist.checking')}</Loading>
  if (!usable(tool)) return <ToolStatus tool={tool} onChange={tools.reload} />
  return (
    <>
      <p className="text-[13px] text-soft">
        {t('assist.where', tool.name)}
        {tool.account && ` ${t('assist.using', tool.account)}`}
      </p>
      {tool.switched && <Notice tone="warn">{t('assist.switched', 'cursor-agent update --channel cursor')}</Notice>}
    </>
  )
}

/** Asks the tools on this computer who is signed in; only while wanted. */
export const useTools = (wanted = true) => useLoad(async () => (wanted ? api.assistants.List() : undefined), wanted)

/** The tools, in the settings. */
export function AssistantsCard() {
  const { t } = useI18n()
  const tools = useTools()
  return (
    <Card title={t('assist.title')} hint={t('assist.hint')}>
      <FaultNotice fault={tools.error} retry={() => void tools.reload()} />
      {!tools.data && !tools.error && <Loading>{t('assist.checking')}</Loading>}
      <div className="space-y-3">
        {tools.data?.tools.map((tool) => (
          <ToolStatus key={tool.id} tool={tool} onChange={tools.reload} />
        ))}
      </div>
    </Card>
  )
}
