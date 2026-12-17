import Taro from '@tarojs/taro'

export const weapp = process.env.TARO_ENV === 'weapp'
const origin = weapp ? MARKET_API.replace(/\/$/, '') : ''
export const money = (cents) => (cents / 100).toFixed(2).replace(/\.00$/, '')
export const photo = (item) =>
  (item.imageUrl?.startsWith('/uploads/') ? origin : '') +
  (item.imageUrl || '/assets/' + item.image + '.png')
export const town = () => Taro.getStorageSync('market-town') || '全部乡镇'
export const message = (title) =>
  Taro.showToast({ title, icon: 'none', duration: 2400 })
export const tab = (name) =>
  Taro.switchTab({ url: '/pages/' + name + '/index' })
export const detail = (id) =>
  Taro.navigateTo({ url: '/pages/detail/index?id=' + encodeURIComponent(id) })
export const confirm = async (title, content) =>
  (await Taro.showModal({ title, content })).confirm
export function clearLogin() {
  Taro.removeStorageSync('token')
  Taro.removeStorageSync('user')
}
/**
 * @param {string} path
 * @param {'GET' | 'POST' | 'PUT' | 'PATCH'} [method]
 * @param {Record<string, unknown>} [data]
 */
export async function api(path, method = 'GET', data) {
  const token = Taro.getStorageSync('token') || ''
  const res = await Taro.request({
    url: origin + '/api' + path,
    method,
    data,
    header: {
      Authorization: 'Bearer ' + token,
      'Content-Type': 'application/json',
    },
  })
  if (res.statusCode >= 400) {
    // 旧会话的延迟响应不能清掉用户刚建立的新会话。
    if (res.statusCode === 401 && Taro.getStorageSync('token') === token)
      clearLogin()
    throw Object.assign(new Error(res.data.error || '暂时无法连接集市'), {
      status: res.statusCode,
    })
  }
  return res.data
}
export async function pageAccount(view = 'basic') {
  if (!Taro.getStorageSync('token')) return null
  try {
    return await api(view === 'saved' ? '/me?include=saved' : '/me?view=basic')
  } catch (e) {
    if (e.status === 401) return null
    throw e
  }
}
export const legal = async () => {
  const c = await api('/config')
  return Taro.showModal({
    title: '交易与隐私说明',
    content:
      '公开展示物品图片、昵称与村镇，消息仅交易双方可读。微信登录用于识别账号。' +
      (c.livePaymentsReady
        ? '商品货款由微信支付处理。请验货后确认收货。客服 ' + c.support
        : '本地体验使用虚构示例和模拟支付。'),
    showCancel: false,
  })
}
export async function login() {
  const user = await pageAccount()
  if (user) return user
  const c = await api('/config')
  if (c.loginMode === 'wechat' && !weapp) throw Error('请在微信小程序中登录')
  const res = await Taro.showModal({
    title: '登录乡邻集',
    content:
      '同意用户协议与隐私说明后，可发布、联系卖家和下单。' +
      (c.paymentMode === 'demo' ? '当前为本地体验，付款均为模拟。' : ''),
    confirmText: '同意登录',
    cancelText: '阅读说明',
  })
  if (!res.confirm) {
    await legal()
    throw Error('可继续浏览闲置')
  }
  const wxLogin = c.loginMode === 'wechat'
  const result = await api(wxLogin ? '/auth/wechat' : '/auth/demo', 'POST', {
    agreed: true,
    ...(wxLogin ? { code: (await Taro.login()).code } : {}),
  })
  Taro.setStorageSync('token', result.token)
  Taro.setStorageSync('user', result.user)
  return result.user
}
export async function uploadPhoto() {
  let base64
  if (weapp) {
    const f = (
      await Taro.chooseMedia({
        count: 1,
        mediaType: ['image'],
        sizeType: ['compressed'],
      })
    ).tempFiles[0]
    if (f.size > 2 * 1024 * 1024) throw Error('图片超过 2MB，请压缩后重试')
    base64 = await new Promise((resolve, reject) =>
      Taro.getFileSystemManager().readFile({
        filePath: f.tempFilePath,
        encoding: 'base64',
        success: (r) => resolve(r.data),
        fail: reject,
      }),
    )
  } else {
    const r = await Taro.chooseImage({ count: 1 })
    const file = await (await fetch(r.tempFilePaths[0])).blob()
    const bm = await createImageBitmap(file),
      canvas = document.createElement('canvas')
    const scale = Math.min(1, 1400 / Math.max(bm.width, bm.height))
    canvas.width = bm.width * scale
    canvas.height = bm.height * scale
    canvas.getContext('2d').drawImage(bm, 0, 0, canvas.width, canvas.height)
    bm.close()
    base64 = canvas.toDataURL('image/jpeg', 0.82).split(',')[1]
  }
  return (await api('/uploads', 'POST', { base64 })).image
}
export async function pay(order) {
  if (!weapp) throw Error('请在微信小程序中支付')
  const r = await api('/payments/prepay', 'POST', { orderId: order.id })
  try {
    // 收银台关闭后主动查单。支付结果由服务端核对微信通知或查单响应后写入。
    await Taro.requestPayment(r.payment)
  } finally {
    await api('/orders/' + order.id + '/actions', 'POST', { action: 'refresh' })
  }
}
