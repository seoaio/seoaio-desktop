import { AlertTriangle, Check, ChevronDown, CircleAlert, Copy, Info, LoaderCircle, type LucideIcon } from 'lucide-react'
import {
  createContext,
  use,
  useEffect,
  useId,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react'
import { copyText, type Fault } from '../api'
import { useI18n } from '../i18n'

const kinds = {
  primary: 'bg-button text-button-text border-transparent hover:opacity-85',
  secondary: 'bg-page border-line hover:border-line-strong',
  ghost: 'border-transparent text-soft hover:bg-plane hover:text-text',
  danger: 'bg-page border-line text-bad-text hover:border-bad',
}

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  kind?: keyof typeof kinds
  small?: boolean
  busy?: boolean
  icon?: LucideIcon
}

export function Button({ kind = 'secondary', small, busy, icon: Icon, children, className = '', disabled, ...rest }: ButtonProps) {
  const size = small ? 'h-7 px-2.5 text-[13px]' : 'h-9 px-3.5'
  const glyph = 'size-4 shrink-0'
  return (
    <button
      type="button"
      {...rest}
      disabled={disabled || busy}
      className={`inline-flex items-center justify-center gap-1.5 rounded-md border font-medium whitespace-nowrap transition disabled:cursor-not-allowed disabled:opacity-50 ${size} ${kinds[kind]} ${className}`}
    >
      {busy ? <LoaderCircle aria-hidden className={`${glyph} animate-spin`} /> : Icon && <Icon aria-hidden className={glyph} />}
      {children}
    </button>
  )
}

/** A small square button. The label is read aloud and shown as a hint. */
export function IconButton({ label, icon: Icon, className = '', ...rest }: { label: string; icon: LucideIcon } & ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      {...rest}
      className={`inline-flex size-7 shrink-0 items-center justify-center rounded-sm text-soft transition hover:bg-plane hover:text-text disabled:cursor-not-allowed disabled:opacity-50 ${className}`}
    >
      <Icon aria-hidden className="size-4" />
    </button>
  )
}

/** Without "what" the button only says "Copy"; then label tells people who cannot see it what. */
export function CopyButton({ text, what, label, small = true }: { text: string; what?: string; label?: string; small?: boolean }) {
  const { t } = useI18n()
  const [done, setDone] = useState(false)
  useEffect(() => {
    if (!done) return
    const timer = setTimeout(() => setDone(false), 1600)
    return () => clearTimeout(timer)
  }, [done])
  return (
    <Button small={small} icon={done ? Check : Copy} disabled={!text} aria-label={done ? undefined : label} onClick={() => void copyText(text).then(setDone)}>
      <span aria-live="polite">{done ? t('do.copied') : what ? t('do.copy_what', what) : t('do.copy')}</span>
    </Button>
  )
}

/** The small form of CopyButton for lists of values. */
export function CopyIcon({ text, label }: { text: string; label: string }) {
  const { t } = useI18n()
  const [done, setDone] = useState(false)
  useEffect(() => {
    if (!done) return
    const timer = setTimeout(() => setDone(false), 1600)
    return () => clearTimeout(timer)
  }, [done])
  return (
    <>
      <IconButton label={label} icon={done ? Check : Copy} className={done ? 'text-good-text' : ''} onClick={() => void copyText(text).then(setDone)} />
      <span role="status" className="sr-only">
        {done && t('do.copied')}
      </span>
    </>
  )
}

const control =
  'w-full rounded-md border border-line bg-page px-3 placeholder:text-faint transition hover:border-line-strong disabled:cursor-not-allowed disabled:opacity-60 aria-invalid:border-bad'

export interface FieldProps {
  label: string
  hint?: ReactNode
  optional?: boolean
  className?: string
}

function Field({ label, hint, optional, className = '', id, children }: FieldProps & { id: string; children: ReactNode }) {
  const { t } = useI18n()
  return (
    <div className={className}>
      <label htmlFor={id} className="mb-1 block font-medium">
        {label}
        {optional && <span className="font-normal text-faint"> ({t('do.optional')})</span>}
      </label>
      {children}
      {hint && (
        <p id={`${id}-hint`} className="mt-1 text-[13px] text-faint">
          {hint}
        </p>
      )}
    </div>
  )
}

export function TextField({ label, hint, optional, className, ...rest }: FieldProps & Omit<InputHTMLAttributes<HTMLInputElement>, 'className'>) {
  const id = useId()
  return (
    <Field id={id} label={label} hint={hint} {...(optional && { optional })} {...(className && { className })}>
      <input id={id} spellCheck={false} aria-describedby={hint ? `${id}-hint` : undefined} {...rest} className={`${control} h-9`} />
    </Field>
  )
}

export function TextArea({ label, hint, optional, className, ...rest }: FieldProps & Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, 'className'>) {
  const id = useId()
  return (
    <Field id={id} label={label} hint={hint} {...(optional && { optional })} {...(className && { className })}>
      <textarea id={id} aria-describedby={hint ? `${id}-hint` : undefined} {...rest} className={`${control} block resize-y py-2 leading-relaxed`} />
    </Field>
  )
}

/** The same arrow for every select; the systems draw their own differently. */
export function Arrow({ children, className = '' }: { children: ReactNode; className?: string }) {
  return (
    <span className={`relative block ${className}`}>
      {children}
      <ChevronDown aria-hidden className="pointer-events-none absolute top-1/2 right-2 size-4 -translate-y-1/2 text-faint" />
    </span>
  )
}

