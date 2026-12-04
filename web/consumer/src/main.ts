import { api } from '../../shared/src/app'
import { renderPayload, TOUCH_SIZES, TOUCH_TYPES, type TouchAd, type TouchType } from './touch'
import '../../shared/src/ui.css'

const rootEl = document.getElementById('app')
if (!rootEl) throw new Error('#app not found')
const root: HTMLElement = rootEl

function el<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag)
  if (text !== undefined) node.textContent = text
  return node
}

function bar(label: string, buttons: Array<[string, () => void]>): HTMLDivElement {
  const bar = el('div')
  bar.className = 'proto-bar'
  bar.append(el('span', label))
  for (const [text, onClick] of buttons) {
    const b = el('button', text)
    b.addEventListener('click', onClick)
    bar.append(b)
  }
  return bar
}

// 原型视图：整页内嵌 C 端原型（触点体验 / 行为数据 / 跨端联动）。
function renderPrototype(): void {
  root.textContent = ''
  const frame = el('iframe') as HTMLIFrameElement
  frame.src = '/prototypes/04_C端用户.html'
  frame.style.cssText = 'width:100vw;height:100vh;border:0;display:block'
  root.append(frame, bar('原型视图 · C 端用户', [['触点回传演示', renderDemo]]))
}

// 触点回传演示：四类触点 + 曝光/点击独立回传 + 公益兜底（FR-C01~C05）。
function renderDemo(): void {
  root.textContent = ''

  let seq = 0
  const nextRequestID = (): string => `c-${Date.now()}-${++seq}`

  let current: TouchAd | null = null
  let touch: TouchType = 'splash'

  const touchRow = el('div')
  touchRow.className = 'touch-row'
  const pick = (t: TouchType): void => {
    touch = t
    touchRow.querySelectorAll('button').forEach((b) => b.classList.toggle('active', b.textContent === t))
  }
  for (const t of TOUCH_TYPES) {
    const b = el('button', t)
    b.addEventListener('click', () => pick(t))
    touchRow.append(b)
  }
  pick('splash')

  const stage = el('div')
  stage.className = 'stage'
  const info = el('div')
  const result = el('div')
  result.className = 'result'

  const render = (): void => {
    const payload = renderPayload(current, touch)
    const size = TOUCH_SIZES[payload.touch]
    stage.textContent = ''
    const box = el('div', payload.fallback ? '公益兜底（PSA，不扣费）' : '广告素材')
    box.className = 'ad'
    box.style.width = `${Math.min(size.width, 320)}px`
    box.style.height = `${Math.round((Math.min(size.width, 320) / size.width) * size.height)}px`
    stage.append(box)

    info.textContent = ''
    info.append(
      el('div', `request_id: ${payload.requestId || nextRequestID()}`),
      el('div', `触点: ${payload.touch} · 尺寸 ${size.width}×${size.height}`),
      el('div', `素材: ${payload.objectKey ?? '-'}`),
      el('div', `落地页: ${payload.landingUrl ?? '-'}`),
    )
    current = payload
  }

  const track = async (eventType: 'IMPRESSION' | 'CLICK'): Promise<void> => {
    if (!current) return
    const requestID = current.requestId || nextRequestID()
    current.requestId = requestID
    const res = await api<unknown>('POST', '/api/v1/open/events', {
      event_type: eventType,
      unit_id: 0,
      creative_id: 0,
      amount: '0.0000',
    }, null, requestID)
    result.textContent = ''
    const head = el('div', `回传 ${eventType} → code=${res.code} request_id=${res.request_id}`)
    head.className = res.code === 'OK' ? 'ok' : 'err'
    result.append(head, el('pre', JSON.stringify(res.data ?? res.message, null, 2)))
  }

  const controls = el('div')
  controls.className = 'card'
  const requestBtn = el('button', '请求广告')
  requestBtn.addEventListener('click', async () => {
    // 竞价端点当前为 501 占位：C 端如实展示状态并走公益兜底（FR-C05）。
    const res = await api<unknown>('POST', '/api/v1/open/bid', { touch, width: TOUCH_SIZES[touch].width }, null)
    current = res.code === 'OK' && res.data
      ? { requestId: res.request_id, touch, objectKey: null, landingUrl: null, fallback: false }
      : null
    render()
    if (res.code !== 'OK') {
      result.textContent = ''
      const head = el('div', `POST /open/bid → ${res.code}（无竞价结果，走公益兜底）`)
      head.className = 'err'
      result.append(head)
    }
  })
  const impressionBtn = el('button', '回传曝光')
  impressionBtn.addEventListener('click', () => void track('IMPRESSION'))
  const clickBtn = el('button', '回传点击')
  clickBtn.addEventListener('click', () => void track('CLICK'))
  controls.append(requestBtn, impressionBtn, clickBtn)

  const head = el('h2', 'C 端广告触点演示')
  const note = el('p', '四类触点（开屏/信息流/横幅/激励视频）；曝光与点击独立回传；无广告可投时展示公益内容且不产生扣费；C 端不感知竞价、不参与计费。')

  root.append(
    bar('触点回传演示 · C 端', [['原型视图', renderPrototype]]),
    head, note, touchRow, controls, stage, info, result,
  )
  render()
}

renderPrototype()
