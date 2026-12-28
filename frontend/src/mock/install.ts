import builtin from '../../../internal/directory/directories.json'
import type { adopt, assistant, bridge, directory, fault, link, post, register, seoaio, settings, update, website } from '../api'
import { publishing, type PublishData } from './publish'

// Stands in for the Go side in a normal browser and in tests. It keeps invented data in
// memory and reaches nothing. The real rules are in Go and tested there; this copies only
// what the interface needs to be looked at.

const fail = (code: string, ...args: unknown[]): never => {
  throw { code, args } satisfies fault.View
}

const isView = (e: unknown): e is fault.View => typeof e === 'object' && e !== null && 'code' in e && 'args' in e

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms))
const ago = (hours: number) => new Date(Date.UTC(2026, 11, 21, 8) - hours * 3_600_000).toISOString()

export interface MockCall {
  name: string
  args: unknown[]
}

export interface Mock {
  calls: MockCall[]
  copied: string[]
  data: Data
  /** Makes the next call of a function fail, for example "Posts.Send". */
  failNext: (name: string, code: string, ...args: unknown[]) => void
  /** Sends an event as Go would, for example "directories:changed". */
  emit: (name: string, payload?: unknown) => void
}

interface Data extends PublishData {
  websites: website.Website[]
  posts: post.Post[]
  links: link.Link[]
  own: directory.Directory[]
  marks: Record<string, directory.Mark>
  settings: settings.Settings
  account: seoaio.Account
  release: update.Release
  /** The websites of the workspace on SEOAIO, and the one the app works for. */
  sites: seoaio.Site[]
  site: string
  credits: number | null
  /** The plan of the workspace as SEOAIO says it. */
  plan: seoaio.Plan
  /** Accounts at places, with the website they belong to and the password the keychain keeps. */
  placeAccounts: (directory.Account & { siteId: string; password: string })[]
  profiles: Record<string, directory.Profile>
  /** The email of the person who signed the app in, as SEOAIO said it; empty when it never said. */
  email: string
  earlier: adopt.Counts
  /** Posts SEOAIO wrote for one place. */
  drafts: seoaio.Draft[]
  /** The AI tools on this computer. */
  tools: assistant.Overview
  /** The writing rules of each website. */
  rules: Record<string, string>
}

const signedOut: seoaio.Account = { signedIn: false, server: 'https://seoaio.example', allowLocal: false, workspaceId: '', workspaceName: '', device: '', signedInAt: null }
const signedIn: seoaio.Account = {
  signedIn: true,
  server: 'https://seoaio.example',
  allowLocal: false,
  workspaceId: 'ws1',
  workspaceName: 'Xưởng Đồi Gió',
  device: 'MacBook của Lan',
  signedInAt: ago(30),
}

/** The websites of the workspace on SEOAIO, in the example. */
const workspaceSites: seoaio.Site[] = [
  { id: 's1', name: 'Cà phê Đồi Gió', domain: 'doigio.example', url: 'https://doigio.example' },
  { id: 's2', name: 'Blog pha chế', domain: 'blog.phache.example', url: 'https://blog.phache.example' },
]

const nothingEarlier: adopt.Counts = { posts: 0, links: 0, websites: 0 }

/** Claude Code is ready with two accounts, Cursor waits for a sign-in, Antigravity is not here. */
const exampleTools = (): assistant.Overview => ({
  last: '',
  tools: [
    {
      id: 'claude',
      name: 'Claude Code',
      state: 'ready',
      account: 'lan@doigio.example',
      plan: 'max',
      page: 'https://code.claude.com/docs/en/setup',
      command: 'claude auth login',
      switched: false,
      profiles: [
        { name: '', dir: '' },
        { name: 'congty', dir: '/Users/lan/.claude-congty' },
      ],
      profile: '',
    },
    { id: 'cursor', name: 'Cursor', state: 'signed_out', account: '', plan: '', page: 'https://cursor.com/cli', command: 'cursor-agent login', switched: false, profiles: [], profile: '' },
    { id: 'antigravity', name: 'Antigravity', state: 'missing', account: '', plan: '', page: 'https://antigravity.google/docs/cli/install', command: '', switched: false, profiles: [], profile: '' },
  ],
})

/** The newest release on GitHub. "?update=newer" or "?update=required" shows the other cases. */
const release = (kind: string | null): update.Release => {
  const newer = kind === 'newer' || kind === 'required'
  return {
    current: '1.0.1',
    latest: newer ? '1.1.0' : '1.0.1',
    newer,
    required: kind === 'required',
    page: 'https://github.com/seoaio/seoaio-desktop/releases/tag/v1.1.0',
    download: 'https://github.com/seoaio/seoaio-desktop/releases/download/v1.1.0/seoaio-desktop-macos.zip',
    notes: newer ? `Đăng nhập SEOAIO trước khi dùng.${kind === 'required' ? ' [bắt buộc]' : ''}\n- Danh bạ 690 nơi đặt link\n- Báo khi có bản mới` : '',
    published: newer ? '2026-12-23T08:00:00Z' : '0001-01-01T00:00:00Z',
    installable: newer,
  }
}

