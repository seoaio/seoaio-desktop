import { ArrowUp, ChevronDown, ChevronRight, RotateCw, Save, SlidersHorizontal, Square, SquarePen, TextSelect, Undo2, X } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useAccount } from '../account/Account'
import { api, onWriting, toFault, type assistant, type Fault } from '../api'
import { ToolLogo } from '../assist/ToolLogo'
import { toolIds, toolNames, ToolNote, usable, useTools, type ToolId } from '../assist/tools'
import { countWords } from '../editor/markdown'
import { RichView } from '../editor/Rich'
import { useAction } from '../hooks'
import { useI18n } from '../i18n'
import { Button, FaultNotice, IconButton, Notice, Select, TextArea } from '../ui/basics'
import { MenuButton } from '../ui/menu'
import { apply, same, type Draftable } from './apply'
import { useHouseRules } from './rules'

/** One message, and for one of a tool what it did to the post. */
interface Turn {
  mine: boolean
  text: string
  by?: ToolId // the tool that answered
  selected?: string
  changes?: assistant.Change[]
  words?: number // of a whole new text
  applied?: number // how many of the changes went into the post
  missed?: number
  before?: Draftable
  after?: Draftable
  /** A new text that waits, because the person typed on while the tool wrote. */
  waiting?: assistant.Answer | undefined
}

/** The conversations about saved posts, while the app is open. */
const kept = new Map<string, Turn[]>()
export const forgetChats = () => kept.clear()

/** The lengths to choose from, in words; without one, the kind of article decides. */
const lengths = [1000, 1500, 2000, 2500, 3500, 5000]

const logo = (id: ToolId) => (props: { className?: string }) => <ToolLogo id={id} {...props} />
const logos = { claude: logo('claude'), cursor: logo('cursor'), antigravity: logo('antigravity') }

interface Props {
  /** The id of the post, empty while it was never saved. */
  id: string
  post: Draftable
  link: string
  linkText: string
  /** What is selected in the editor. */
  selected: string
  shown: boolean
  onUnselect: () => void
  onChange: (post: Draftable) => void
  onBusy: (busy: boolean) => void
  onClose: () => void
}

/**
 * The conversation beside the editor. An AI tool of the person answers, and what it changes
 * goes into the post at once; every change can be taken back, and only the person saves.
 */
