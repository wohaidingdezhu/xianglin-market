package main

import "time"

func (a *app) wxOrder(o Row) Row {
	return object(a.shippingAPI("get_order", Row{"transaction_id": o["transactionId"]})["order"])
}

func (a *app) received(o Row) bool {
	d := a.wxOrder(o)
	s := num(d["order_state"])
	return (s == 3 || s == 4) && d["in_complaint"] == false
}

func (a *app) deliver(o Row) {
	d := a.wxOrder(o)
	s := num(d["order_state"])
	if !(s >= 2 && s <= 4 && num(object(d["shipping"])["logistics_type"]) == 4) {
		key := func(id any) Row { return Row{"order_number_type": 1, "mchid": a.wx.mch, "out_trade_no": id} }
		buyer := a.db["users"].find("id", o["buyerId"])
		a.shippingAPI("upload_combined_shipping_info", Row{
			"order_key": key(o["id"]),
			"sub_orders": Rows{{
				"order_key": key(o["subTradeNo"]), "logistics_type": 4, "delivery_mode": 1,
				"shipping_list": Rows{{"item_desc": o["title"]}},
			}},
			"upload_time": time.UnixMilli(num(o["deliveryAt"])).UTC().Format(time.RFC3339),
			"payer":       Row{"openid": buyer["openid"]},
		})
	}
	a.set(o, "delivered")
}

const sharing = "/v3/ecommerce/profitsharing/"

// 先按 P + 订单号处理服务费，再按 F + 订单号解冻剩余货款。
// 两步各用固定业务单号，重试前先查询，只有确认解冻后才标记完成。
func (a *app) settle(o Row) {
	if !a.received(o) {
		return
	}
	share := num(o["fee"]) > 0 && o["shared"] != true
	prefix := "F"
	if share {
		prefix = "P"
	}
	b := Row{"sub_mchid": o["subMchid"], "transaction_id": o["transactionId"], "out_order_no": prefix + str(o["id"])}
	d, ok := lookup(func() Row { return a.pay("GET", query(sharing+"orders", b), nil) })
	if !ok {
		if share {
			b["appid"] = a.wx.appid
			b["finish"] = false
			b["receivers"] = Rows{{"type": "MERCHANT_ID", "receiver_account": o["feeReceiver"], "amount": o["fee"], "description": "成交服务费"}}
			a.pay("POST", sharing+"orders", b)
		} else {
			b["description"] = "确认收货，解冻货款"
			a.pay("POST", sharing+"finish-order", b)
		}
		return
	}
	ensure(d["out_order_no"] == b["out_order_no"] && d["sub_mchid"] == o["subMchid"] && d["transaction_id"] == o["transactionId"], 502, "分账结果不匹配")
	if d["status"] != "FINISHED" {
		return
	}
	if share {
		r := objects(d["receivers"]).find("receiver_account", o["feeReceiver"])
		ensure(r != nil && matchesCents(r["amount"], o["fee"]), 502, "分账接收方不匹配")
		switch r["result"] {
		case "SUCCESS":
			o["shared"] = true
		case "CLOSED":
			o["fee"] = 0
		default:
			fail(502, "分账结果待确认")
		}
		a.commit(writeSet{orders: Rows{o}})
		return
	}
	_, ok = d["finish_amount"].(float64)
	ensure(ok, 502, "未确认解冻金额")
	a.set(o, "completed")
}