/** What Go fills in for the fields that the catalog file leaves out. */
const catalogDefaults: directory.Directory = {
  id: '',
  name: '',
  url: '',
  home: '',
  kind: 'directory',
  category: 'general',
  country: 'INT',
  language: 'en',
  price: 'unknown',
  format: 'plain',
  maxLength: 0,
  rules: '',
  topics: [],
  priority: 0,
  publisher: '',
  unverified: false,
  note: '',
  own: false,
  source: '',
  checked: '',
  reached: '',
}

const freePlan: seoaio.Plan = { code: 'free', name: 'Free', paid: false }

const noProfile: directory.Profile = { short: '', long: '', category: '', email: '', phone: '', address: '', logoPath: '', contact: '' }

export const site = (id: string, part: Partial<website.Website> = {}): website.Website => ({
  id,
  name: id,
  url: `https://${id}.example`,
  kind: 'wordpress',
  username: 'bien-tap',
  passwordSet: true,
  postUrl: '',
  allowLocal: false,
  createdAt: ago(900),
  ...part,
})

const empty = (): Data => ({
  websites: [],
  posts: [],
  links: [],
  own: [],
  marks: {},
  settings: { language: 'vi', theme: 'light', autoSend: false },
  account: signedIn,
  release: release(null),
  sites: workspaceSites.slice(0, 1),
  site: 's1',
  credits: 0,
  plan: freePlan,
  placeAccounts: [],
  profiles: {},
  email: '',
  earlier: nothingEarlier,
  drafts: [],
  tools: exampleTools(),
  rules: {},
  accounts: [],
  publications: [],
})

const example = (): Data => ({
  account: signedIn,
  release: release(new URLSearchParams(location.search).get('update')),
  sites: workspaceSites,
  site: 's1',
  credits: 1250,
  plan: freePlan,
  placeAccounts: [
    {
      id: 'pa1',
      siteId: 's1',
      directoryId: 'trang-vang',
      login: 'doigio',
      email: 'lienhe@doigio.example',
      note: '',
      passwordSet: true,
      joined: true,
      password: 'k7#Hm2-pQx9!vRb4@Lzt',
      createdAt: ago(400),
      updatedAt: ago(400),
    },
  ],
  profiles: {
    s1: {
      short: 'Cà phê rang mộc từ Cầu Đất, giao toàn quốc trong 48 giờ.',
      long: 'Đồi Gió là xưởng rang nhỏ ở Đà Lạt. Chúng tôi mua hạt trực tiếp từ mười hai hộ trồng cà phê ở Cầu Đất, rang theo từng đơn và ghi rõ ngày rang trên mỗi gói.',
      category: 'Thực phẩm và đồ uống',
      email: 'lienhe@doigio.example',
      phone: '0263 000 0000',
      address: '12 đường Ví Dụ, Đà Lạt',
      logoPath: '',
      contact: '',
    },
  },
  email: 'lan@doigio.example',
  earlier: nothingEarlier,
  drafts: [],
  tools: exampleTools(),
  rules: {},
  accounts: [],
  publications: [],
  settings: { language: (new URLSearchParams(location.search).get('lang') ?? 'vi') as 'vi', theme: (new URLSearchParams(location.search).get('theme') ?? 'light') as 'light', autoSend: false },
  websites: [
    site('w1', { name: 'Cà phê Đồi Gió', url: 'https://doigio.example' }),
    site('w2', { name: 'Blog pha chế', url: 'https://blog.phache.example' }),
    site('w3', { name: 'Trang Blogspot', url: 'https://doigio-ghichep.example', kind: 'other', username: '', passwordSet: false, postUrl: 'https://www.blogger.com/' }),
  ],
  posts: [
    {
      id: 'p1',
      siteId: 's1',
      title: 'Pha V60 tại nhà: tỉ lệ, nhiệt độ và ba lỗi hay gặp',
      body: 'Một công thức dễ nhớ là **15 g cà phê cho 250 g nước**, ở 92 độ.\n\n## Ba lỗi hay gặp\n\n- Xay quá mịn nên nước chảy chậm và cà phê bị đắng.\n- Rót một lần cho nhanh.\n- Dùng hạt vừa rang hôm qua.',
      link: 'https://doigio.example/pha-v60',
      linkText: 'hướng dẫn pha V60 có hình',
      tags: ['cà phê', 'V60', 'pha chế'],
      versions: [
        {
          websiteId: 'w1',
          intro: 'Khách ghé xưởng hay hỏi vì sao cùng một gói hạt mà về nhà pha lại khác vị.',
          state: 'sent',
          remoteUrl: 'https://doigio.example/?p=42',
          sentAs: 'draft',
          sentAt: ago(20),
        },
        { websiteId: 'w2', intro: '', state: 'open', remoteUrl: '', sentAs: '', sentAt: null },
        { websiteId: 'w3', intro: '', state: 'open', remoteUrl: '', sentAs: '', sentAt: null },
      ],
      createdAt: ago(40),
      updatedAt: ago(20),
    },
    {
      id: 'p2',
      siteId: 's1',
      title: 'Chọn máy xay tay dưới hai triệu đồng',
      body: 'Nội dung.',
      link: '',
      linkText: '',
      tags: [],
      versions: [],
      createdAt: ago(200),
      updatedAt: ago(190),
    },
  ],
  links: [
    {
      id: 'l1',
      siteId: 's1',
      source: 'https://amthuc.example/xuong-rang-da-lat',
      target: 'https://doigio.example/',
      note: 'Bài phỏng vấn',
      anchor: 'xưởng rang Đồi Gió',
      state: 'dofollow',
      misses: 0,
      problem: '',
      checkedAt: ago(5),
      lostAt: null,
      createdAt: ago(300),
    },
    {
      id: 'l2',
      siteId: 's1',
      source: 'https://diendan.example/threads/pha-v60.88/',
      target: 'https://doigio.example/pha-v60',
      note: '',
      anchor: 'hướng dẫn pha V60',
      state: 'nofollow',
      misses: 1,
      problem: '',
      checkedAt: ago(5),
      lostAt: null,
      createdAt: ago(310),
    },
    {
      id: 'l3',
      siteId: 's1',
      source: 'https://danhba.example/ca-phe/doi-gio',
      target: 'https://doigio.example/',
      note: '',
      anchor: 'Đồi Gió',
      state: 'dofollow',
      misses: 0,
      problem: 'page.refused',
      checkedAt: ago(5),
      lostAt: null,
      createdAt: ago(320),
    },
    {
      id: 'l4',
      siteId: 's1',
      source: 'https://tapchi.example/2026/09/qua-tang',
      target: 'https://doigio.example/qua-tang',
      note: '',
      anchor: 'hộp quà cà phê',
      state: 'lost',
      misses: 2,
      problem: '',
      checkedAt: ago(5),
      lostAt: ago(29),
      createdAt: ago(800),
    },
    {
      id: 'l5',
      siteId: 's1',
      source: 'https://moi.example/gioi-thieu',
      target: 'https://doigio.example/',
      note: '',
      anchor: '',
      state: 'waiting',
      misses: 0,
      problem: '',
      checkedAt: null,
      lostAt: null,
      createdAt: ago(1),
    },
  ],
  own: [
    {
      ...catalogDefaults,
      id: 'own1',
      name: 'Hội cà phê đặc sản',
      url: 'https://hoicaphe.example/hoi-vien',
      category: 'registry',
      country: 'VN',
      language: 'vi',
      price: 'paid',
      note: 'Cần người giới thiệu',
      own: true,
      checked: '',
    },
  ],
  marks: {
    's1/trang-vang': { state: 'approved', day: '2026-12-02' },
    's1/hotfrog-vn': { state: 'sent', day: '2026-12-18' },
    's1/curlie': { state: 'rejected', day: '2026-11-20' },
  },
})

