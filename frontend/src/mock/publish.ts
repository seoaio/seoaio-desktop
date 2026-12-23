import type { directory, post, publish, seoaio } from '../api'

// The places that take posts through an API, as the Go side lists them, with the server of
// those that share one. Only what the interface needs is copied; the rules are in Go.
const specs: (publish.Spec & { api?: string })[] = [
  spec('discourse', 'Discourse', 'browser', { title: true, minTitle: 15, maxTitle: 255, choice: 'category', needChoice: true }),
  spec('writefreely', 'WriteFreely', 'password', { title: true, choice: 'blog', needChoice: true }),
  spec('devto', 'DEV', 'key', { api: 'dev.to', help: 'https://dev.to/settings/extensions', title: true, maxTitle: 128, tags: 4 }),
  spec('hashnode', 'Hashnode', 'key', {
    api: 'gql-beta.hashnode.com',
    help: 'https://hashnode.com/settings/developer',
    title: true,
    maxTitle: 250,
    tags: 5,
    choice: 'blog',
    needChoice: true,
  }),
  spec('bluesky', 'Bluesky', 'app_password', { api: 'bsky.social', help: 'https://bsky.app/settings/app-passwords', limit: 300 }),
  spec('tumblr', 'Tumblr', 'app', { api: 'api.tumblr.com', help: 'https://www.tumblr.com/oauth/apps', title: true, tags: 10, choice: 'blog', needChoice: true }),
  spec('qiita', 'Qiita', 'key', { api: 'qiita.com', help: 'https://qiita.com/settings/applications', title: true, maxTitle: 255, tags: 5, needTags: true }),
  spec('gist', 'GitHub Gist', 'key', { api: 'api.github.com', help: 'https://github.com/settings/tokens', title: true, maxTitle: 255 }),
  spec('mastodon', 'Mastodon', 'key', { help: 'https://{host}/settings/applications' }),
  spec('lemmy', 'Lemmy', 'password', { title: true, minTitle: 3, maxTitle: 200, choice: 'community', needChoice: true }),
  spec('telegraph', 'Telegraph', 'create', { api: 'api.telegra.ph', title: true, maxTitle: 256 }),
  spec('microblog', 'Micro.blog', 'key', { api: 'micro.blog', help: 'https://micro.blog/account/apps', title: true, choice: 'blog' }),
  spec('markdrop', 'Markdrop', 'none', { api: 'api.markdrop.in', title: true, maxTitle: 200, anonymous: true }),
  spec('rentry', 'Rentry', 'none', { api: 'rentry.co', title: true, anonymous: true }),
  spec('brewpage', 'BrewPage', 'none', { api: 'brewpage.app', title: true, anonymous: true, expires: 30 }),
]

function spec(kind: string, name: string, sign: publish.Spec['sign'], part: Partial<publish.Spec> & { api?: string }): publish.Spec & { api?: string } {
  return {
    kind,
    name,
    sign,
    help: '',
    title: false,
    minTitle: 0,
    maxTitle: 0,
    tags: 0,
    needTags: false,
    choice: '',
    needChoice: false,
    limit: 0,
    anonymous: false,
    expires: 0,
    ...part,
  }
}

// What each kind of place lists as targets once an account is connected.
const targetsOf: Record<string, publish.Target[]> = {
  discourse: [
    { id: '5', name: 'Showcase', slug: 'showcase' },
    { id: '12', name: 'Community › Projects', slug: 'projects' },
    { id: '9', name: 'Help', slug: 'help' },
  ],
  writefreely: [{ id: 'doigio', name: 'Ghi chép Đồi Gió', slug: 'doigio' }],
  hashnode: [{ id: 'pub1', name: 'Đồi Gió Coffee', slug: 'doigio' }],
  tumblr: [{ id: 'doigio', name: 'Đồi Gió', slug: 'doigio' }],
  lemmy: [{ id: '41', name: 'Coffee', slug: 'coffee' }],
  microblog: [{ id: 'https://doigio.micro.blog/', name: 'doigio.micro.blog', slug: 'doigio' }],
}

export interface PublishData {
  accounts: publish.Account[]
  publications: publish.Publication[]
}

