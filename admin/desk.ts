export const sections = {
  products: {
    title: '商品审核',
    tabs: ['待审核', '已审核', '全部'],
    hint: '搜索商品、卖家或村镇',
    detail: '商品详情',
  },
  sellers: {
    title: '卖家入驻',
    tabs: ['待跟进', '已开通', '全部'],
    hint: '搜索卖家、村镇或申请编号',
    detail: '入驻进度',
  },
  orders: {
    title: '交易跟进',
    tabs: ['待跟进', '其他订单', '全部'],
    hint: '搜索订单号、商品或退款单号',
    detail: '订单详情',
  },
  reports: {
    title: '举报处理',
    tabs: ['待处理', '已处理', '全部'],
    hint: '搜索被举报商品、卖家或编号',
    detail: '举报详情',
  },
}
export type Section = keyof typeof sections
export const keys = Object.keys(sections) as Section[]
export const filters = ['todo', 'done', 'all'] as const
export type Filter = (typeof filters)[number]
export interface Item {
  id: string
  title: string
  at: number
  status: string
  seller?: string
  village?: string
  area?: string
  image?: string
  amount?: number
  description?: string
  condition?: string
  reason?: string
  refundNo?: string
  canCollect: boolean
  canRemove: boolean
}
export interface Page {
  preview: boolean
  items: Item[]
  counts: Record<Section, number>
  total: number
  pageSize: number
  page: number
}
const labels: Record<string, string> = {
  pending_review: '待审核',
  available: '在售',
  rejected: '已驳回',
  paused: '暂停展示',
  sold: '已售出',
  reserved: '已预订',
  requested: '待提交资料',
  submitting: '提交中',
  submitted: '微信审核中',
  sign: '待签约',
  verify: '待验证',
  approved: '已开通',
  blocked: '收款受限',
  pending: '待付款',
  paid: '待交付',
  shipping: '自提同步中',
  delivered: '待确认收货',
  completed: '已完成',
  cancelled: '已取消',
  refund_requested: '退款协商中',
  refund_issue: '退款异常',
  refunding: '退款处理中',
  refunded: '已退款',
  settling: '结算中',
  open: '待处理',
  dismiss: '已驳回举报',
  remove: '已下架',
}
export const label = (status: string) => labels[status] || status
export const price = (amount: number) =>
  '¥' + (amount / 100).toFixed(2).replace(/\.00$/, '')
const pad = (n: number) => String(n).padStart(2, '0')
export function stamp(timestamp: number, full = false) {
  if (!timestamp) return '时间未记录'
  const date = new Date(timestamp)
  const today = date.toDateString() === new Date().toDateString()
  const prefix =
    !full && today
      ? '今天'
      : pad(date.getMonth() + 1) + '-' + pad(date.getDate())
  return prefix + ' ' + pad(date.getHours()) + ':' + pad(date.getMinutes())
}

export class DeskError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message)
  }
}

export const explain = (e: unknown) =>
  e instanceof DeskError ? e.message : '连接失败，请稍后重试'

// 凭据仅保留在当前标签页内存。禁止将口令拼入 URL 或交给小程序的登录模块。
let session = ''
export function clearSession() {
  session = ''
}
export async function request<T>(
  path: string,
  method = 'GET',
  body?: object,
  signal?: AbortSignal,
  credential = session,
): Promise<T> {
  const res = await fetch('/api/ops/' + path, {
    method,
    signal,
    cache: 'no-store',
    redirect: 'error',
    headers: {
      'X-Market-Desk': '1',
      'Content-Type': 'application/json',
      ...(credential ? { Authorization: 'Bearer ' + credential } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  const data = await res.json()
  if (!res.ok)
    throw new DeskError(data.error || '暂时无法完成，请稍后重试', res.status)
  return data
}
export async function login(key: string) {
  if (
    location.protocol !== 'https:' &&
    !['localhost', '127.0.0.1', '[::1]'].includes(location.hostname)
  )
    throw Error('请使用 HTTPS 访问工作台')
  const result = await request<{ session: string }>(
    'session',
    'POST',
    undefined,
    undefined,
    key,
  )
  session = result.session
}

export type Action =
  | 'approve'
  | 'reject'
  | 'remove'
  | 'dismiss'
  | 'sync'
  | 'refund'
  | 'reset'
export const actions = {
  approve: [
    '通过上架',
    '确认上架',
    '审核通过后，商品会进入集市，其他乡邻可以查看和下单。',
  ],
  reject: [
    '驳回',
    '确认驳回',
    '卖家会在「我的发布」中看到原因，请说明需要补充或修改的内容。',
  ],
  remove: ['下架商品', '确认下架', '商品将退出集市，处理原因会展示给卖家。'],
  dismiss: [
    '驳回举报',
    '确认驳回举报',
    '保留商品当前状态，并记录本次处理依据。',
  ],
  sync: [
    '同步入驻进度',
    '同步进度',
    '按原申请编号查询入驻状态。若收款资格受限，相关商品会暂停展示。',
  ],
  refund: [
    '查询退款结果',
    '查询原退款单',
    '仅按原退款单号核实状态，不发起退款或分账回退。',
  ],
  reset: [
    '重置演示',
    '重置演示',
    '恢复此演示服务的初始数据，清除本次演示操作。',
  ],
} as const

export function execute(
  action: Action,
  item: Item | null,
  reason: string,
): Promise<{ status?: string }> {
  if (action === 'reset') return request('reset', 'POST')
  if (!item) throw Error('请先选择记录')
  const id = encodeURIComponent(item.id)
  switch (action) {
    case 'approve':
    case 'reject':
      return request('products/' + id, 'POST', {
        approved: action === 'approve',
        reason,
      })
    case 'remove':
    case 'dismiss':
      return request('reports/' + id, 'POST', { resolution: action, reason })
    case 'sync':
      return request('sellers/' + id + '/refresh', 'POST')
    case 'refund':
      return request('orders/' + id + '/refund-status', 'POST')
  }
}