const blankVersion = (websiteId: string, intro: string): post.Version => ({ websiteId, intro, state: 'open', remoteUrl: '', sentAs: '', sentAt: null })

/**
 * Installs the stand-in. signedOut starts at the sign-in screen, as "?signin" does in the
 * browser; "?sites=0" shows a workspace without websites.
 */
export function install({ empty: isEmpty = false, signedOut: out = false } = {}): Mock {
  const data = isEmpty ? empty() : example()
  const query = new URLSearchParams(location.search)
  if (out || query.has('signin')) {
    data.account = signedOut
    data.site = ''
  }
  if (query.get('sites') === '0') data.sites = []
  const delay = isEmpty ? 0 : 150
  let count = 0
  let token = ''
  let draftToken = ''
  let stopped = false
  const id = () => `new${++count}`
  const now = () => new Date().toISOString()
  const find = <T extends { id: string }>(list: T[], key: string, code: string): T => list.find((x) => x.id === key) ?? fail(code)
  const put = <T extends { id: string }>(list: T[], item: T) => {
    const at = list.findIndex((x) => x.id === item.id)
    if (at < 0) list.unshift(item)
    else list[at] = item
    return item
  }
  const drop = (list: { id: string }[], key: string) =>
    void list.splice(
      list.findIndex((x) => x.id === key),
      1,
    )
  const places = () => [...data.own, ...(builtin as Partial<directory.Directory>[]).map((d): directory.Directory => ({ ...catalogDefaults, ...d, own: false }))]
  /**
   * What SEOAIO would be asked, with the price it would answer: the same sums as on the server.
   * Without a post, the profile of the website is what the AI writes from.
   */
  const order = (directoryId: string, postId: string, instruction: string) => {
    const site = here()
    const place = places().find((d) => d.id === directoryId) ?? fail('directory.not_found')
    const p = postId ? find(data.posts, postId, 'post.not_found') : undefined
    if (p && p.siteId !== site) fail('post.not_found')
    if (p && !p.body.trim()) fail('draft.empty_post')
    const profile = data.profiles[site] ?? noProfile
    const suits = { directory: 1500, launch: 2000, qa: 2500, community: 3000, forum: 3000, blog: 12000 }[place.kind]
    const about = { directory: 1200, launch: 1500, qa: 1500, community: 1500, forum: 1500, blog: 3000 }[place.kind]
    const size = Math.min(p ? Math.min(Math.max([...p.body].length, 600), suits) : about, place.maxLength || Infinity)
    const limit = (place.maxLength > 0 ? Math.min(place.maxLength, 12000) : Math.floor((size * 3) / 2)) + 300
    const o: seoaio.Order = {
      server: data.account.server,
      workspaceId: data.account.workspaceId,
      siteId: site,
      directoryId,
      postId,
      place: {
        name: place.name,
        url: place.url,
        kind: place.kind,
        format: place.format,
        language: place.language,
        rules: place.rules,
        topics: place.topics,
        maxLength: place.maxLength,
      },
      ...(p
        ? { post: { title: p.title, body: p.body.trim(), link: p.link, linkText: p.linkText, tags: p.tags } }
        : { about: { short: profile.short, long: profile.long, category: profile.category } }),
      instruction: instruction.trim(),
    }
    return { o, price: { expected: size + (p ? [...p.title].length : 60), hold: limit } }
  }
  /** An invented answer of the AI, in the language and the format of the place. */
  const written = (o: seoaio.Order) => {
    const vi = o.place.language === 'vi'
    const site = data.sites.find((x) => x.id === o.siteId)
    const title = o.post?.title ?? (vi ? `${site?.name}: ${o.about?.short}` : `${site?.name}: roasted to order in Da Lat`)
    const paragraphs = o.post
      ? vi
        ? [
            `Mình chia sẻ lại kinh nghiệm từ bài "${o.post.title}" cho ai đang tìm hiểu.`,
            'Điều quan trọng nhất là tỉ lệ cà phê và nước, rồi mới đến dụng cụ. Bạn đã thử cách nào rồi?',
          ]
        : [`Notes from "${o.post.title}" for anyone looking into it.`, 'The ratio of coffee to water matters more than the gear. What has worked for you?']
      : vi
        ? [o.about?.short ?? '', o.about?.long ?? '']
        : [`${site?.name} is a small roastery in Da Lat that buys its beans from twelve farms.`, 'Every bag says the day it was roasted.']
    const link = o.post?.link || site?.url || ''
    const linkText = o.post?.linkText || link
    const body =
      o.place.format === 'html'
        ? paragraphs.map((x) => `<p>${x}</p>`).join('\n') + `\n<p><a href="${link}">${linkText}</a></p>`
        : o.place.format === 'markdown'
          ? `${paragraphs.join('\n\n')}\n\n[${linkText}](${link})`
          : `${paragraphs.join('\n\n')}\n\n${link}`
    const characters = [...(o.place.format === 'html' ? body.replace(/<[^>]+>/g, '') : body)].length
    return { title, body, characters }
  }
  const compose = (p: post.Post, intro: string) => [intro, p.body, p.link && !p.body.includes(p.link) ? `[${p.linkText || p.link}](<${p.link}>)` : ''].filter(Boolean).join('\n\n')
  const html = (text: string) =>
    text
      .split('\n\n')
      .map((x) =>
        x.startsWith('## ')
          ? `<h2>${x.slice(3)}</h2>`
          : x.startsWith('- ')
            ? `<ul>\n${x
                .split('\n')
                .map((l) => `<li>${l.slice(2)}</li>`)
                .join('\n')}\n</ul>`
            : `<p>${x}</p>`,
      )
      .join('\n')
      .replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>')
      .replace(/\[(.+?)\]\(<(.+?)>\)/g, '<a href="$2">$1</a>')
  const twins = (p: post.Post): post.Twin[] =>
    p.versions.flatMap((a, i) =>
      p.versions
        .slice(i + 1)
        .filter((b) => a.intro === b.intro)
        .map((b) => ({ websiteA: a.websiteId, websiteB: b.websiteId, percent: 100 })),
    )
  const version = (postId: string, websiteId: string) => {
    const v = find(data.posts, postId, 'post.not_found').versions.find((x) => x.websiteId === websiteId)
    return v ?? fail('post.website_not_chosen')
  }
  /** The website the app works for; nothing else can be reached without one. */
  const here = () => (data.account.signedIn && data.site) || fail(data.account.signedIn ? 'seoaio.no_site' : 'seoaio.not_signed_in')
  // As in Go: without an email of its own, a profile has the email of the person who signed in.
  const profileOf = (site: string): directory.Profile => {
    const p = data.profiles[site] ?? noProfile
    return p.email ? p : { ...p, email: data.email }
  }
  const changeVersion = (postId: string, v: post.Version) => {
    const p = find(data.posts, postId, 'post.not_found')
    put(data.posts, { ...p, versions: p.versions.map((x) => (x.websiteId === v.websiteId ? v : x)) })
    return v
  }

  const parts: Record<string, Record<string, (...args: never[]) => unknown>> = {
    App: {
      Info: () => ({ version: data.release.current, dataDir: '/Users/ban/Library/Application Support/SEOAIO' }),
      CheckUpdate: () => data.release,
      // The real one quits the app once the new one is in place.
      InstallUpdate: () => {
        if (!data.release.newer) fail('update.none')
        if (!data.release.installable) fail('update.no_package', data.release.latest)
      },
      Settings: () => data.settings,
      SaveSettings: (s: settings.Settings) => void (data.settings = s),
      Open: () => undefined,
      OpenDataDir: () => undefined,
    },
    Websites: {
      List: () => data.websites,
      Save: (w: website.Input) => {
        if (!w.url.trim()) fail('address.invalid')
        if (w.kind === 'wordpress' && !w.password && !w.id) fail('website.needs_password')
        const { password, ...rest } = w
        const old = data.websites.find((x) => x.id === w.id)
        return put(data.websites, {
          ...site(w.id || id()),
          ...old,
          ...rest,
          id: w.id || `new${count}`,
          name: w.name || new URL(w.url).host,
          passwordSet: !!password || !!old?.passwordSet,
        })
      },
      Delete: (key: string) => drop(data.websites, key),
      Test: () => ({ name: 'Biên tập viên', canPublish: true }),
    },
    Posts: {
      List: () => data.posts.filter((p) => p.siteId === here()),
      Save: (p: post.Input) => {
        if (!p.title.trim()) fail('post.needs_title')
        const old = data.posts.find((x) => x.id === p.id)
        return put(data.posts, {
          ...p,
          id: p.id || id(),
          siteId: old?.siteId ?? here(),
          tags: p.tags.map((x) => x.trim()).filter(Boolean),
          versions: p.versions.map((v) => ({ ...(old?.versions.find((x) => x.websiteId === v.websiteId) ?? blankVersion(v.websiteId, '')), intro: v.intro })),
          createdAt: old?.createdAt ?? now(),
          updatedAt: now(),
        })
      },
      Delete: (key: string) => drop(data.posts, key),
      Prepare: (key: string) => {
        const p = find(data.posts, key, 'post.not_found')
        return {
          copies: p.versions.map((v) => ({
            websiteId: v.websiteId,
            title: p.title,
            text: compose(p, v.intro),
            html: html(compose(p, v.intro)),
            link: p.link,
            tags: p.tags.join(', '),
          })),
          twins: twins(p),
        }
      },
      Review: (postId: string, websiteId: string, status: 'draft' | 'publish'): post.Review => {
        const p = find(data.posts, postId, 'post.not_found')
        const w = find(data.websites, websiteId, 'website.not_found')
        const v = version(postId, websiteId)
        token = id()
        return {
          token,
          websiteName: w.name,
          account: 'Biên tập viên',
          submission: {
            postUrl: `${w.url}/?rest_route=%2Fwp%2Fv2%2Fposts`,
            tagUrl: `${w.url}/?rest_route=%2Fwp%2Fv2%2Ftags`,
            username: w.username,
            title: p.title,
            html: html(compose(p, v.intro)),
            status,
            tags: p.tags.map((name, i) => ({ id: i ? 0 : 7, name, new: i > 0 })),
          },
          before: v,
          twins: twins(p).filter((x) => x.websiteA === websiteId || x.websiteB === websiteId),
        }
      },
      Send: (given: string, postId: string, websiteId: string, status: string) => {
        if (!given || given !== token) fail('confirm.missing')
        token = ''
        const url = `${find(data.websites, websiteId, 'website.not_found').url}/?p=43`
        return changeVersion(postId, { ...version(postId, websiteId), state: 'sent', remoteUrl: url, sentAs: status, sentAt: now() })
      },
      MarkPlaced: (postId: string, websiteId: string, url: string) =>
        changeVersion(postId, { ...version(postId, websiteId), state: url ? 'placed' : 'open', remoteUrl: url, sentAt: url ? now() : null }),
    },
    Directories: {
      List: () =>
        places().map((d) => ({
          ...d,
          mark: data.marks[`${here()}/${d.id}`] ?? { state: 'to_do', day: '' },
          accounts: data.placeAccounts.filter((a) => a.siteId === here() && a.directoryId === d.id).length,
          joined: data.placeAccounts.filter((a) => a.siteId === here() && a.directoryId === d.id && a.joined).length,
        })),
      Save: (d: directory.Input) => put(data.own, { ...catalogDefaults, ...d, kind: d.kind || 'directory', id: d.id || id(), name: d.name || new URL(d.url).host, own: true }),
      Delete: (key: string) => {
        drop(data.own, key)
        data.placeAccounts = data.placeAccounts.filter((a) => a.directoryId !== key)
      },
      Accounts: (directoryId: string): directory.Account[] =>
        data.placeAccounts.filter((a) => a.siteId === here() && a.directoryId === directoryId).map(({ siteId: _, password: __, ...a }) => a),
      SaveAccount: (a: directory.AccountInput): directory.Account => {
        const site = here()
        const login = a.login.trim()
        if (!login) fail('directory.needs_login')
        if (a.email.trim() && !/^[^\s@<>]+@[^\s@<>]+$/.test(a.email.trim())) fail('directory.bad_email')
        const old = a.id ? (data.placeAccounts.find((x) => x.id === a.id && x.siteId === site) ?? fail('directory.account_not_found')) : undefined
        const directoryId = old?.directoryId ?? a.directoryId
        const others = data.placeAccounts.filter((x) => x.siteId === site && x.directoryId === directoryId && x.id !== old?.id)
        if (others.some((x) => x.login.toLowerCase() === login.toLowerCase())) fail('directory.account_known')
        if (!old && others.length >= (data.plan.paid ? 50 : 1)) fail(data.plan.paid ? 'directory.too_many_accounts' : 'directory.accounts_need_paid_plan', 50)
        const saved = {
          id: old?.id ?? id(),
          siteId: site,
          directoryId,
          login,
          email: a.email.trim(),
          note: a.note.trim(),
          password: a.password || old?.password || '',
          passwordSet: Boolean(a.password || old?.passwordSet),
          joined: old?.joined ?? true,
          createdAt: old?.createdAt ?? now(),
          updatedAt: now(),
        }
        if (old) data.placeAccounts[data.placeAccounts.indexOf(old)] = saved
        else data.placeAccounts.push(saved)
        const { siteId: _, password: __, ...shown } = saved
        return shown
      },
      DeleteAccount: (key: string) => {
        const a = data.placeAccounts.find((x) => x.id === key && x.siteId === here()) ?? fail('directory.account_not_found')
        data.placeAccounts.splice(data.placeAccounts.indexOf(a), 1)
      },
      // Go puts the password on the clipboard itself; it never reaches the interface.
      CopyPassword: (key: string) => {
        const a = data.placeAccounts.find((x) => x.id === key && x.siteId === here()) ?? fail('directory.account_not_found')
        if (!a.passwordSet) fail('directory.no_password')
        mock.copied.push(a.password)
      },
      NewPassword: () => `Xy7#mQ${++count}-vRb4@Lzt!pHk9Ta`.slice(0, 20),
      SaveMark: (key: string, mark: directory.Mark) => void (data.marks[`${here()}/${key}`] = { state: mark.state, day: mark.day }),
      // Go opens the place in its own browser and fills in the form there; nothing opens here.
      Register: (directoryId: string, accountId: string, _: boolean, __: register.Words): register.Result => {
        const site = here()
        const place = places().find((d) => d.id === directoryId) ?? fail('directory.not_found')
        const there = data.placeAccounts.filter((a) => a.siteId === site && a.directoryId === place.id)
        let account = accountId ? (there.find((a) => a.id === accountId) ?? fail('directory.account_not_found')) : there[0]
        const created = !account
        if (!account) {
          const email = profileOf(site).email
          if (!email) fail('register.no_email')
          const name = (data.sites.find((x) => x.id === site)?.name ?? '')
            .normalize('NFD')
            .replace(/[\u0300-\u036f]/g, '')
            .replace(/[đĐ]/g, 'd')
            .replace(/[^a-z0-9]/gi, '')
            .toLowerCase()
            .slice(0, 20)
          account = {
            id: id(),
            siteId: site,
            directoryId: place.id,
            login: name,
            email,
            note: '',
            passwordSet: true,
            joined: false,
            password: `Xy7#mQ${count}-vRb4@Lzt!pHk9Ta`.slice(0, 20),
            createdAt: now(),
            updatedAt: now(),
          }
          data.placeAccounts.push(account)
        }
        const { siteId: _site, password: _password, ...shown } = account
        return { browser: 'Google Chrome', account: shown, created }
      },
      Profile: () => profileOf(here()),
      SaveProfile: (p: directory.Profile) => {
        if (p.short.length > 500) fail('profile.short_too_long', 500)
        data.profiles[here()] = p
      },
      PickLogo: () => '/Users/ban/Pictures/logo.png',
      Import: () => ({ added: 12, known: 3, skipped: [{ line: 7, problem: { code: 'address.invalid', args: [] } }] }),
      Export: () => '/Users/ban/Documents/seoaio-directory.csv',
    },
    Assistants: {
      List: () => data.tools,
      SignIn: async (key: string) => {
        const tool = data.tools.tools.find((x) => x.id === key) ?? fail('assistant.unknown')
        stopped = false
        await wait(delay * 4) // the person signs in in the browser
        if (stopped) fail('assistant.stopped')
        Object.assign(tool, { state: 'ready', account: 'lan@doigio.example' })
        return tool
      },
      CancelSignIn: () => {
        stopped = true
      },
      ChooseProfile: (key: string, dir: string) => {
        const tool = data.tools.tools.find((x) => x.id === key) ?? fail('assistant.unknown')
        return Object.assign(tool, { profile: dir, account: dir ? 'congty@doigio.example' : 'lan@doigio.example' })
      },
      Rules: () => data.rules[data.site] ?? '',
      SaveRules: (rules: string) => {
        data.rules[data.site] = rules.trim()
      },
      // Writes a post where there is none, and otherwise puts capitals on the first line.
      Chat: async (key: string, m: bridge.Message): Promise<assistant.Answer> => {
        stopped = false
        const none = { body: '', changes: [], title: '', tags: [], missed: 0 }
        for (const reply of ['Đang', 'Đang xem']) {
          await wait(delay * 2)
          mock.emit('assistant:writing', { reply, body: '' })
        }
        await wait(delay * 2)
        if (stopped) fail('assistant.stopped')
        data.tools.last = key
        if (m.text.endsWith('?')) return { ...none, reply: 'Bài còn thiếu **giá** và thời gian pha.' }
        if (!m.body.trim()) {
          return { ...none, reply: 'Mình đã viết bài theo yêu cầu.', title: 'Bài do AI soạn', body: `Bài mới theo yêu cầu: ${m.text}\n\n## Chuẩn bị\n\n- Phễu V60\n- Giấy lọc`, tags: ['cà phê', 'hướng dẫn'] }
        }
        const old = m.body.split('\n')[0] ?? ''
        return { ...none, reply: 'Mình đã sửa câu mở bài.', changes: [{ old, new: `${old} Rõ hơn rồi.` }] }
      },
      WriteDraft: async (key: seoaio.Draft['tool'], directoryId: string, postId: string, instruction: string): Promise<seoaio.Draft> => {
        const { o } = order(directoryId, postId, instruction)
        const earlier = data.drafts.find((d) => d.siteId === o.siteId && d.directoryId === directoryId && d.postId === postId)
        if (earlier?.state === 'writing') fail('draft.writing')
        stopped = false
        await wait(delay * 6)
        if (stopped) fail('assistant.stopped')
        data.tools.last = key
        const d: seoaio.Draft = {
          siteId: o.siteId,
          directoryId,
          postId,
          postTitle: o.post?.title ?? '',
          taskId: '',
          state: 'done',
          ...written(o),
          format: o.place.format as seoaio.Draft['format'],
          maxLength: o.place.maxLength,
          credits: 0,
          tool: key,
          problem: '',
          updatedAt: now(),
        }
        data.drafts = [d, ...data.drafts.filter((x) => x !== earlier)]
        return d
      },
      Stop: () => {
        stopped = true
      },
    },
    SEOAIO: {
      Status: () => data.account,
      SignIn: async (server: string, allowLocal: boolean) => {
        if (!server.startsWith('https://') && !allowLocal) fail('seoaio.needs_https')
        await wait(delay * 4) // the person agrees in the browser
        data.account = { ...signedIn, server, allowLocal, signedInAt: now() }
        data.site = ''
        return data.account
      },
      CancelSignIn: () => undefined,
      Overview: (): seoaio.Overview => {
        if (!data.account.signedIn) fail('seoaio.not_signed_in')
        if (!data.sites.some((s) => s.id === data.site)) data.site = data.sites.length === 1 ? (data.sites[0]?.id ?? '') : ''
        const chosen = data.sites.find((s) => s.id === data.site)
        return {
          account: data.account,
          sites: data.sites,
          site: chosen ?? null,
          credits: data.credits,
          plan: data.plan,
          problem: data.credits === null ? 'seoaio.unreachable' : '',
          earlier: data.earlier,
        }
      },
      ChooseSite: (key: string) => {
        const chosen = data.sites.find((s) => s.id === key) ?? fail('seoaio.unknown_site')
        data.site = chosen.id
        return chosen
      },
      Adopt: (): adopt.Counts => {
        const moved = data.earlier
        data.earlier = nothingEarlier
        return moved
      },
      ReviewLinks: (): seoaio.Review => {
        if (!data.account.signedIn) fail('seoaio.not_signed_in')
        const mine = data.links.filter((l) => l.siteId === here())
        const groups = data.sites
          .map((site) => ({
            siteId: site.id,
            siteName: site.name,
            domain: site.domain,
            links: mine.filter((l) => new URL(l.target).hostname.replace(/^www\./, '') === site.domain).map(({ source, target, note }) => ({ source, target, note })),
          }))
          .filter((g) => g.links.length > 0)
        const sent = groups.reduce((n, g) => n + g.links.length, 0)
        token = id()
        return { token, workspace: data.account.workspaceName, batch: { server: data.account.server, workspaceId: data.account.workspaceId, groups }, skipped: mine.length - sent }
      },
      SendLinks: (key: string): seoaio.Sent => {
        if (key !== token) fail('confirm.missing')
        token = ''
        const total = data.links.filter((l) => l.siteId === here() && data.sites.some((s) => new URL(l.target).hostname === s.domain)).length
        return { added: total, known: 0 }
      },
      ReviewDraft: (directoryId: string, postId: string, instruction: string): seoaio.DraftReview => {
        const { o, price } = order(directoryId, postId, instruction)
        draftToken = id()
        return { token: draftToken, order: o, price }
      },
      WriteDraft: async (key: string, directoryId: string, postId: string, instruction: string): Promise<seoaio.Draft> => {
        const { o } = order(directoryId, postId, instruction)
        const earlier = data.drafts.find((d) => d.siteId === o.siteId && d.directoryId === directoryId && d.postId === postId)
        if (earlier?.state === 'writing') fail('draft.writing')
        if (key !== draftToken) fail('confirm.missing')
        draftToken = ''
        await wait(delay * 6) // SEOAIO writes
        const w = written(o)
        const credits = [...w.title].length + [...w.body].length
        if (data.credits !== null) data.credits -= credits
        const d: seoaio.Draft = {
          siteId: o.siteId,
          directoryId,
          postId,
          postTitle: o.post?.title ?? '',
          taskId: id(),
          state: 'done',
          ...w,
          format: o.place.format as seoaio.Draft['format'],
          maxLength: o.place.maxLength,
          credits,
          tool: '',
          problem: '',
          updatedAt: now(),
        }
        data.drafts = [d, ...data.drafts.filter((x) => x !== earlier)]
        return d
      },
      WaitDraft: (directoryId: string, postId: string) =>
        data.drafts.find((d) => d.siteId === here() && d.directoryId === directoryId && d.postId === postId) ?? fail('draft.not_found'),
      Drafts: (directoryId: string) =>
        data.drafts
          .filter((d) => d.siteId === here() && d.directoryId === directoryId && (d.postId === '' || data.posts.some((p) => p.id === d.postId)))
          .map((d) => ({ ...d, postTitle: data.posts.find((p) => p.id === d.postId)?.title ?? d.postTitle })),
      EditDraft: (directoryId: string, postId: string, title: string, body: string) => {
        const d = data.drafts.find((x) => x.siteId === here() && x.directoryId === directoryId && x.postId === postId) ?? fail('draft.not_found')
        if (d.state !== 'done') fail('draft.not_ready')
        if (!body.trim()) fail('draft.empty')
        Object.assign(d, { title: title.trim(), body: body.trim(), characters: [...(d.format === 'html' ? body.replace(/<[^>]+>/g, '') : body.trim())].length, updatedAt: now() })
        return d
      },
      OwnDraft: (directoryId: string, postId: string): seoaio.Draft => {
        const place = places().find((d) => d.id === directoryId) ?? fail('directory.not_found')
        const p = find(data.posts, postId, 'post.not_found')
        if (p.siteId !== here()) fail('post.not_found')
        const earlier = data.drafts.find((x) => x.siteId === here() && x.directoryId === directoryId && x.postId === postId)
        if (earlier && earlier.state !== 'failed') fail('draft.exists')
        if (!p.body.trim()) fail('draft.empty_post')
        const text = compose(p, '')
        const body = place.format === 'html' ? html(text) : place.format === 'plain' ? text.replace(/\[(.+?)\]\(<(.+?)>\)/g, '$1 ($2)').replace(/\*\*/g, '') : text
        const d: seoaio.Draft = {
          siteId: here(),
          directoryId,
          postId,
          postTitle: p.title,
          taskId: '',
          state: 'done',
          title: p.title,
          body,
          format: place.format as seoaio.Draft['format'],
          characters: [...(place.format === 'html' ? body.replace(/<[^>]+>/g, '') : body)].length,
          maxLength: place.maxLength,
          credits: 0,
          tool: '',
          problem: '',
          updatedAt: now(),
        }
        data.drafts = [d, ...data.drafts.filter((x) => x !== earlier)]
        return d
      },
      SignOut: () => {
        data.account = { ...signedOut, server: data.account.server, allowLocal: data.account.allowLocal }
        data.site = ''
        return { everywhere: true }
      },
    },
    Publish: publishing({ data, fail, here, id, now, places, wait, delay }),
    Links: {
      List: () => data.links.filter((l) => l.siteId === here()),
      Add: (list: link.NewLink[]) => {
        for (const n of list)
          put(data.links, { ...n, id: id(), siteId: here(), anchor: '', state: 'waiting', misses: 0, problem: '', checkedAt: null, lostAt: null, createdAt: now() })
        return { added: list.length, known: 0 }
      },
      Check: (key: string) => put(data.links, { ...find(data.links, key, 'link.not_found'), checkedAt: now(), state: 'dofollow', misses: 0, problem: '', anchor: 'link' }),
      CheckAll: async () => {
        for (let done = 1; done <= data.links.length; done++) {
          await wait(delay * 3)
          for (const l of events.get('links:progress') ?? []) l({ done, total: data.links.length })
        }
        return data.links.length
      },
      StopChecking: () => undefined,
      Delete: (key: string) => drop(data.links, key),
    },
  }

  // The listeners of each event that Go sends.
  const events = new Map<string, Set<(p: unknown) => void>>()
  const failures = new Map<string, fault.View>()
  const mock: Mock = {
    calls: [],
    copied: [],
    data,
    failNext: (name, code, ...args) => void failures.set(name, { code, args }),
    emit: (name, payload) => events.get(name)?.forEach((l) => l(payload)),
  }

  const bridge = Object.fromEntries(
    Object.entries(parts).map(([part, methods]) => [
      part,
      Object.fromEntries(
        Object.entries(methods).map(([method, work]) => [
          method,
          async (...args: unknown[]) => {
            const name = `${part}.${method}`
            mock.calls.push({ name, args })
            await wait(delay)
            const failure = failures.get(name)
            failures.delete(name)
            try {
              if (failure) throw failure
              // A copy, as if it had come from Go.
              return structuredClone((await (work as (...a: unknown[]) => unknown)(...args)) ?? null)
            } catch (e) {
              // As the real app hands a fault over: Go writes it as JSON text, Wails puts the text in an Error.
              throw isView(e) ? new Error(JSON.stringify(e)) : e
            }
          },
        ]),
      ),
    ]),
  )
  Object.assign(window, {
    go: { bridge },
    mock,
    runtime: {
      ClipboardSetText: (text: string) => {
        mock.copied.push(text)
        return Promise.resolve(true)
      },
      EventsOnMultiple: (name: string, listener: (p: unknown) => void) => {
        const set = events.get(name) ?? new Set()
        events.set(name, set.add(listener))
        return () => set.delete(listener)
      },
    },
  })
  return mock
}
