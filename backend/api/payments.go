package main

import (
	"strconv"
	"time"
)

// 微信 JSON 解码后的数字通常是 float64。本地金额是整数分，不能截断小数再比较。
func matchesCents(value, expected any) bool {
	want := num(expected)
	if n, ok := expected.(float64); ok && n != float64(want) {
		return false
	}
	if want <= 0 {
		return false
	}
	if n, ok := value.(float64); ok {
		return n == float64(want)
	}
	return num(value) == want
}

func (a *app) validateSub(d, o Row) Row {
	subs := objects(d["sub_orders"])
	// 一件闲置对应一笔订单和一张子单，先验证合单归属，再读取子单。
	ensure(d["combine_out_trade_no"] == o["id"] && d["combine_mchid"] == a.wx.mch &&
		d["combine_appid"] == a.wx.appid && len(subs) == 1, 400, "微信订单不匹配")
	ensure(subs[0]["out_trade_no"] == o["subTradeNo"] && subs[0]["sub_mchid"] == o["subMchid"], 400, "微信订单不匹配")
	return subs[0]
}

// paid 由已验签的支付通知和主动查单共用。相同交易号再次到达时保留当前状态，
// 尤其不能把已经交付或退款的订单改回“已支付”。
func (a *app) paid(d Row) {
	o := a.index.orders[str(d["combine_out_trade_no"])]
	ensure(o != nil && o["paymentMode"] == "wechat" && o["prepayAttempted"] == true, 400, "没有预支付记录")
	sub := a.validateSub(d, o)
	amount := object(sub["amount"])
	buyer := a.db["users"].find("id", o["buyerId"])
	tx := str(sub["transaction_id"])
	ensure(buyer != nil && object(d["combine_payer_info"])["openid"] == buyer["openid"] &&
		sub["mchid"] == a.wx.mch && sub["trade_state"] == "SUCCESS" && tx != "", 400, "支付结果不匹配")
	ensure(matchesCents(amount["total_amount"], o["amount"]) && amount["currency"] == "CNY", 400, "支付结果不匹配")
	if o["transactionId"] == tx {
		return
	}
	ensure(o["status"] == "pending" && o["transactionId"] == nil && a.db["orders"].find("transactionId", tx) == nil, 409, "支付状态冲突")
	o["transactionId"] = tx
	a.setInventory(o, "paid", "sold")
}

func (a *app) queryPay(o Row) (string, bool) {
	d, ok := lookup(func() Row { return a.pay("GET", "/v3/combine-transactions/out-trade-no/"+str(o["id"]), nil) })
	if !ok {
		return "", false
	}
	s := str(a.validateSub(d, o)["trade_state"])
	if s == "SUCCESS" {
		a.paid(d)
	}
	return s, true
}

func (a *app) prepay(o, u Row) Row {
	ensure(o["paymentMode"] == "wechat" && o["buyerId"] == u["id"], 403, "只有买家可以支付")
	seller := a.db["users"].find("id", o["sellerId"])
	// 每次调用微信时都会暂时释放业务锁。返回后付款通知或收款资格可能已经变化。
	check := func() {
		ensure(o["status"] == "pending" && now()+10000 < num(o["expiresAt"]), 409, "订单已支付或过期")
		ensure(canCollect(seller) && seller["subMchid"] == o["subMchid"], 409, "卖家收款资格已变更")
	}
	check()
	if o["prepayAttempted"] == true {
		state, exists := a.queryPay(o)
		ensure(!exists || state == "NOTPAY", 409, "请刷新订单")
		check()
	} else {
		o["prepayAttempted"] = true
		a.commit(writeSet{orders: Rows{o}})
	}
	w := a.wx
	sub := Row{
		"mchid": w.mch, "sub_mchid": o["subMchid"], "out_trade_no": o["subTradeNo"],
		"attach": o["id"], "description": "乡邻集-" + str(o["title"]),
		"amount":      Row{"total_amount": o["amount"], "currency": "CNY"},
		"settle_info": Row{"profit_sharing": true},
	}
	d := a.pay("POST", "/v3/combine-transactions/jsapi", Row{
		"combine_appid": w.appid, "combine_mchid": w.mch, "combine_out_trade_no": o["id"],
		"notify_url": w.notify, "combine_payer_info": Row{"openid": u["openid"]},
		"time_expire": time.UnixMilli(num(o["expiresAt"])).UTC().Format(time.RFC3339),
		"sub_orders":  Rows{sub},
	})
	check()
	ensure(str(d["prepay_id"]) != "", 502, "微信未返回预支付单")
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	n := token(16)
	pkg := "prepay_id=" + str(d["prepay_id"])
	return Row{"timeStamp": ts, "nonceStr": n, "package": pkg, "signType": "RSA", "paySign": w.sign(w.appid + "\n" + ts + "\n" + n + "\n" + pkg + "\n")}
}

// 关单请求与支付通知可能交错。只在最后一次检查仍为待付时释放库存。
func (a *app) closeOrder(o Row) {
	if o["status"] != "pending" {
		return
	}
	if o["prepayAttempted"] == true {
		s, ok := a.queryPay(o)
		if o["status"] != "pending" {
			return
		}
		if s == "NOTPAY" {
			a.pay("POST", "/v3/combine-transactions/out-trade-no/"+str(o["id"])+"/close", Row{"combine_appid": a.wx.appid, "sub_orders": Rows{{"mchid": a.wx.mch, "sub_mchid": o["subMchid"], "out_trade_no": o["subTradeNo"]}}})
		} else {
			ensure(s == "CLOSED" || !ok && now() >= num(o["expiresAt"])+60000, 409, "微信付款状态待确认")
		}
	}
	if o["status"] == "pending" {
		a.setInventory(o, "cancelled", "available")
	}
}