export function Select({ label, hint, className, children, ...rest }: FieldProps & Omit<SelectHTMLAttributes<HTMLSelectElement>, 'className'>) {
  const id = useId()
  return (
    <Field id={id} label={label} hint={hint} {...(className && { className })}>
      <Arrow>
        <select id={id} {...rest} className={`${control} h-9 appearance-none truncate pr-8`}>
          {children}
        </select>
      </Arrow>
    </Field>
  )
}

export function Checkbox({ label, hint, ...rest }: { label: ReactNode; hint?: string } & InputHTMLAttributes<HTMLInputElement>) {
  const id = useId()
  return (
    <div className="flex items-start gap-2.5">
      <input type="checkbox" id={id} aria-describedby={hint ? `${id}-hint` : undefined} {...rest} className="mt-0.5 size-4 shrink-0 accent-accent" />
      <div>
        <label htmlFor={id} className="font-medium">
          {label}
        </label>
        {hint && (
          <p id={`${id}-hint`} className="text-[13px] text-faint">
            {hint}
          </p>
        )}
      </div>
    </div>
  )
}

const tones = {
  plain: 'text-soft border-line bg-plane',
  good: 'text-good-text border-good/40 bg-good/8',
  warn: 'text-warn-text border-warn/40 bg-warn/8',
  bad: 'text-bad-text border-bad/40 bg-bad/8',
}

export type Tone = keyof typeof tones

export function Badge({ tone = 'plain', children }: { tone?: Tone; children: ReactNode }) {
  return <span className={`inline-flex items-center rounded-sm border px-1.5 py-0.5 text-xs font-medium whitespace-nowrap ${tones[tone]}`}>{children}</span>
}

const noticeIcons: Record<Tone, LucideIcon> = { plain: Info, good: Check, warn: AlertTriangle, bad: CircleAlert }

export function Notice({ tone = 'plain', children, action }: { tone?: Tone; children: ReactNode; action?: ReactNode }) {
  const Icon = noticeIcons[tone]
  return (
    <div role={tone === 'bad' ? 'alert' : 'status'} className={`flex items-start gap-2.5 rounded-md border px-3 py-2 ${tones[tone]}`}>
      <Icon aria-hidden className="mt-0.5 size-4 shrink-0" />
      <div className="min-w-0 flex-1 break-words">{children}</div>
      {action}
    </div>
  )
}

export function useFaultText() {
  const { t, has } = useI18n()
  return (f: Fault) => {
    const key = `error.${f.code}`
    return has(key) ? t(key, ...f.args) : t('error.app.unexpected')
  }
}

export function FaultNotice({ fault, retry }: { fault: Fault | undefined; retry?: () => void }) {
  const { t } = useI18n()
  const text = useFaultText()
  if (!fault) return null
  return (
    <Notice
      tone="bad"
      action={
        retry && (
          <Button small onClick={retry}>
            {t('do.retry')}
          </Button>
        )
      }
    >
      {text(fault)}
    </Notice>
  )
}

export function Loading({ children }: { children?: ReactNode }) {
  const { t } = useI18n()
  return (
    <div role="status" className="flex items-center gap-2 py-6 text-soft">
      <LoaderCircle aria-hidden className="size-4 animate-spin" />
      {children ?? t('do.loading')}
    </div>
  )
}

export function Empty({ icon: Icon, children, action }: { icon: LucideIcon; children: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-line px-6 py-10 text-center text-soft">
      <Icon aria-hidden className="size-6 text-faint" />
      <p className="max-w-md">{children}</p>
      {action}
    </div>
  )
}

const CardLook = createContext<'box' | 'flat'>('box')

/** Cards inside a window of their own: no frame, a line between two of them. */
export function FlatCards({ children }: { children: ReactNode }) {
  return <CardLook value="flat">{children}</CardLook>
}

export function Card({ title, hint, actions, children, className = '' }: { title?: string; hint?: string; actions?: ReactNode; children: ReactNode; className?: string }) {
  const id = useId()
  const look = use(CardLook) === 'flat' ? 'border-t border-line py-6 first:border-t-0 first:pt-0 last:pb-0' : 'rounded-lg border border-line bg-page p-5'
  return (
    <section aria-labelledby={title ? id : undefined} className={`${look} ${className}`}>
      {title && (
        <header className="mb-4 flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
          <div>
            <h2 id={id} className="text-base font-semibold">
              {title}
            </h2>
            {hint && <p className="text-soft">{hint}</p>}
          </div>
          {actions}
        </header>
      )}
      {children}
    </section>
  )
}

/** One choice out of a few, as a row of buttons. */
export function Segments<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: { value: T; label: string; count?: number }[]
  onChange: (v: T) => void
}) {
  return (
    <div role="group" aria-label={label} className="inline-flex flex-wrap gap-0.5 rounded-md border border-line bg-plane p-0.5">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={o.value === value}
          onClick={() => onChange(o.value)}
          className="h-7 rounded-sm px-2.5 text-[13px] font-medium text-soft transition hover:text-text aria-pressed:bg-page aria-pressed:text-text aria-pressed:shadow-[0_0_0_1px_var(--line)]"
        >
          {o.label}
          {o.count !== undefined && <span className="ml-1.5 font-mono text-xs text-faint">{o.count}</span>}
        </button>
      ))}
    </div>
  )
}

/** Shows children for a moment after the person saved something. */
export function useFlash(): [boolean, () => void] {
  const [on, setOn] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  return [
    on,
    () => {
      clearTimeout(timer.current)
      setOn(true)
      timer.current = setTimeout(() => setOn(false), 2500)
    },
  ]
}

/** An address without the parts that everybody knows. */
export function shortAddress(address: string): string {
  try {
    const u = new URL(address)
    return decodeURI(u.host.replace(/^www\./, '') + (u.pathname === '/' ? '' : u.pathname) + u.search)
  } catch {
    return address
  }
}
