import builtin from '../../../internal/directory/directories.json'
import type { directory, fault, link, post, seoaio, settings, talk, website } from '../api'

// Stands in for the Go side in a normal browser and in tests. It keeps invented data in
// memory and reaches nothing. The real rules are in Go and tested there; this copies only
// what the interface needs to be looked at.

const fail = (code: string, ...args: unknown[]): never => {
  throw { code, args } satisfies fault.View
}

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
}

interface Data {
  websites: website.Website[]
  posts: post.Post[]
  threads: talk.Thread[]
  links: link.Link[]
  own: directory.Directory[]
  marks: Record<string, directory.Mark>
  settings: settings.Settings
  account: seoaio.Account
}

const signedOut: seoaio.Account = { signedIn: false, server: 'https://seoaio.example', allowLocal: false, workspaceId: '', workspaceName: '', device: '', signedInAt: null }

/** The websites of the workspace on SEOAIO, in the example. */
const seoaioSites = [{ siteId: 's1', siteName: 'Cà phê Đồi Gió', domain: 'doigio.example' }]

const noProfile = { short: '', long: '', category: '', email: '', phone: '', address: '', logoPath: '' }

export const site = (id: string, part: Partial<website.Website> = {}): website.Website => ({
  id,
  name: id,
  url: `https://${id}.example`,
  kind: 'wordpress',
  username: 'bien-tap',
  passwordSet: true,
  postUrl: '',
  allowLocal: false,
  profile: noProfile,
  createdAt: ago(900),
  ...part,
})

const empty = (): Data => ({ websites: [], posts: [], threads: [], links: [], own: [], marks: {}, settings: { language: 'vi', theme: 'light' }, account: signedOut })

