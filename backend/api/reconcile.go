package main

import (
	"log"
	"slices"
	"time"
)

// 用户主动刷新和定时任务共用状态分派。调用方先取得单笔订单的操作权。
func (a *app) reconcile(o Row) {
	switch o["status"] {
	case "pending":
		if now() >= num(o["expiresAt"]) {
			a.closeOrder(o)
		} else if o["prepayAttempted"] == true {
			a.queryPay(o)
		}
	case "shipping":
		a.deliver(o)
	case "delivered":
		if a.received(o) {
			a.set(o, "settling")
		}
	case "settling":
		a.settle(o)
	case "refunding":
		a.refund(o)
	case "refund_issue":
		// 异常单仅查询原退款单，不重发退款或分账回退。
		ensure(a.queryRefund(o) || o["status"] == "refunded", 409, "未查到退款结果，请联系客服核实")
	}
}

// 每轮最多处理 12 笔，下一轮从上次结束的位置继续，避免一直重试同一批订单。
func (a *app) sweep() {
	for range time.NewTicker(30 * time.Second).C {
		a.mu.Lock()
		if a.stopped.Load() {
			a.mu.Unlock()
			return
		}
		n := len(a.db["orders"])
		start := a.cursor
		a.mu.Unlock()
		checked := 0
		for i := 0; i < n && checked < 12; i++ {
			func() {
				a.mu.Lock()
				defer a.mu.Unlock()
				if a.stopped.Load() {
					return
				}
				index := (start + i) % n
				o := a.db["orders"][index]
				a.cursor = index + 1
				key := "order:" + str(o["id"])
				if a.active[key] || o["paymentMode"] != "wechat" || !slices.Contains([]string{"pending", "shipping", "delivered", "settling", "refunding"}, str(o["status"])) {
					return
				}
				defer a.begin(key)()
				checked++
				defer func() {
					if recover() != nil {
						log.Print("订单同步待重试 ", o["id"])
					}
				}()
				a.reconcile(o)
			}()
		}
	}
}