export function ChatPanel({ id, post, link, linkText, selected, shown, onUnselect, onChange, onBusy, onClose }: Props) {
  const { t, language } = useI18n()
  const { site } = useAccount()
  const tools = useTools()
  const rules = useHouseRules()
  const [turns, setTurns] = useState<Turn[]>(() => kept.get(id) ?? [])
  const [text, setText] = useState('')
  const [words, setWords] = useState(0)
  const [options, setOptions] = useState(false)
  const [picked, setPicked] = useState<ToolId>()
  const [begun, setBegun] = useState<number>() // when the tool began to answer
  const [live, setLive] = useState<assistant.Writing>()
  const [problem, setProblem] = useState<Fault>()
  const box = useRef<HTMLTextAreaElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const now = useRef(post)

  const last = toolIds.find((x) => x === tools.data?.last)
  const tool = picked ?? last ?? tools.data?.tools.find((x) => x.state === 'ready')?.id ?? 'claude'
  const can = usable(tools.data?.tools.find((x) => x.id === tool))
  const busy = begun !== undefined
  const filled = post.body.trim() !== ''

  useEffect(() => {
    now.current = post
  }, [post])
  useEffect(() => {
    if (id) kept.set(id, turns)
  }, [id, turns])
  useEffect(() => onWriting(setLive), [])
  useEffect(() => {
    if (shown) box.current?.focus()
  }, [shown])
  useEffect(() => {
    onBusy(busy)
    return () => onBusy(false)
  }, [busy, onBusy])
  // Whoever leaves the post no longer waits for the answer.
  useEffect(() => {
    if (!busy) return
    return () => void api.assistants.Stop()
  }, [busy])
  // The newest message stays in sight.
  useLayoutEffect(() => {
    if (list.current) list.current.scrollTop = list.current.scrollHeight
  }, [turns, live, problem, busy])
  // The field grows with what is typed.
  useLayoutEffect(() => {
    if (!box.current) return
    box.current.style.height = 'auto'
    box.current.style.height = `${Math.min(box.current.scrollHeight, 200)}px`
  }, [text, shown])

  const put = (answer: assistant.Answer): Partial<Turn> => {
    const before = now.current
    const { post: after, missed } = apply(before, answer)
    const applied = answer.changes.length - (missed - answer.missed)
    if (same(before, after)) return { missed }
    now.current = after
    onChange(after)
    return { missed, applied, before, after }
  }

  const ask = async (message: Turn, earlier: Turn[]) => {
    setProblem(undefined)
    setLive(undefined)
    setBegun(Date.now())
    try {
      await rules.keep() // what was typed counts for this answer too
      const sent = now.current
      const answer = await api.assistants.Chat(tool, {
        text: message.text,
        selected: message.selected ?? '',
        earlier: earlier.map((x) => ({ mine: x.mine, text: x.text })),
        words,
        title: sent.title,
        body: sent.body,
        link,
        linkText,
        tags: sent.tags.split(',').map((x) => x.trim()).filter(Boolean),
      })
      const whole = answer.body !== ''
      const turn: Turn = { mine: false, by: tool, text: answer.reply || t('chat.done'), changes: answer.changes, ...(whole && { words: countWords(answer.body) }) }
      // A whole text would wipe out what the person typed in the meantime.
      const done = whole && now.current.body !== sent.body ? { waiting: answer } : put(answer)
      setTurns((all) => [...all, { ...turn, ...done }])
    } catch (e) {
      setProblem(toFault(e))
    } finally {
      setBegun(undefined)
      setLive(undefined)
    }
  }
  const send = (typed = text) => {
    if (busy || !can || !typed.trim()) return
    const message: Turn = { mine: true, text: typed.trim(), ...(selected && { selected }) }
    setTurns([...turns, message])
    setText('')
    onUnselect()
    void ask(message, turns)
  }
  const unanswered = !busy && turns.at(-1)?.mine
  const change = (i: number, part: Partial<Turn>) => setTurns((all) => all.map((x, k) => (k === i ? { ...x, ...part } : x)))
  const undo = (turn: Turn) => {
    if (!turn.before) return
    now.current = turn.before
    onChange(turn.before)
  }

  return (
    <aside aria-label={t('chat.title')} className={`${shown ? 'flex' : 'hidden'} w-[min(420px,46vw)] shrink-0 flex-col border-l border-line bg-plane`}>
      <header className="flex shrink-0 items-center gap-1 border-b border-line px-3 py-2">
        <div className="min-w-0 flex-1">
          <MenuButton
            below
            label={t('assist.tool')}
            disabled={busy}
            entries={toolIds.map((x) => {
              const state = tools.data?.tools.find((y) => y.id === x)?.state
              return {
                label: toolNames[x],
                icon: logos[x],
                checked: x === tool,
                ...(state && state !== 'ready' && { end: t(`assist.state.${state}`) }),
                onSelect: () => setPicked(x),
              }
            })}
            className="flex h-8 max-w-full items-center gap-2 rounded-md px-2 font-semibold transition hover:bg-page aria-expanded:bg-page disabled:cursor-not-allowed"
          >
            <ToolLogo id={tool} className="size-5" />
            <span className="sr-only">{t('assist.tool')}: </span>
            <span className="truncate">{toolNames[tool]}</span>
            <ChevronDown aria-hidden className="size-4 shrink-0 text-soft" />
          </MenuButton>
        </div>
        <IconButton label={t('chat.new')} icon={SquarePen} disabled={busy || turns.length === 0} onClick={() => setTurns([])} />
        <IconButton label={t('chat.options')} icon={SlidersHorizontal} aria-expanded={options} className="aria-expanded:text-accent" onClick={() => setOptions(!options)} />
        <IconButton label={t('chat.close')} icon={X} onClick={onClose} />
      </header>

      {options && (
        <div className="max-h-[55%] shrink-0 space-y-4 overflow-y-auto border-b border-line bg-page p-4">
          <ToolNote id={tool} tools={tools} />
          <Select label={t('assist.words')} value={words} onChange={(e) => setWords(Number(e.target.value))}>
            <option value={0}>{t('assist.words_new')}</option>
            {lengths.map((n) => (
              <option key={n} value={n}>
                {t('assist.words_about', n.toLocaleString(language))}
              </option>
            ))}
          </Select>
          <HouseRules rules={rules} site={site.name || site.domain} />
        </div>
      )}

      <div ref={list} role="log" aria-label={t('chat.messages')} className="chat-text min-h-0 flex-1 space-y-4 overflow-y-auto p-4">
        {!options && !can && <ToolNote id={tool} tools={tools} />}
        {turns.length === 0 && !busy && (
          <div className="space-y-3">
            <ToolLogo id={tool} className="size-8" />
            <p className="text-soft">{t(filled ? 'chat.hello_filled' : 'chat.hello_empty')}</p>
            <div className="flex flex-col items-start gap-1.5">
              {(filled ? (['opening', 'mistakes', 'shorter', 'table', 'missing'] as const) : (['guide', 'compare', 'outline'] as const)).map((x) => (
                <button
                  key={x}
                  type="button"
                  disabled={!can}
                  // A whole request goes at once; the beginning of one waits for its subject.
                  onClick={() => {
                    if (filled) return send(t(`chat.idea.${x}`))
                    setText(`${t(`chat.idea.${x}`)} `)
                    box.current?.focus()
                  }}
                  className="rounded-full border border-line bg-page px-3 py-1.5 text-left text-[13px] transition hover:border-line-strong disabled:opacity-50"
                >
                  {t(`chat.idea.${x}`)}
                </button>
              ))}
            </div>
          </div>
        )}
        {turns.map((turn, i) =>
          turn.mine ? (
            <div key={i} className="ml-8 w-fit max-w-full justify-self-end rounded-lg border border-line bg-page px-3 py-2">
              {turn.selected && <p className="mb-1 line-clamp-2 border-l-2 border-line-strong pl-2 text-[13px] text-soft">{turn.selected}</p>}
              <p className="break-words whitespace-pre-wrap">{turn.text}</p>
            </div>
          ) : (
            <Reply key={i} turn={turn} current={turn.after !== undefined && same(turn.after, post)} busy={busy} onUndo={() => undo(turn)} onUse={(answer) => change(i, { waiting: undefined, ...put(answer) })} />
          ),
        )}
        {busy && <Answering tool={tool} begun={begun} live={live} />}
        {problem && (problem.code === 'assistant.stopped' ? <Notice>{t('error.assistant.stopped')}</Notice> : <FaultNotice fault={problem} />)}
        {problem && unanswered && (
          <Button small icon={RotateCw} disabled={!can} onClick={() => void ask(turns.at(-1)!, turns.slice(0, -1))}>
            {t('chat.again')}
          </Button>
        )}
      </div>

      <div className="shrink-0 p-3 pt-0">
        <div className="rounded-lg border border-line bg-page transition focus-within:border-accent">
          {selected && (
            <p className="flex items-center gap-1.5 border-b border-line py-1 pr-1 pl-3 text-[13px] text-soft">
              <TextSelect aria-hidden className="size-3.5 shrink-0" />
              <span className="min-w-0 flex-1 truncate">{t('chat.selected', selected)}</span>
              <IconButton label={t('chat.unselect')} icon={X} className="size-6" onClick={onUnselect} />
            </p>
          )}
          <textarea
            ref={box}
            rows={2}
            aria-label={t('chat.message')}
            placeholder={t(filled ? 'chat.placeholder_filled' : 'chat.placeholder_empty')}
            maxLength={4000}
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              // While an input method puts a letter together, Enter belongs to it.
              if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing || e.keyCode === 229) return
              e.preventDefault()
              send()
            }}
            className="block max-h-[200px] w-full resize-none bg-transparent px-3 pt-2.5 leading-relaxed outline-none placeholder:text-faint"
          />
          <div className="flex items-center justify-between gap-2 px-2 pb-2">
            <span className="truncate pl-1 text-xs text-faint">{t('chat.keys')}</span>
            {busy ? (
              <Button small icon={Square} onClick={() => void api.assistants.Stop()}>
                {t('assist.stop')}
              </Button>
            ) : (
              <Button small kind="primary" icon={ArrowUp} disabled={!can || !text.trim()} onClick={() => send()}>
                {t('chat.send')}
              </Button>
            )}
          </div>
        </div>
      </div>
    </aside>
  )
}

