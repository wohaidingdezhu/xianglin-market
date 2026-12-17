package main

import (
	"slices"
	"time"
)

// 用户可见的订单状态由服务端决定，页面仅按角色显示可用按钮。
var states = map[string]string{
	"pending": "待付款", "paid": "待交付", "shipping": "正在同步自提",
	"delivered": "待确认收货", "settling": "结算处理中", "completed": "已完成",
	"cancelled": "已取消", "refund_requested": "退款协商中", "refunding": "微信退款处理中",
	"refund_issue": "退款异常，待客服处理", "refunded": "已退款",
}

func orderView(o, u Row) Row {
	v := copyRow(o, "buyerId", "sellerId", "subMchid", "feeReceiver")
	v["statusText"] = states[str(o["status"])]
	v["role"] = "seller"
	if o["buyerId"] == u["id"] {
		v["role"] = "buyer"
	}
	return v
}

func (a *app) owned(id string, u Row) Row {
	o := a.index.orders[id]
	ensure(o != nil, 404, "订单不存在")
	ensure(o["buyerId"] == u["id"] || o["sellerId"] == u["id"], 403, "无权操作订单")
	return o
}

func (a *app) set(o Row, s string) {
	o["status"] = s
	o["updatedAt"] = now()
	a.commit(writeSet{orders: Rows{o}})
}

// 订单和库存必须在同一个版本中提交，避免重启后出现一物多卖。
func (a *app) setInventory(o Row, status, stock string) {
	p := a.index.products[str(o["productId"])]
	p["status"] = stock
	o["status"] = status
	o["updatedAt"] = now()
	a.commit(writeSet{orders: Rows{o}, products: Rows{p}})
}

// createOrder 在业务锁内执行。重复点击返回买家已有的待付单，其他买家只能看到已预订。
// 商品标题、价格和商户号在此刻复制到订单，后续支付使用订单快照。
func (a *app) createOrder(u Row, id string) Row {
	p := a.index.products[id]
	ensure(a.visible(p), 404, "商品不存在")
	ensure(u["id"] != p["sellerId"], 400, "不能购买自己的物品")
	if o := a.index.pending[id]; o != nil && o["buyerId"] == u["id"] {
		return o
	}
	ensure(p["status"] == "available", 409, "物品已预订或售出")
	o := Row{
		"id": "XL" + token(14), "productId": id, "buyerId": u["id"], "sellerId": p["sellerId"],
		"title": p["title"], "image": p["image"], "imageUrl": imageURL(p),
		"amount": p["price"], "status": "pending", "createdAt": now(), "paymentMode": "demo",
	}
	if a.live {
		seller := a.db["users"].find("id", p["sellerId"])
		ensure(canCollect(seller), 409, "卖家尚未开通收款")
		o["paymentMode"] = "wechat"
		o["subMchid"] = seller["subMchid"]
		o["subTradeNo"] = "S" + str(o["id"])
		o["expiresAt"] = now() + (15 * time.Minute).Milliseconds()
		// 金额以分为单位，费率以万分之一为单位，向下取整并封顶 500 分。
		o["fee"] = min(int64(500), num(o["amount"])*int64(a.wx.fee)/10000)
		o["feeReceiver"] = a.wx.receiver
	}
	p["status"] = "reserved"
	a.db["orders"] = append(a.db["orders"], o)
	a.commit(writeSet{orders: Rows{o}, products: Rows{p}})
	return o
}

func (a *app) action(o, u Row, action string) {
	buyer := o["buyerId"] == u["id"]
	if !a.live {
		a.demoAction(o, buyer, action)
		return
	}
	ensure(o["paymentMode"] == "wechat", 409, "订单环境不一致")
	switch {
	case action == "refresh":
		a.reconcile(o)
	case action == "cancel" && buyer:
		a.closeOrder(o)
	case action == "deliver" && !buyer && o["status"] == "paid":
		o["deliveryAt"] = now()
		a.set(o, "shipping")
		a.deliver(o)
	case action == "confirm" && buyer && o["status"] == "delivered":
		ensure(a.received(o), 409, "请在微信凭证确认收货后刷新")
		a.set(o, "settling")
		a.settle(o)
	case action == "refund" && buyer && slices.Contains([]string{"paid", "delivered", "completed"}, str(o["status"])):
		o["beforeRefund"] = o["status"]
		a.set(o, "refund_requested")
	case action == "approveRefund" && !buyer && o["status"] == "refund_requested":
		// 先持久化退款单号，再调用外部接口。进程重启后仍用同一单号查询。
		o["refundNo"] = "R" + token(14)
		a.set(o, "refunding")
		a.refund(o)
	case action == "declineRefund" && !buyer && o["status"] == "refund_requested":
		a.set(o, str(o["beforeRefund"]))
	default:
		fail(409, "当前状态不支持此操作")
	}
}

// 本地体验允许买家模拟卖家交付和同意退款。微信模式不会走这张状态表。
type demoStep struct {
	from, to string
	buyer    bool
}

var demoSteps = map[string]demoStep{
	"pay":             {"pending", "paid", true},
	"cancel":          {"pending", "cancelled", true},
	"demoDeliver":     {"paid", "delivered", true},
	"deliver":         {"paid", "delivered", false},
	"confirm":         {"delivered", "completed", true},
	"refund":          {"paid", "refund_requested", true},
	"refundDelivered": {"delivered", "refund_requested", true},
	"approveRefund":   {"refund_requested", "refunded", false},
	"demoRefund":      {"refund_requested", "refunded", true},
}

func (a *app) demoAction(o Row, buyer bool, action string) {
	t, ok := demoSteps[action]
	ensure(ok && buyer == t.buyer, 403, "无权执行此操作")
	if o["status"] == t.to {
		return
	}
	ensure(o["status"] == t.from, 409, "订单状态已更新")
	stock := "sold"
	if t.to == "cancelled" || t.to == "refunded" {
		stock = "available"
	}
	a.setInventory(o, t.to, stock)
}
