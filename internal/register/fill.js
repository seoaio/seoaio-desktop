// Fills in the sign-up or submission form of one place for one website. SEOAIO runs it in a
// world of its own in every page of the tab it opened: the page cannot read it. It fills only
// the pages of the place itself, never a field the person changed, never a hidden field, a
// box to tick or a CAPTCHA, and it never sends a form: the person checks it and sends it.
;(function (card) {
  'use strict'
  const host = location.hostname.toLowerCase()
  if (!card.hosts.some((h) => host === h || host.endsWith('.' + h))) return
  if (window.__seoaioFill) return
  window.__seoaioFill = true
  const top = window === window.top

  const tell = (kind) => {
    try {
      // The binding of the app, in this world only.
      globalThis[card.binding](JSON.stringify({ kind }))
    } catch (e) {
      /* the app is gone: nothing to tell */
    }
  }
  const plain = (s) =>
    String(s || '')
      .replace(/([a-z])([A-Z])/g, '$1 $2')
      .toLowerCase()
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .replace(/đ/g, 'd')
      .replace(/[_\-[\].:*]+/g, ' ')
      .replace(/\s+/g, ' ')

  // Everything that names a field: its attributes, its labels, the text just before it.
  function naming(el) {
    const parts = [el.name, el.id, el.placeholder, el.getAttribute('aria-label'), el.getAttribute('autocomplete'), el.title]
    if (el.labels) for (const l of el.labels) parts.push(l.textContent)
    const by = el.getAttribute('aria-labelledby')
    if (by) for (const id of by.split(/\s+/)) parts.push(document.getElementById(id)?.textContent)
    const label = el.closest('label')
    if (label) parts.push(label.textContent)
    // Without a label of its own, the text just before the field names it.
    if (!label && !(el.labels && el.labels.length) && !el.getAttribute('aria-label') && !by) {
      let before = el.previousElementSibling
      if (!before && el.parentElement) before = el.parentElement.previousElementSibling
      if (before && before.textContent && before.textContent.length < 80) parts.push(before.textContent)
    }
    return ' ' + parts.filter(Boolean).map(plain).join(' ') + ' '
  }

  // Hidden fields are traps for programs: a person never fills them.
  function shown(el) {
    if (el.disabled || el.readOnly) return false
    const r = el.getBoundingClientRect()
    const st = getComputedStyle(el)
    if (r.width < 4 || r.height < 4 || st.visibility === 'hidden' || st.display === 'none' || Number(st.opacity) === 0) return false
    if (r.right < 0 || r.bottom < 0 || r.left > document.documentElement.scrollWidth) return false
    return !el.closest('[aria-hidden="true"],[hidden]')
  }

  const short = / tagline|slogan|short desc|one liner|summary|subtitle|pitch|mo ta ngan|tom tat/
  function kindOf(el) {
    const n = naming(el)
    const tag = el.tagName
    const type = (el.type || '').toLowerCase()
    if (type === 'search' || el.closest('[role=search]') || / search | q |tim kiem/.test(n)) return ''
    if (tag === 'SELECT') return /categor|industry|niche|linh vuc|danh muc|nganh/.test(n) ? 'category' : ''
    if (type === 'password') return 'password'
    if (type === 'email' || / e ?mail|correo/.test(n)) return 'email'
    if (type === 'tel' || / phone|telephone| tel |mobile|dien thoai| sdt |hotline/.test(n)) return 'phone'
    if (tag === 'TEXTAREA') return short.test(n) ? 'short' : 'description'
    if (type === 'url' || / website| web site| url |homepage|home page|domain|ten mien|trang web| link /.test(n)) return 'website'
    if (/user ?name| login |nickname| handle |ten dang nhap|tai khoan/.test(n)) return 'username'
    if (short.test(n)) return 'short'
    if (/ desc|about| bio |introduc|gioi thieu|mo ta/.test(n)) return 'description'
    if (/ title |headline|tieu de/.test(n)) return 'title'
    if (/company|business|organi[sz]ation|brand|startup|site name|website name|product name|tool name|app name|project name|cong ty|doanh nghiep|ten website|ten san pham|thuong hieu|ten don vi/.test(n)) return 'company'
    if (/address|street|dia chi/.test(n)) return 'address'
    return ''
  }

  const skipped = ['hidden', 'submit', 'button', 'reset', 'image', 'checkbox', 'radio', 'file', 'range', 'color', 'number', 'date', 'datetime-local', 'month', 'week', 'time']
  const fields = (root) => [...root.querySelectorAll('input, textarea, select')].filter((el) => !skipped.includes((el.type || '').toLowerCase()) && shown(el))

  // The form to fill: the one with a password, or the one with most fields SEOAIO knows.
  function bestForm() {
    const roots = [...document.querySelectorAll('form')]
    if (!roots.length && document.body) roots.push(document.body)
    let best = null
    let score = 0
    for (const root of roots) {
      let s = 0
      for (const el of fields(root)) {
        const k = kindOf(el)
        s += k === 'password' ? 5 : k ? 2 : 0
      }
      if (s > score) {
        best = root
        score = s
      }
    }
    return score >= 2 ? best : null
  }

  // A field gets its value the way typing would give it, so that the scripts of the page see it.
  function put(el, value) {
    if (el.tagName === 'SELECT') {
      const want = plain(value).trim()
      const option = [...el.options].find((o) => {
        const text = plain(o.textContent).trim()
        return o.value && text && want && (text.includes(want) || want.includes(text))
      })
      if (!option) return false
      el.value = option.value
    } else {
      const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
      const text = el.maxLength > 0 ? String(value).slice(0, el.maxLength) : String(value)
      Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, text)
    }
    el.dispatchEvent(new Event('input', { bubbles: true }))
    el.dispatchEvent(new Event('change', { bubbles: true }))
    return true
  }

  const values = {
    password: card.password,
    email: card.email,
    phone: card.phone,
    website: card.website,
    username: card.username,
    title: card.title,
    company: card.name,
    short: card.short,
    description: card.description,
    address: card.address,
    category: card.category,
  }
  const filled = new WeakMap() // element → the value SEOAIO put there
  let form = null
  let toldSent = false
  let toldLogo = false

  function fill() {
    const root = bestForm()
    if (!root) {
      if (top) find()
      return
    }
    form = root
    let count = 0
    let missing = 0
    for (const el of fields(root)) {
      const k = kindOf(el)
      if (!filled.has(el) && k && values[k] && el.value === '' && put(el, values[k])) filled.set(el, el.value)
      const mine = filled.has(el) && el.value === filled.get(el)
      const empty = el.value === '' && (el.required || el.getAttribute('aria-required') === 'true')
      el.style.outline = mine ? '2px solid #16a34a' : empty ? '2px solid #d97706' : ''
      if (mine) count++
      if (empty) missing++
    }
    if (card.logo && !toldLogo) {
      const file = [...root.querySelectorAll('input[type=file]')].find((el) => /logo|icon|image|avatar| anh | hinh |picture|photo/.test(naming(el)) || /image/.test(el.accept || ''))
      if (file) {
        file.setAttribute('data-seoaio-logo', '')
        toldLogo = true
        tell('logo')
      }
    }
    if (top) panel(count ? card.words.filled.replace('{n}', count) : '', missing ? card.words.missing.replace('{n}', missing) : '', card.words.check)
  }

  // No form here: point to the way to one, and go there once, by itself, in this tab.
  const signUp = /sign ?up|register|create (an |your )?account|join|get listed|submit|add (your |a )?(site|listing|business|tool|startup|product|app|link)|list your|dang ky|tao tai khoan|gui (website|thong tin)|them (website|doanh nghiep)/
  function find() {
    const links = [...document.querySelectorAll('a[href], button')].filter((el) => shown(el) && signUp.test(plain(el.textContent + ' ' + (el.getAttribute('aria-label') || ''))))
    for (const el of links.slice(0, 3)) el.style.outline = '2px solid #d97706'
    const first = links.find((el) => el.tagName === 'A' && el.href.startsWith(location.origin + '/') && el.href.split('#')[0] !== location.href.split('#')[0])
    if (first && !sessionStorage.getItem('seoaio-moved')) {
      sessionStorage.setItem('seoaio-moved', '1')
      location.assign(first.href)
      return
    }
    panel(links.length ? card.words.find : card.words.none)
  }

  // A small panel in a corner of the page, apart from its styles.
  let box = null
  function panel(...lines) {
    if (!box) {
      const holder = document.createElement('div')
      holder.style.cssText = 'all:initial;position:fixed;z-index:2147483647;right:16px;bottom:16px'
      box = holder.attachShadow({ mode: 'closed' })
      document.documentElement.appendChild(holder)
    }
    box.replaceChildren()
    const inner = document.createElement('div')
    inner.style.cssText =
      'font:13px/1.45 system-ui,sans-serif;color:#18181b;background:#fff;border:1px solid #d4d4d8;border-radius:10px;box-shadow:0 8px 24px rgba(0,0,0,.18);padding:10px 12px;max-width:300px'
    const head = document.createElement('div')
    head.style.cssText = 'font-weight:600;margin-bottom:2px'
    head.textContent = 'SEOAIO'
    inner.appendChild(head)
    for (const line of lines.filter(Boolean)) {
      const p = document.createElement('div')
      p.textContent = line
      inner.appendChild(p)
    }
    box.appendChild(inner)
  }

  // Sending the form is the person's act; the app only notes that it happened.
  function sent(target) {
    if (toldSent || !form || !form.contains(target)) return
    toldSent = true
    tell('sent')
  }
  document.addEventListener('submit', (e) => sent(e.target), true)
  document.addEventListener(
    'click',
    (e) => {
      const b = e.target instanceof Element && e.target.closest('button, input[type=submit]')
      if (b && (b.type === 'submit' || /sign ?up|register|submit|create|send|dang ky|gui|tao/.test(plain(b.textContent || b.value)))) sent(b)
    },
    true,
  )

  // Pages that draw their form later fill it when it appears.
  let rounds = 0
  let waiting = 0
  const again = () => {
    if (waiting || rounds > 30) return
    waiting = setTimeout(() => {
      waiting = 0
      rounds++
      fill()
    }, 400)
  }
  const start = () => {
    fill()
    new MutationObserver(again).observe(document.documentElement, { childList: true, subtree: true })
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start)
  else start()
})(__CARD__)