function Reply({ turn, current, busy, onUndo, onUse }: { turn: Turn; current: boolean; busy: boolean; onUndo: () => void; onUse: (answer: assistant.Answer) => void }) {
  const { t, language } = useI18n()
  const { waiting, after, changes = [], words, applied = 0, missed = 0 } = turn
  return (
    <div className="space-y-2">
      {turn.by && (
        <p className="flex items-center gap-1.5 text-[13px] font-medium text-soft">
          <ToolLogo id={turn.by} />
          {toolNames[turn.by]}
        </p>
      )}
      <RichView markdown={turn.text} label={t('chat.reply')} />
      {waiting && (
        <Notice
          action={
            <Button small onClick={() => onUse(waiting)}>
              {t('chat.use')}
            </Button>
          }
        >
          {t('chat.waiting')}
        </Notice>
      )}
      {after && (
        <div className="overflow-hidden rounded-md border border-line bg-page text-[13px]">
          <div className="flex items-center gap-2 py-1 pr-1 pl-3">
            <span className="flex-1 font-medium text-good-text">
              {words !== undefined ? t('chat.wrote', words.toLocaleString(language)) : applied > 0 ? t('chat.changed', applied) : t('chat.changed_title')}
            </span>
            {current && (
              <Button small icon={Undo2} disabled={busy} onClick={onUndo}>
                {t('assist.undo')}
              </Button>
            )}
          </div>
          {changes.length > 0 && (
            <details className="group border-t border-line">
              <summary className="flex list-none items-center gap-1 px-3 py-1.5 text-soft">
                <ChevronRight aria-hidden className="size-3.5 transition group-open:rotate-90" />
                {t('chat.see')}
              </summary>
              <ul className="max-h-72 divide-y divide-line overflow-y-auto border-t border-line">
                {changes.map((c, i) => (
                  <li key={i} className="space-y-1 px-3 py-2 break-words whitespace-pre-wrap">
                    <del className="block text-bad-text opacity-80">{c.old}</del>
                    {c.new && <ins className="block text-good-text no-underline">{c.new}</ins>}
                  </li>
                ))}
              </ul>
            </details>
          )}
        </div>
      )}
      {missed > 0 && <Notice tone="warn">{t('chat.missed', missed)}</Notice>}
    </div>
  )
}