interface Context {
  data: PublishData & { drafts: seoaio.Draft[]; posts: post.Post[]; marks: Record<string, directory.Mark> }
  fail: (code: string, ...args: unknown[]) => never
  here: () => string
  id: () => string
  now: () => string
  places: () => directory.Directory[]
  wait: (ms: number) => Promise<unknown>
  delay: number
}

export function publishing({ data, fail, here, id, now, places, wait, delay }: Context) {
  let token = ''
  const asked = new Set<string>()
  const where = (directoryId: string) => {
    const place = places().find((d) => d.id === directoryId) ?? fail('directory.not_found')
    const s = specs.find((x) => x.kind === place.publisher) ?? fail('publish.not_api')
    const host = s.api ?? new URL(place.url).host
    return { place, spec: s, host }
  }
  const accountOf = (kind: string, host: string) => data.accounts.find((a) => a.kind === kind && a.host === host)
  const view = ({ api: _, ...s }: publish.Spec & { api?: string }): publish.Spec => s

  const prepare = (directoryId: string, postId: string, targetId: string) => {
    const { place, spec: s, host } = where(directoryId)
    const account = s.sign === 'none' ? undefined : (accountOf(s.kind, host) ?? fail('publish.no_account'))
    const d = data.drafts.find((x) => x.siteId === here() && x.directoryId === directoryId && x.postId === postId)
    if (d?.state !== 'done') fail('publish.no_text')
    const draft = d as seoaio.Draft
    const title = s.title ? draft.title.trim() : ''
    if (s.title && !title) fail('publish.needs_title')
    if (s.minTitle > 0 && [...title].length < s.minTitle) fail('publish.title_short', s.minTitle)
    if (s.maxTitle > 0 && [...title].length > s.maxTitle) fail('publish.title_long', s.maxTitle)
    const characters = [...(draft.format === 'html' ? draft.body.replace(/<[^>]+>/g, '') : draft.body)].length
    if (s.limit > 0 && characters > s.limit) fail('publish.too_long', characters, s.limit)
    const p = data.posts.find((x) => x.id === postId) ?? fail('post.not_found')
    const tags = s.tags > 0 ? [...new Set(p.tags)].slice(0, s.tags) : []
    if (s.needTags && tags.length === 0) fail('publish.needs_tags')
    let target: publish.Target = { id: '', name: '', slug: '' }
    if (s.needChoice && !targetId) fail('publish.needs_target')
    if (targetId) target = account?.targets.find((x) => x.id === targetId) ?? fail('publish.unknown_target')
    const submission: publish.Submission = {
      kind: s.kind,
      endpoint: `https://${host}`,
      accountId: account?.id ?? '',
      account: account?.name ?? '',
      target,
      title,
      body: draft.body,
      format: draft.format,
      language: place.language,
      tags,
    }
    return { place, spec: s, host, submission, characters }
  }
  const publication = (directoryId: string, postId: string) => data.publications.find((x) => x.siteId === here() && x.directoryId === directoryId && x.postId === postId)

  return {
    Kinds: () => specs.map(view),
    Place: (directoryId: string): publish.Place => {
      const { place, spec: s, host } = where(directoryId)
      const account = s.sign === 'none' ? undefined : accountOf(s.kind, host)
      const named = new URL(place.url).searchParams.get('category') ?? ''
      return {
        spec: view(s),
        host,
        help: s.help.replace('{host}', host),
        ...(account && { account }),
        target: (named && account?.targets.find((x) => x.slug === named)?.id) || '',
      }
    },
    Accounts: () => data.accounts,
    Ask: (directoryId: string) => {
      const { spec: s, host } = where(directoryId)
      if (s.sign !== 'browser') fail('publish.no_browser')
      asked.add(host)
    },
    Connect: async (directoryId: string, c: publish.Credentials): Promise<publish.Account> => {
      const { spec: s, host } = where(directoryId)
      const name = { key: 'doigio', password: c.username, app_password: c.username, app: 'doigio', create: c.username, browser: 'doigio', none: '' }[s.sign]
      switch (s.sign) {
        case 'none':
          return fail('publish.no_account_needed')
        case 'browser':
          if (!asked.has(host)) fail('publish.ask_again')
          if (c.secret.trim().length < 20) fail('publish.bad_paste')
          asked.delete(host)
          break
        case 'key':
          if (!c.secret.trim()) fail('publish.needs_key')
          break
        case 'create':
          if (!c.username.trim()) fail('publish.needs_name')
          break
        case 'app':
          if (![c.appKey, c.appSecret, c.username, c.secret].every((x) => x.trim())) fail('publish.needs_app')
          break
        default:
          if (!c.username.trim() || !c.secret) fail('publish.needs_password')
      }
      await wait(delay * 3) // the place checks what was typed
      if (c.secret === 'wrong') fail('publish.sign_in')
      const account: publish.Account = { id: id(), kind: s.kind, host, name: name.trim(), targets: targetsOf[s.kind] ?? [], createdAt: now() }
      data.accounts = [...data.accounts.filter((a) => !(a.kind === s.kind && a.host === host)), account]
      return account
    },
    Disconnect: (key: string) => {
      if (!data.accounts.some((a) => a.id === key)) fail('publish.no_account')
      data.accounts = data.accounts.filter((a) => a.id !== key)
    },
    Targets: (directoryId: string) => {
      const { spec: s, host } = where(directoryId)
      return (accountOf(s.kind, host) ?? fail('publish.no_account')).targets
    },
    Review: (directoryId: string, postId: string, targetId: string): publish.Review => {
      const { place, submission, characters, spec: s } = prepare(directoryId, postId, targetId)
      token = `${id()}|${JSON.stringify(submission)}`
      const before = publication(directoryId, postId)
      return { token, place: place.name, submission, characters, limit: s.limit, ...(before && { before }) }
    },
    Send: async (key: string, directoryId: string, postId: string, targetId: string): Promise<publish.Publication> => {
      if (!key || key !== token) fail('confirm.missing')
      token = ''
      const { submission: s, spec: k, host } = prepare(directoryId, postId, targetId)
      if (key.slice(key.indexOf('|') + 1) !== JSON.stringify(s)) fail('confirm.changed')
      await wait(delay * 3) // the place takes the post
      const slug =
        s.title
          .toLowerCase()
          .normalize('NFD')
          .replace(/[\u0300-\u036f]/g, '')
          .replace(/đ/g, 'd')
          .replace(/[^a-z0-9]+/g, '-')
          .replace(/^-|-$/g, '') || 'bai-viet'
      const url =
        {
          discourse: `https://${host}/t/${slug}/1042`,
          devto: `https://dev.to/doigio/${slug}-3k2p`,
          bluesky: 'https://bsky.app/profile/doigio.bsky.social/post/3lmx7q2abc',
          rentry: `https://rentry.co/${slug.slice(0, 12).replace(/-$/, '')}`,
          brewpage: 'https://brewpage.app/public/aB3xY9',
          telegraph: `https://telegra.ph/${slug}-12-23`,
        }[k.kind] ?? `https://${host}/${slug}`
      const pub: publish.Publication = {
        siteId: here(),
        directoryId,
        postId,
        postTitle: data.posts.find((p) => p.id === postId)?.title ?? '',
        state: 'sent',
        account: s.account,
        target: s.target.name,
        url,
        note: k.kind === 'rentry' ? 'k8Fq2mXa' : k.kind === 'brewpage' ? 'own_7cT1pQ' : '',
        expires: k.expires > 0 ? new Date(Date.now() + k.expires * 86_400_000).toISOString().slice(0, 10) : '',
        waiting: k.kind === 'discourse' && targetId === '12',
        sentAt: now(),
      }
      data.publications = [pub, ...data.publications.filter((x) => x !== publication(directoryId, postId))]
      const mark = data.marks[`${here()}/${directoryId}`]
      if (!mark || mark.state === 'to_do') data.marks[`${here()}/${directoryId}`] = { state: 'sent', day: now().slice(0, 10), note: url }
      return pub
    },
    Publications: (directoryId: string) => data.publications.filter((x) => x.siteId === here() && x.directoryId === directoryId),
  } satisfies Record<string, (...args: never[]) => unknown>
}
