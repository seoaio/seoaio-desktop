// Fills in the sign-up or submission form of one place for one website, or with card.signIn its
// sign-in form with the account the website has there. SEOAIO runs it in a
// world of its own in every page of the tab it opened: the page cannot read it. It fills only
// the pages of the place itself, never a field the person changed, never a hidden field or a
// CAPTCHA. The person ticks the boxes and sends the form; only with card.auto, which the person
// turned on, the script agrees to the terms and sends it, once, after a countdown they can stop.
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

  // Elements of the page and of the web components in it, whose insides a plain search skips.
  function every(root, selector) {
    const out = [...root.querySelectorAll(selector)]
    for (const el of root.querySelectorAll('*')) if (el.shadowRoot && el.localName.includes('-')) out.push(...every(el.shadowRoot, selector))
    return out
  }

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
    // Outside the page itself, however far it is scrolled.
    if (r.right + scrollX < 0 || r.bottom + scrollY < 0 || r.left + scrollX > document.documentElement.scrollWidth) return false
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
    if (/first ?name|given ?name/.test(n) || /^ first /.test(n)) return 'given'
    if (/last ?name|surname|family ?name/.test(n) || /^ (last|ho ?$)/.test(n)) return 'family'
    if (/full ?name|your name|contact|person\b|ho (va |& )?ten|nguoi (lien he|dai dien)/.test(n)) return 'contact'
    if (/ (name|nom|ten) /.test(n)) return 'name'
    return ''
  }

  const skipped = ['hidden', 'submit', 'button', 'reset', 'image', 'checkbox', 'radio', 'file', 'range', 'color', 'number', 'date', 'datetime-local', 'month', 'week', 'time']
  const fields = (root) => every(root, 'input, textarea, select').filter((el) => !skipped.includes((el.type || '').toLowerCase()) && shown(el))

  const signUp = /sign ?up|register|create (an |your |my |new )?account|join|get listed|submit|add (your |a )?(site|listing|business|tool|startup|product|app|link)|list your|dang ky|tao tai khoan|gui (website|thong tin)|them (website|doanh nghiep)|s'inscrire|inscrivez|creer un compte|registrieren|crear cuenta|registrarse|daftar|新規|登録/
  const signIn = new RegExp('log ?in\\b|sign ?in\\b|log ?on\\b|dang nhap|se connecter|connexion|connectez|anmelden|einloggen|iniciar sesion|entrar\\b|masuk|ログイン|サインイン'.normalize('NFD').replace(/[\u0300-\u036f]/g, ''))
  const joins = /sign ?up|register|create (an |your |my |new )?account|join|dang ky|tao tai khoan/
  const signInOnly = /^(log ?in|sign ?in|dang nhap)$/
  // Ways in through another site: the account of the place is not used there.
  const other = /google|facebook|github|apple|twitter|linkedin|microsoft|discord|gitlab|zalo|yahoo| x$/
  const said = (el) => plain(el.textContent || el.value) + ' ' + plain(el.getAttribute('aria-label'))

  // What a form with a password is for: 'in' to sign in, 'up' to sign up, '' for any other form.
  function purpose(root) {
    const all = fields(root)
    const passwords = all.filter((el) => (el.type || '').toLowerCase() === 'password')
    const auto = passwords.map((el) => el.autocomplete)
    if (passwords.length > 1 || auto.includes('new-password')) return 'up'
    const buttons = every(root, 'button, input[type=submit], input[type=button], [role=button]').filter((el) => shown(el) && !other.test(said(el)))
    // The way to send the form says most; a link to the other form is no button of this one.
    const ups = buttons.some((el) => signUp.test(said(el).replace(/^ ?submit ?$/, '')))
    const ins = buttons.some((el) => signIn.test(said(el)))
    if (passwords.length) {
      // Without a form of its own, the buttons of the whole page say little about the field.
      if (root === document.body && auto.includes('current-password')) return 'in'
      if (ups !== ins) return ins ? 'in' : 'up'
      if (auto.includes('current-password')) return 'in'
      if (signIn.test(plain(location.pathname))) return 'in'
      if (signUp.test(plain(location.pathname))) return 'up'
      return all.length <= 2 ? 'in' : 'up'
    }
    // Some places ask for the name first and for the password on the next page.
    const names = all.filter((el) => ['email', 'username'].includes(kindOf(el)))
    // The button may wait, out of sight, for the name; a newsletter on the same page has its own.
    const onward = every(root, 'button, input[type=submit]').some((el) => said(el).trim() && !/subscri|newsletter|nhan tin|search|tim kiem/.test(said(el)))
    const here = plain(location.hostname.replaceAll('.', ' ') + ' ' + location.pathname)
    if (names.length === 1 && all.length === 1 && !ups && (ins || (signIn.test(here) && onward))) return 'in'
    return ''
  }

  // The form to fill: the one with a password, or the one with most fields SEOAIO knows. The
  // form of the other kind, often in the head of every page, is left alone.
  function bestForm() {
    const roots = every(document, 'form')
    if (document.body && (!roots.length || (signing() && !roots.some((el) => purpose(el) === 'in')))) roots.push(document.body)
    let best = null
    let score = 0
    for (const root of roots) {
      const use = purpose(root)
      if (signing() ? use !== 'in' : use === (card.signIn ? 'up' : 'in')) continue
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

  // A person's name in its two parts: Vietnamese names put the family first.
  function split(whole) {
    const parts = String(whole || '').trim().split(/\s+/).filter(Boolean)
    if (parts.length < 2) return { given: parts[0] || '', family: '' }
    const family = /^(nguyen|tran|le|pham|hoang|huynh|phan|vu|vo|dang|bui|do|ho|ngo|duong|ly|dinh|truong|mai|trinh|cao|luong|ta|to|lam|chu)$/
    if (family.test(plain(parts[0]).trim())) return { given: parts.slice(1).join(' '), family: parts[0] }
    return { given: parts.slice(0, -1).join(' '), family: parts.at(-1) }
  }

  const values = {
    password: card.password,
    login: card.login,
    email: card.email,
    phone: card.phone,
    website: card.website,
    username: card.username,
    title: card.title,
    company: card.name,
    contact: card.contact,
    ...split(card.contact),
    short: card.short,
    description: card.description,
    address: card.address,
    category: card.category,
  }
  const filled = new WeakMap() // element → the value SEOAIO put there
  // Fields the person changed, also to nothing, are theirs. A page that starts late may empty
  // a field by itself: SEOAIO fills that one in again, a few times at most.
  const touched = new WeakSet()
  const tries = new WeakMap()
  document.addEventListener('input', (e) => e.isTrusted && touched.add(e.composedPath()[0]), true)
  // Once the person sent the sign-in form, the next forms of the place are there to submit to;
  // the sign-in form comes back when the place did not take the name or the password.
  const signed = () => {
    try {
      return sessionStorage.getItem('seoaio-signed') === '1'
    } catch (e) {
      return false
    }
  }
  // Places that take a website without an account have no way to sign in: their form is filled
  // in as it is, once the page had time to show one.
  let open = false
  const signing = () => card.signIn && !signed() && !open
  let form = null
  let toldSent = false
  let toldLogo = false

  function fill() {
    const root = bestForm()
    if (!root) {
      if (top && !(card.signIn && signed()) && !read('seoaio-did')) find()
      return
    }
    form = root
    let count = 0
    let missing = 0
    const entry = purpose(root) === 'in'
    // A bare "name" is the person where an account is made or the name of the thing is asked
    // for as well, and otherwise the thing itself.
    const kinds = fields(root).map(kindOf)
    const person = purpose(root) === 'up' || kinds.includes('company') || kinds.includes('title')
    values.name = person ? card.contact || (purpose(root) === 'up' ? card.name : '') : card.name
    for (const el of fields(root)) {
      let k = kindOf(el)
      // To sign in, only the name and the password; one field often takes the name or the email.
      if (entry && k !== 'password') k = k === 'email' && el.type === 'email' ? 'email' : k ? 'login' : ''
      const n = tries.get(el) || 0
      if (!touched.has(el) && n < 4 && k && values[k] && el.value === '' && put(el, values[k])) {
        filled.set(el, el.value)
        tries.set(el, n + 1)
      }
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
    if (top && card.auto) {
      const lines = act(root, count, missing)
      if (lines) return panel(...lines)
    }
    if (top) panel(count ? card.words.filled.replace('{n}', count) : '', missing ? card.words.missing.replace('{n}', missing) : '', card.words.check)
  }

  const born = Date.now()
  const pressable = 'a, button, [role=button], [onclick], summary'

  // No form here: point to the way to one, and go there once, by itself, in this tab.
  const ours = (el) => {
    if (el.tagName !== 'A' || el.href.split('#')[0] === location.href.split('#')[0]) return false
    if (!card.signIn) return el.href.startsWith(location.origin + '/')
    // Many places sign people in on a subdomain of their own.
    const h = el.hostname.toLowerCase()
    return (el.protocol === 'https:' || el.origin === location.origin) && card.hosts.some((x) => h === x || h.endsWith('.' + x))
  }
  function find() {
    const want = card.signIn ? signIn : signUp
    const here = location.href.split('#')[0]
    const all = every(document, pressable)
    const named = all.filter((el) => {
      const text = said(el)
      // On the sign-in page itself, the link to it in the menu leads nowhere.
      return text.length < 200 && want.test(text) && !(card.signIn && (other.test(text) || (el.tagName === 'A' && el.href.split('#')[0] === here && !el.hash)))
    })
    // Some pages make their button from plain text.
    if (card.signIn && !named.length) named.push(...[...document.querySelectorAll('span, div, li')].filter((el) => el.textContent.trim().length < 20 && signInOnly.test(plain(el.textContent).trim())).slice(-1))
    const links = named.filter(shown)
    for (const el of links.slice(0, 3)) el.style.outline = '2px solid #16a34a'
    // Never the same way twice: some places send the person back to where they were.
    const moved = (sessionStorage.getItem('seoaio-moved') || '').split('\n').filter(Boolean)
    const ways = (list) => list.filter((el) => ours(el) && !moved.includes(el.href))
    // On a narrow window the link to sign in is often in a closed menu; its address still holds.
    let next = ways(links)
    if (card.signIn && !links.length) next = ways(named)
    // The way to sign up is sometimes only on the sign-in page.
    if (!card.signIn && !next.length) next = ways(all.filter((el) => shown(el) && said(el).length < 200 && signIn.test(said(el)) && !other.test(said(el))))
    // A place that wants an account first shows its sign-in page: there, on to the sign-up page.
    const first = (!card.signIn && signIn.test(plain(location.pathname)) && next.find((el) => joins.test(said(el)))) || next[0]
    if (first && moved.length < 4) {
      // The page after a move may still be drawing its form.
      if (moved.length && Date.now() - born < 3000) return again()
      sessionStorage.setItem('seoaio-moved', [...moved, first.href].join('\n'))
      location.assign(first.href)
      return
    }
    if (card.signIn && !links.length) {
      const by = all.filter((el) => said(el).length < 200 && shown(el) && other.test(said(el)) && signIn.test(plain(el.textContent) + ' ' + plain(location.pathname)))
      if (by.length) return panel(card.words.other)
      if (!named.length && !signIn.test(plain(location.pathname))) {
        if (Date.now() - born < 3000) return again()
        open = true
        if (bestForm()) return fill()
        open = false
      }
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
      const p = document.createElement(line.press ? 'button' : 'div')
      p.textContent = line.press ? line.text : line
      if (line.press) {
        p.style.cssText = 'font:inherit;font-weight:600;margin-top:8px;padding:4px 12px;border:1px solid #d4d4d8;border-radius:6px;background:#fff;color:#18181b;cursor:pointer'
        p.addEventListener('click', (e) => e.isTrusted && line.press())
      }
      inner.appendChild(p)
    }
    box.appendChild(inner)
  }

  const within = (el) => {
    for (let at = el; at; at = at.parentNode || at.host) if (at === form) return true
    return false
  }

  // ---- Sending the form, only with card.auto ----

  const hidden = 'input[name="g-recaptcha-response"], textarea[name="g-recaptcha-response"], textarea[name="h-captcha-response"], input[name="cf-turnstile-response"], input[name="altcha"]'
  const puzzles =
    'iframe[src*="recaptcha/api2/anchor"], iframe[src*="recaptcha/enterprise/anchor"], iframe[src*="hcaptcha.com"], iframe[src*="challenges.cloudflare.com"], .g-recaptcha, .h-captcha, .cf-turnstile, altcha-widget, img[src*="captcha" i]'
  // A CAPTCHA that shows and is not solved yet. SEOAIO never touches it.
  function puzzle(root) {
    if (every(root, 'input').some((el) => /captcha|security code|ma (xac nhan|bao ve|bao mat)/.test(naming(el)) && shown(el) && el.value === '')) return true
    if (every(document, hidden).some((el) => el.value !== '')) return false
    return every(document, puzzles).some((el) => !el.closest('.grecaptcha-badge') && el.dataset.size !== 'invisible' && el.getBoundingClientRect().height > 4)
  }

  const terms = /terms|condition|privacy|policy|agree|accept|consent|dieu khoan|dong y|chinh sach|quy dinh/
  const news = /newsletter|updates|up to date|offers|marketing|promotion|partner|subscri|e ?mail me|receive|notify|nhan (tin|email|thong bao|uu dai)|khuyen mai|uu dai|remember|keep me|stay/
  // Ticks the boxes that agree to the terms of the place. News, offers and boxes that say
  // anything else are left as they are.
  function agree(root) {
    for (const el of every(root, 'input[type=checkbox]')) {
      if (el.checked || el.disabled || touched.has(el) || ticked.has(el)) continue
      const label = (el.labels && el.labels[0]) || el.closest('label')
      if (!shown(el) && !(label && shown(label))) continue
      const beside = [el.nextSibling, el.nextElementSibling, el.parentElement].map((x) => (x && x.textContent.trim().length < 400 ? plain(x.textContent) : ''))
      const text = naming(el) + (label ? '' : beside.join(' '))
      if (!terms.test(text) || news.test(text)) continue
      ticked.add(el)
      ;(shown(el) ? el : label).click()
    }
  }
  const ticked = new WeakSet()

  // Nothing that costs money is ever sent.
  const pays = (root, button) =>
    every(root, '[autocomplete^="cc-"], input[name*="card" i][name*="number" i]').length > 0 ||
    every(document, 'iframe[src*="js.stripe.com"], iframe[src*="paypal.com"]').some((el) => el.getBoundingClientRect().height > 20) ||
    /[$€£₫]\s?\d|\d\s?([$€£₫]|usd|vnd)|\bpay\b|\bbuy\b|checkout|purchase|\border\b|upgrade|thanh toan|\bmua\b/.test(said(button))

  // The button that sends the form, when there is no doubt which one it is.
  function sender(root) {
    const all = every(root, 'button, input[type=submit]').filter((el) => shown(el) && !other.test(said(el)) && !/cancel|back|delete|preview|draft|upload|huy|quay lai|xoa|tai len/.test(said(el)))
    const submits = all.filter((el) => el.type === 'submit')
    const named = (submits.length ? submits : all).filter((el) => signUp.test(said(el)) || signIn.test(said(el)) || /continue|next|send|create|tiep tuc|gui|tao/.test(said(el)))
    // A button to sign in belongs to the sign-in form alone.
    const right = (el) => purpose(root) === 'in' || !signIn.test(said(el))
    if (named.length === 1) return right(named[0]) ? named[0] : null
    return submits.length === 1 && right(submits[0]) ? submits[0] : null
  }

  // Choices between several things, such as a plan, that nobody made yet.
  function unchosen(root) {
    const groups = new Map()
    for (const el of every(root, 'input[type=radio]')) if (el.name) groups.set(el.name, groups.get(el.name) || el.checked || false)
    return [...groups.values()].filter((made) => !made).length
  }

  const read = (key) => {
    try {
      return sessionStorage.getItem(key) || ''
    } catch (e) {
      return ''
    }
  }
  const sign = (root) => location.pathname + '|' + purpose(root) + '|' + fields(root).map((el) => el.name || el.id || el.type).join(',')
  const delay = 5000
  let due = 0
  let stopped = false
  let pressing = false
  let tick = 0
  let done = false

  // What to say about a form that SEOAIO sends; it sends it when the time comes. Nothing when
  // the form is for the person: SEOAIO is not sure what it is for.
  function act(root, count, missing) {
    const use = purpose(root)
    const kinds = fields(root).filter((el) => filled.has(el)).map(kindOf)
    const known = use === 'in' ? card.signIn : use === 'up' ? kinds.includes('password') : kinds.includes('website')
    const button = known && count ? sender(root) : null
    if (!button || pays(root, button)) {
      due = 0
      if (done) return [card.words.done]
      return count ? [card.words.filled.replace('{n}', count), card.words.hand] : null
    }
    const did = read('seoaio-did').split('\n')
    // Once for each form: what a place refused is for the person to look at.
    if (did.includes(sign(root))) return verdictOf ? [card.words.refused] : null
    if (did.length > 6) return null
    if (stopped) return [card.words.stopped]
    if (use !== 'in') agree(root)
    const wrong = every(root, 'input, textarea, select').filter((el) => el.willValidate && !el.validity.valid && !/captcha/.test(naming(el))).length + unchosen(root)
    if (missing || wrong) {
      due = 0
      return [card.words.filled.replace('{n}', count), card.words.missing.replace('{n}', Math.max(missing, wrong)), card.words.wait]
    }
    if (puzzle(root)) {
      due = 0
      return [card.words.filled.replace('{n}', count), card.words.captcha]
    }
    if (button.disabled || button.getAttribute('aria-disabled') === 'true') {
      due = 0
      return [card.words.filled.replace('{n}', count), card.words.wait]
    }
    if (!due) due = Date.now() + delay
    const left = Math.ceil((due - Date.now()) / 1000)
    if (left > 0) {
      clearTimeout(tick)
      tick = setTimeout(fill, 1000)
      return [card.words.sending.replace('{n}', left), { text: card.words.stop, press: () => ((stopped = true), fill()) }]
    }
    sessionStorage.setItem('seoaio-did', [...did, sign(root)].join('\n').trim())
    sessionStorage.setItem('seoaio-sent', JSON.stringify({ sign: sign(root), use, at: Date.now() }))
    pressing = true
    form = root
    if (use === 'in') sessionStorage.setItem('seoaio-signed', '1')
    button.click()
    pressing = false
    setTimeout(verdict, 6000)
    return [card.words.filled.replace('{n}', count)]
  }

  // Whether the place took the form: it is gone from the page. Then the place counts as sent.
  let verdictOf = false
  function verdict() {
    const last = read('seoaio-sent')
    if (!last) return
    sessionStorage.removeItem('seoaio-sent')
    const { sign: was, use, at } = JSON.parse(last)
    if (Date.now() - at > 120000) return
    const still = [...every(document, 'form'), document.body].some((root) => root && fields(root).length > 0 && sign(root) === was)
    if (still) {
      verdictOf = true
      return panel(card.words.refused)
    }
    if (use === 'in') return
    done = true
    tell('sent')
    panel(card.words.done)
  }
  // The person types: the countdown starts anew once they are done.
  if (card.auto) document.addEventListener('input', (e) => e.isTrusted && (due = 0), true)

  // Noting that the person sent the form.
  function sent(target) {
    if (pressing) return // the place has yet to take it
    if (toldSent || !form || !within(target)) return
    if (purpose(form) === 'in') {
      // Signing in is no submission: the place stays as it is noted.
      if (card.signIn) sessionStorage.setItem('seoaio-signed', '1')
      return
    }
    toldSent = true
    tell('sent')
  }
  document.addEventListener('submit', (e) => sent(e.composedPath()[0]), true)
  document.addEventListener(
    'click',
    (e) => {
      const at = e.composedPath()[0]
      const b = at instanceof Element && at.closest('button, input[type=submit]')
      if (b && (b.type === 'submit' || /sign ?up|sign ?in|log ?in|register|submit|create|send|dang ky|dang nhap|gui|tao/.test(plain(b.textContent || b.value)))) sent(b)
    },
    true,
  )

  // Pages that draw their form later fill it when it appears, also when the person opens it
  // long after; a page that never stops moving is looked at less often.
  let rounds = 0
  let waiting = 0
  function again() {
    if (waiting) return
    waiting = setTimeout(
      () => {
        waiting = 0
        rounds++
        fill()
      },
      rounds > 30 ? 2000 : 400,
    )
  }
  const start = () => {
    fill()
    new MutationObserver(again).observe(document.documentElement, { childList: true, subtree: true })
    // A form that a page only uncovers, or a value it takes back, changes nothing in the tree.
    setTimeout(again, 1000)
    setInterval(again, 2500)
    if (top && card.auto && read('seoaio-sent')) setTimeout(verdict, 3000)
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start)
  else start()
})(__CARD__)