/** What the tool has said so far, and how long it has been at it. */
function Answering({ tool, begun, live }: { tool: ToolId; begun: number; live: assistant.Writing | undefined }) {
  const { t, language } = useI18n()
  const [seconds, setSeconds] = useState(0)
  useEffect(() => {
    const timer = setInterval(() => setSeconds(Math.round((Date.now() - begun) / 1000)), 1000)
    return () => clearInterval(timer)
  }, [begun])
  return (
    <div className="space-y-2">
      {live?.reply && <p className="break-words whitespace-pre-wrap">{live.reply}</p>}
      {live?.body && (
        <p aria-hidden className="line-clamp-4 rounded-md border border-line bg-page px-3 py-2 text-[13px] break-words whitespace-pre-wrap text-soft">
          {live.body.slice(-220)}
        </p>
      )}
      <p role="status" className="flex items-center gap-2 text-[13px] text-soft">
        <ToolLogo id={tool} className="size-4 animate-pulse" />
        {live?.body ? t('chat.writing', countWords(live.body).toLocaleString(language)) : t('chat.thinking', toolNames[tool])}
        {seconds > 2 && <span className="font-mono text-xs text-faint">{seconds}s</span>}
      </p>
    </div>
  )
}

function HouseRules({ rules, site }: { rules: ReturnType<typeof useHouseRules>; site: string }) {
  const { t } = useI18n()
  const save = useAction(rules.keep)
  return (
    <div className="space-y-2">
      <TextArea
        label={t('assist.rules')}
        optional
        hint={t('assist.rules_hint', site)}
        placeholder={t('assist.rules_example')}
        rows={3}
        maxLength={3000}
        value={rules.value}
        disabled={!rules.ready}
        onChange={(e) => rules.setTyped(e.target.value)}
      />
      {rules.changed && (
        <Button small icon={Save} busy={save.busy} onClick={() => void save.run()}>
          {t('assist.rules_save')}
        </Button>
      )}
      {rules.saved && !rules.changed && <p className="text-[13px] text-soft">{t('assist.rules_saved')}</p>}
      <FaultNotice fault={save.error ?? rules.error} />
    </div>
  )
}
