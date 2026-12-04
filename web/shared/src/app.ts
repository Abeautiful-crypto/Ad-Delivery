import { createGuard, type AppRoute, type AuthStore, type RouteMeta, type User } from './router/guard'

// 统一响应包络。
export interface ApiResult<T> {
  code: string
  message: string
  data: T | null
  request_id: string
}

let reqSeq = 0

// api 调用同源后端；request_id 生成规则与后端一致（铁律 2 追踪链）。
export async function api<T>(
  method: string,
  path: string,
  body?: unknown,
  token?: string | null,
  rid?: string,
): Promise<ApiResult<T>> {
  reqSeq += 1
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    'X-Request-Id': rid ?? `ui-${Date.now()}-${reqSeq}`,
  }
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  return (await res.json()) as ApiResult<T>
}

interface AuthState {
  token: string | null
  user: User | null
  username: string | null
}

const auth: AuthState = { token: null, user: null, username: null }

// fetchMe 从服务端 /auth/me 读取身份，禁止信任前端缓存的角色。
const authStore: AuthStore = {
  get token() {
    return auth.token
  },
  get user() {
    return auth.user
  },
  set user(u: User | null) {
    auth.user = u
  },
  async fetchMe(): Promise<User | null> {
    if (!auth.token) return null
    const res = await api<{ role: string; permissions: string[] }>('GET', '/api/v1/auth/me', undefined, auth.token)
    if (res.code !== 'OK' || !res.data) return null
    return { role: res.data.role, permissions: res.data.permissions }
  },
}

export interface AppDef {
  name: string
  title: string
  defaultUser: string
  prototype: string
  routes: AppRoute[]
}

function el<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag)
  if (text !== undefined) node.textContent = text
  return node
}

function showResult(box: HTMLElement, label: string, result: ApiResult<unknown>, httpNote?: string) {
  box.textContent = ''
  const head = el('div', `${label} → code=${result.code}${httpNote ? ' (' + httpNote + ')' : ''} request_id=${result.request_id}`)
  head.className = result.code === 'OK' ? 'ok' : 'err'
  const pre = el('pre', JSON.stringify(result.data ?? result.message, null, 2))
  box.append(head, pre)
}

// 登录视图：演示账号 + 密码，token 只存内存。
function renderLogin(root: HTMLElement, app: AppDef, afterLogin: () => void) {
  root.textContent = ''
  const card = el('div', undefined)
  card.className = 'card login'
  card.append(el('h2', `${app.title} · 登录`))

  const user = el('input') as HTMLInputElement
  user.value = app.defaultUser
  const pass = el('input') as HTMLInputElement
  pass.type = 'password'
  pass.value = 'demo1234'
  const btn = el('button', '登录')
  const msg = el('div', undefined)

  btn.addEventListener('click', async () => {
    msg.textContent = '登录中…'
    const res = await api<{ token: string; role: string; subject_id: number }>(
      'POST', '/api/v1/auth/login',
      { username: user.value, password: pass.value },
    )
    if (res.code === 'OK' && res.data) {
      auth.token = res.data.token
      auth.username = user.value
      msg.textContent = `登录成功：${res.data.role}`
      afterLogin()
    } else {
      msg.textContent = `登录失败：${res.message}`
      msg.className = 'err'
    }
  })

  card.append(
    el('label', '账号'), user,
    el('label', '密码'), pass,
    btn, msg,
    el('p', '演示账号：adv_demo / media_demo / admin_demo，密码 demo1234'),
  )
  root.append(card)
}

// renderPrototype 原型视图：整页内嵌原型文件（自带交互与跨端联动），悬浮条提供视图切换。
function renderPrototype(root: HTMLElement, app: AppDef, logout: () => void, backToApi: () => void) {
  root.textContent = ''
  const frame = el('iframe') as HTMLIFrameElement
  frame.src = app.prototype
  frame.style.cssText = 'width:100vw;height:100vh;border:0;display:block'
  const bar = el('div')
  bar.className = 'proto-bar'
  bar.append(el('span', `原型视图 · ${app.title}`))
  const apiBtn = el('button', 'API 视图')
  apiBtn.addEventListener('click', backToApi)
  const out = el('button', '退出登录')
  out.addEventListener('click', logout)
  bar.append(apiBtn, out)
  root.append(frame, bar)
}

function renderShell(root: HTMLElement, app: AppDef, logout: () => void, protoMode: boolean) {
  if (protoMode) {
    renderPrototype(root, app, logout, () => renderShell(root, app, logout, false))
    return
  }
  root.textContent = ''
  const layout = el('div', undefined)
  layout.className = 'layout'

  const top = el('header', undefined)
  top.append(el('strong', app.title))
  const who = el('span', `${auth.username} · ${auth.user?.role ?? ''}`)
  const protoBtn = el('button', '原型视图')
  protoBtn.addEventListener('click', () => renderPrototype(root, app, logout, () => renderShell(root, app, logout, false)))
  const out = el('button', '退出')
  out.addEventListener('click', logout)
  top.append(who, protoBtn, out)

  const nav = el('nav', undefined)
  const content = el('main', undefined)
  const result = el('div', undefined)
  result.className = 'result'

  const guard = createGuard(authStore)

  async function navigate(route: AppRoute) {
    const verdict = await guard({ path: route.path, meta: route.meta })
    result.textContent = ''
    content.textContent = ''
    if (verdict === true) {
      nav.querySelectorAll('button').forEach((b) => b.classList.toggle('active', b.textContent === route.name))
      renderPage(content, result, route.name, app.name)
    } else if (verdict.name === 'forbidden') {
      content.append(el('h2', '403 · 无权访问'))
      content.append(el('p', '角色不匹配或缺少权限，该判定来自服务端签发的 JWT claim。'))
    } else {
      renderLogin(root, app, () => renderShell(root, app, logout, true))
    }
  }

  for (const route of app.routes) {
    const item = el('button', route.name)
    item.addEventListener('click', () => void navigate(route))
    nav.append(item)
  }

  layout.append(top, nav, content, result)
  root.append(layout)
  void navigate(app.routes[0])
}

