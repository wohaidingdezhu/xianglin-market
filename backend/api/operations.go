package main

// 调用 begin 时必须已持有 a.mu。操作标记按订单或卖家隔离，支付通知仍能及时入账。
// defer a.begin(key)() 会立即执行 begin 登记操作，函数返回时才运行清理函数。
// 在等待微信的间隙，其他订单仍能操作，同一订单的重复请求则收到 409。
func (a *app) begin(key string) func() {
	ensure(!a.active[key], 409, "正在同步，请稍后刷新")
	a.active[key] = true
	return func() { delete(a.active, key) }
}

// 调用前复制所需字段。回调期间没有业务锁，不能读写 a.db 或交易索引。
// 回滚会替换内存记录并递增 generation，旧响应不能写进已失效的记录。
// 即使微信请求失败也由 defer 恢复锁，再由上层处理错误并释放操作权。
func outsideStore[T any](a *app, run func() T) T {
	generation := a.generation
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		ensure(!a.stopped.Load() && generation == a.generation, 503, "数据暂不可用，请稍后重试")
	}()
	return run()
}

func (a *app) pay(method, path string, body Row) Row {
	return outsideStore(a, func() Row { return a.wx.pay(method, path, body) })
}

func (a *app) shippingAPI(path string, body Row) Row {
	return outsideStore(a, func() Row { return a.wx.shippingAPI(path, body) })
}
