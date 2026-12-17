// 构建时由 config/index.js 注入，在 H5 上使用同源地址。
declare const MARKET_API: string

// 只描述当前订单页实际调用的微信端能力，运行时仍检查可用性。
declare const wx: {
  openBusinessView?: (options: {
    businessType: 'weappOrderConfirm'
    extraData: { transaction_id: string }
    complete: (result: unknown) => void
  }) => void
}
