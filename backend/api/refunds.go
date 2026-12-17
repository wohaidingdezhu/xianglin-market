package main

import "strings"

func (a *app) refundResult(queried, d Row) {
	o := a.db["orders"].find("refundNo", str(d["out_refund_no"]))
	am := object(d["amount"])
	ensure(o != nil && o["paymentMode"] == "wechat", 400, "退款结果不匹配")
	// 通知必须带二级商户号。主动查单还绑定了具体订单，允许响应省略这个字段。
	if queried == nil || d["sub_mchid"] != nil {
		ensure(d["sub_mchid"] == o["subMchid"], 400, "退款结果不匹配")
	}
	ensure(queried == nil || o["id"] == queried["id"], 400, "退款结果不匹配")
	ensure(d["sp_mchid"] == nil || d["sp_mchid"] == a.wx.mch, 400, "退款结果不匹配")
	ensure(d["transaction_id"] == o["transactionId"] && d["out_trade_no"] == o["subTradeNo"], 400, "退款结果不匹配")
	ensure(matchesCents(am["total"], o["amount"]) && matchesCents(am["refund"], o["amount"]), 400, "退款结果不匹配")
	if o["status"] == "refunded" {
		return
	}
	ensure(o["status"] == "refunding" || o["status"] == "refund_issue", 409, "退款状态不匹配")
	s := str(d["refund_status"])
	if s == "" {
		s = str(d["status"])
	}
	switch s {
	case "SUCCESS":
		o["refundId"] = d["refund_id"]
		a.set(o, "refunded")
	case "CLOSED", "ABNORMAL", "CHANGE":
		a.set(o, "refund_issue")
	}
}

// 已分账时先核实服务费回退，随后查原退款单。任一步等待时都可能先收到成功通知。
func (a *app) refund(o Row) {
	if o["shared"] == true && o["shareReturned"] != true {
		b := Row{"sub_mchid": o["subMchid"], "out_order_no": "P" + str(o["id"]), "out_return_no": "B" + str(o["id"])}
		d, ok := lookup(func() Row { return a.pay("GET", query(sharing+"returnorders", b), nil) })
		if o["status"] != "refunding" {
			return
		}
		if !ok {
			b["return_mchid"] = o["feeReceiver"]
			b["amount"] = o["fee"]
			b["description"] = "全额退款退回服务费"
			d = a.pay("POST", sharing+"returnorders", b)
			if o["status"] != "refunding" {
				return
			}
		}
		ensure(d["out_return_no"] == b["out_return_no"] && d["out_order_no"] == b["out_order_no"] && d["sub_mchid"] == o["subMchid"] && d["return_mchid"] == o["feeReceiver"] && matchesCents(d["amount"], o["fee"]), 502, "分账回退结果不匹配")
		if d["result"] == "FAILED" {
			a.set(o, "refund_issue")
			return
		}
		if d["result"] != "SUCCESS" {
			return
		}
		o["shareReturned"] = true
		a.commit(writeSet{orders: Rows{o}})
	}
	if a.queryRefund(o) || o["status"] != "refunding" {
		return
	}
	a.pay("POST", "/v3/ecommerce/refunds/apply", Row{
		"sp_appid": a.wx.appid, "sub_mchid": o["subMchid"], "transaction_id": o["transactionId"],
		"out_refund_no": o["refundNo"], "reason": "二手商品全额退款",
		"amount":     Row{"refund": o["amount"], "total": o["amount"], "currency": "CNY"},
		"notify_url": strings.TrimSuffix(a.wx.notify, "/api/payments/notify") + "/api/refunds/notify",
	})
}

// queryRefund 只查询并记录原单结果，工作台只能调用此方法，不能调用 refund 发起资金操作。
func (a *app) queryRefund(o Row) bool {
	d, ok := lookup(func() Row {
		return a.pay("GET", query("/v3/ecommerce/refunds/out-refund-no/"+str(o["refundNo"]), Row{"sub_mchid": o["subMchid"]}), nil)
	})
	if ok {
		a.refundResult(o, d)
	}
	return ok
}