const example = (): Data => ({
  account: signedOut,
  settings: { language: (new URLSearchParams(location.search).get('lang') ?? 'vi') as 'vi', theme: (new URLSearchParams(location.search).get('theme') ?? 'light') as 'light' },
  websites: [
    site('w1', {
      name: 'Cà phê Đồi Gió',
      url: 'https://doigio.example',
      profile: {
        short: 'Cà phê rang mộc từ Cầu Đất, giao toàn quốc trong 48 giờ.',
        long: 'Đồi Gió là xưởng rang nhỏ ở Đà Lạt. Chúng tôi mua hạt trực tiếp từ mười hai hộ trồng cà phê ở Cầu Đất, rang theo từng đơn và ghi rõ ngày rang trên mỗi gói.',
        category: 'Thực phẩm và đồ uống',
        email: 'lienhe@doigio.example',
        phone: '0263 000 0000',
        address: '12 đường Ví Dụ, Đà Lạt',
        logoPath: '',
      },
    }),
    site('w2', { name: 'Blog pha chế', url: 'https://blog.phache.example' }),
    site('w3', { name: 'Trang Blogspot', url: 'https://doigio-ghichep.example', kind: 'other', username: '', passwordSet: false, postUrl: 'https://www.blogger.com/' }),
  ],
  posts: [
    {
      id: 'p1',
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
    { id: 'p2', title: 'Chọn máy xay tay dưới hai triệu đồng', body: 'Nội dung.', link: '', linkText: '', tags: [], versions: [], createdAt: ago(200), updatedAt: ago(190) },
  ],
  threads: [
    {
      id: 't1',
      url: 'https://voz.vn/t/xin-tu-van-may-pha-ca-phe-duoi-5-trieu.1/',
      title: 'Xin tư vấn máy pha cà phê dưới 5 triệu',
      keyword: 'máy pha cà phê',
      state: 'to_answer',
      reply: 'Với 5 triệu thì nên chia ngân sách: máy xay tốt quan trọng hơn máy pha.\nMình đang dùng phin và V60, ngày hai ly thì vẫn ổn.',
      createdAt: ago(8),
      updatedAt: ago(3),
    },
    {
      id: 't2',
      url: 'https://www.reddit.com/r/Coffee/comments/example',
      title: 'Is Cầu Đất arabica worth trying?',
      keyword: 'Vietnam arabica',
      state: 'to_answer',
      reply: '',
      createdAt: ago(9),
      updatedAt: ago(9),
    },
    {
      id: 't3',
      url: 'https://tinhte.vn/thread/example',
      title: 'Bảo quản hạt cà phê sau khi mở gói',
      keyword: 'bảo quản cà phê',
      state: 'answered',
      reply: 'Hũ kín, tránh nắng, dùng trong ba tuần.',
      createdAt: ago(80),
      updatedAt: ago(70),
    },
  ],
  links: [
    {
      id: 'l1',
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
    'w1/trang-vang': { state: 'approved', day: '2026-12-02', note: 'Duyệt sau 3 ngày' },
    'w1/hotfrog-vn': { state: 'sent', day: '2026-12-18', note: '' },
    'w1/curlie': { state: 'rejected', day: '2026-11-20', note: 'Sai mục' },
  },
})

const blankVersion = (websiteId: string, intro: string): post.Version => ({ websiteId, intro, state: 'open', remoteUrl: '', sentAs: '', sentAt: null })

export function install({ empty: isEmpty = false } = {}): Mock {
  const data = isEmpty ? empty() : example()
  const delay = isEmpty ? 0 : 150
  let count = 0
  let token = ''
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
  const changeVersion = (postId: string, v: post.Version) => {
    const p = find(data.posts, postId, 'post.not_found')
    put(data.posts, { ...p, versions: p.versions.map((x) => (x.websiteId === v.websiteId ? v : x)) })
    return v
  }

  const parts: Record<string, Record<string, (...args: never[]) => unknown>> = {
    App: {
      Info: () => ({ version: '1.0.0', dataDir: '/Users/ban/Library/Application Support/SEOAIO' }),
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
      SaveProfile: (key: string, profile: website.Profile) => void put(data.websites, { ...find(data.websites, key, 'website.not_found'), profile }),
      Delete: (key: string) => drop(data.websites, key),
      Test: () => ({ name: 'Biên tập viên', canPublish: true }),
      PickLogo: () => '/Users/ban/Pictures/logo.png',
    },
    Posts: {
      List: () => data.posts,
      Save: (p: post.Input) => {
        if (!p.title.trim()) fail('post.needs_title')
        const old = data.posts.find((x) => x.id === p.id)
        return put(data.posts, {
          ...p,
          id: p.id || id(),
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
    Talks: {
      Languages: () => ['de', 'en', 'es', 'fr', 'ja', 'ko', 'vi'],
      Build: (q: talk.Query): talk.Search[] =>
        [
          ['questions', 'Google', `${q.keyword} ("có ai" OR "nên mua" OR "xin tư vấn" OR "cho hỏi")`],
          ['forums', 'Google', `${q.keyword} (inurl:forum OR inurl:threads OR inurl:viewtopic)`],
          ['reddit', 'Google', `${q.keyword} site:reddit.com`],
          ['local_forums', 'Google', `${q.keyword} (site:voz.vn OR site:tinhte.vn)`],
          ['questions', 'Bing', `${q.keyword} ("có ai" OR "nên mua")`],
          ['inside', 'Quora', q.keyword],
        ].map(([name = '', place = '', query = ''], i) => ({ name, place, query, url: `https://search.example/${i}?q=${encodeURIComponent(query)}` })),
      List: () => data.threads,
      Save: (x: talk.Input) => {
        if (!x.url.trim()) fail('address.invalid')
        const old = data.threads.find((o) => o.id === x.id)
        return put(data.threads, { ...x, id: x.id || id(), title: x.title || x.url, createdAt: old?.createdAt ?? now(), updatedAt: now() })
      },
      Delete: (key: string) => drop(data.threads, key),
    },
    Directories: {
      List: (websiteId: string) =>
        [...data.own, ...(builtin as Omit<directory.Directory, 'own' | 'note'>[]).map((d) => ({ ...d, own: false, note: '' }))].map((d) => ({
          ...d,
          mark: data.marks[`${websiteId}/${d.id}`] ?? { state: 'to_do', day: '', note: '' },
        })),
      Save: (d: directory.Input) => put(data.own, { ...d, id: d.id || id(), name: d.name || new URL(d.url).host, own: true, checked: '' }),
      Delete: (key: string) => drop(data.own, key),
      SaveMark: (websiteId: string, key: string, mark: directory.Mark) => void (data.marks[`${websiteId}/${key}`] = mark),
      Import: () => ({ added: 12, known: 3, skipped: [{ line: 7, problem: { code: 'address.invalid', args: [] } }] }),
      Export: () => '/Users/ban/Documents/seoaio-directory.csv',
    },
    SEOAIO: {
      Status: () => data.account,
      SignIn: async (server: string, allowLocal: boolean) => {
        if (!server.startsWith('https://') && !allowLocal) fail('seoaio.needs_https')
        await wait(delay * 4) // the person agrees in the browser
        data.account = { signedIn: true, server, allowLocal, workspaceId: 'ws1', workspaceName: 'Xưởng Đồi Gió', device: 'MacBook của Lan', signedInAt: now() }
        return data.account
      },
      CancelSignIn: () => undefined,
      ReviewLinks: (): seoaio.Review => {
        if (!data.account.signedIn) fail('seoaio.not_signed_in')
        const groups = seoaioSites
          .map((site) => ({
            ...site,
            links: data.links.filter((l) => new URL(l.target).hostname.replace(/^www\./, '') === site.domain).map(({ source, target, note }) => ({ source, target, note })),
          }))
          .filter((g) => g.links.length > 0)
        const sent = groups.reduce((n, g) => n + g.links.length, 0)
        token = id()
        return { token, workspace: data.account.workspaceName, batch: { server: data.account.server, workspaceId: data.account.workspaceId, groups }, skipped: data.links.length - sent }
      },
      SendLinks: (key: string): seoaio.Sent => {
        if (key !== token) fail('confirm.missing')
        token = ''
        const total = data.links.filter((l) => seoaioSites.some((s) => new URL(l.target).hostname === s.domain)).length
        return { added: total, known: 0 }
      },
      SignOut: () => {
        data.account = { ...signedOut, server: data.account.server, allowLocal: data.account.allowLocal }
        return { everywhere: true }
      },
    },
    Links: {
      List: () => data.links,
      Add: (list: link.NewLink[]) => {
        for (const n of list) put(data.links, { ...n, id: id(), anchor: '', state: 'waiting', misses: 0, problem: '', checkedAt: null, lostAt: null, createdAt: now() })
        return { added: list.length, known: 0 }
      },
      Check: (key: string) => put(data.links, { ...find(data.links, key, 'link.not_found'), checkedAt: now(), state: 'dofollow', misses: 0, problem: '', anchor: 'link' }),
      CheckAll: async () => {
        for (let done = 1; done <= data.links.length; done++) {
          await wait(delay * 3)
          for (const l of listeners) l({ done, total: data.links.length })
        }
        return data.links.length
      },
      StopChecking: () => undefined,
      Delete: (key: string) => drop(data.links, key),
    },
  }

  const listeners = new Set<(p: unknown) => void>()
  const failures = new Map<string, fault.View>()
  const mock: Mock = { calls: [], copied: [], data, failNext: (name, code, ...args) => void failures.set(name, { code, args }) }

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
            if (failure) throw failure
            // A copy, as if it had come from Go.
            return structuredClone((await (work as (...a: unknown[]) => unknown)(...args)) ?? null)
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
      EventsOnMultiple: (_: string, listener: (p: unknown) => void) => {
        listeners.add(listener)
        return () => listeners.delete(listener)
      },
    },
  })
  return mock
}