// 各路由对应真实 API 调用；后端未实现的接口如实展示 501。
function renderPage(content: HTMLElement, result: HTMLElement, routeName: string, appName: string) {
  // 同名路由在四端语义不同：admin/contracts=监督，advertiser/contracts=发起。
  const name = appName === 'admin' && routeName === 'contracts' ? 'contracts-supervise' : routeName
  const form = (fields: Array<[string, HTMLInputElement]>, submit: HTMLButtonElement) => {
    const box = el('div', undefined)
    box.className = 'card'
    for (const [label, input] of fields) box.append(el('label', label), input)
    box.append(submit)
    content.append(box)
  }
  const input = (value: string) => {
    const i = el('input') as HTMLInputElement
    i.value = value
    return i
  }

  if (name === 'campaigns') {
    const campaignName = input('双十一推广')
    const budget = input('1000.0000')
    const create = el('button', '创建计划')
    form([['计划名', campaignName], ['预算(DECIMAL)', budget]], create)
    const idInput = input('1')
    const query = el('button', '按 ID 查询')
    form([['计划 ID', idInput]], query)

    create.addEventListener('click', async () => {
      showResult(result, 'POST /advertiser/campaigns',
        await api('POST', '/api/v1/advertiser/campaigns', { name: campaignName.value, budget: budget.value }, auth.token))
    })
    query.addEventListener('click', async () => {
      const res = await api('GET', `/api/v1/advertiser/campaigns/${encodeURIComponent(idInput.value)}`, undefined, auth.token)
      showResult(result, 'GET /advertiser/campaigns/:id', res, res.code === 'NOT_FOUND' ? '跨账户/不存在均为 404，不泄露存在性' : undefined)
    })
  } else if (name === 'contracts') {
    const mediaID = input('2')
    const slotID = input('1')
    const lock = input('3')
    const create = el('button', '发起合约')
    form([['媒体 ID', mediaID], ['广告位 ID', slotID], ['锁量', lock]], create)
    create.addEventListener('click', async () => {
      showResult(result, 'POST /advertiser/contracts',
        await api('POST', '/api/v1/advertiser/contracts',
          { media_id: Number(mediaID.value), slot_id: Number(slotID.value), lock_count: Number(lock.value) }, auth.token))
    })
  } else if (name === 'contract-confirm') {
    const contractID = input('1')
    const confirm = el('button', '确认合约（进入优先池）')
    form([['合约 ID', contractID]], confirm)
    confirm.addEventListener('click', async () => {
      showResult(result, 'POST /media/contracts/:id/confirm',
        await api('POST', `/api/v1/media/contracts/${encodeURIComponent(contractID.value)}/confirm`, {}, auth.token))
    })
  } else if (name === 'audit') {
    const creativeID = input('1')
    const approve = el('button', '通过')
    const reject = el('button', '驳回')
    form([['创意 ID', creativeID]], approve)
    content.lastChild?.appendChild(reject)
    const decide = async (ok: boolean) => {
      showResult(result, `POST /admin/audits/:id/decision (approve=${ok})`,
        await api('POST', `/api/v1/admin/audits/${encodeURIComponent(creativeID.value)}/decision`,
          { approve: ok, reason: ok ? '' : '素材不符合规范' }, auth.token))
    }
    approve.addEventListener('click', () => void decide(true))
    reject.addEventListener('click', () => void decide(false))
  } else if (name === 'contracts-supervise') {
    const box = el('div', undefined)
    box.className = 'card'
    const probe = el('button', '验证：平台发起合约（应 404）')
    box.append(el('p', '平台只监督履约，没有发起合约的入口（铁律 9）。'), probe)
    content.append(box)
    probe.addEventListener('click', async () => {
      showResult(result, 'POST /admin/contracts',
        await api('POST', '/api/v1/admin/contracts', { media_id: 2 }, auth.token), '404 = 该路由不存在，属于预期')
    })
  } else {
    content.append(el('h2', '平台概览'))
    content.append(el('p', '四端权限隔离：广告主不确认合约、媒体不创建计划、平台不发起合约；角色一律来自 JWT claim。'))
    content.append(el('p', '左侧导航切换页面；结果面板展示每次请求的统一响应包络（code / message / data / request_id）。'))
  }
}

export function mountApp(root: HTMLElement, app: AppDef, protoMode = true): void {
  renderLogin(root, app, () => {
    const logout = () => {
      auth.token = null
      auth.user = null
      auth.username = null
      renderLogin(root, app, () => renderShell(root, app, logout, true))
    }
    renderShell(root, app, logout, protoMode)
  })
}
