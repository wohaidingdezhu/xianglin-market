package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// 在关单请求发出后暂停模拟微信，给到账通知留出一个可重复的插入点。
// 等待通道只控制先后顺序，不依赖机器快慢或 time.Sleep。
func TestLearnCloseRace(t *testing.T) {
	var cases []replay
	for _, paidFirst := range []bool{true, false} {
		t.Logf("关单等待期间收到付款通知 %t", paidFirst)
		pause, wait, resume := pauseUpstream(t)
		var unpaid Row
		a, buyer, _ := wxFixture(t, func(r *http.Request, _ Row) (int, Row) {
			if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v3/combine-transactions/out-trade-no/") {
				return 200, unpaid
			}
			if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/close") {
				t.Errorf("意外的微信请求 %s %s", r.Method, r.URL.Path)
				return 500, nil
			}
			pause()
			return 200, Row{}
		})
		order := a.createOrder(buyer, "item")
		order["prepayAttempted"] = true
		unpaid = paidData(order)
		objects(unpaid["sub_orders"])[0]["trade_state"] = "NOTPAY"
		notice := paidData(order)
		var run replay
		observe := func(step, state, stock string, active bool) {
			t.Helper()
			a.mu.Lock()
			defer a.mu.Unlock()
			busy := a.active["order:"+str(order["id"])]
			label := "空闲"
			if busy {
				label = "关单中"
			}
			run.record(t, step, str(order["status"]), str(a.index.products["item"]["status"]), label)
			if order["status"] != state || a.index.products["item"]["status"] != stock || active != busy {
				t.Fatal("操作标记或交易状态不符合预期")
			}
		}
		observe("等待付款", "pending", "reserved", false)
		path := "/orders/" + str(order["id"]) + "/actions"
		cancel := asyncPost(a, path, "buyer", Row{"action": "cancel"})
		wait()
		// 同单的另一次取消应被拒绝，已验签的到账通知却能正常处理。
		expectStatus(t, asyncPost(a, path, "buyer", Row{"action": "cancel"}), 409)
		observe("发出关单请求", "pending", "reserved", true)
		if paidFirst {
			notified := make(chan int, 1)
			go func() { notified <- notification(t, a, "payments", notice, false) }()
			expectStatus(t, notified, 204)
			observe("等待关单响应", "paid", "sold", true)
		} else {
			observe("等待关单响应", "pending", "reserved", true)
		}
		resume()
		expectStatus(t, cancel, 200)
		if paidFirst {
			observe("关单返回", "paid", "sold", false)
		} else {
			observe("关单返回", "cancelled", "available", false)
		}
		cases = append(cases, run)
	}
	exportLesson(t, cases)
}

// 在临时 SQLite 库里拒绝一次库存写入。每个观察点都从最新索引取数据，
// 因为回滚会把旧的内存记录整体替换，继续持有原 map 会读到已撤销的状态。
func TestLearnRollback(t *testing.T) {
	var cases []replay
	for _, failWrite := range []bool{true, false} {
		t.Logf("首次库存写入触发错误 %t", failWrite)
		a, _, _ := wxFixture(t, nil)
		persistFixture(t, a)
		rev := a.storage.rev
		var run replay
		observe := func(step string, store *app, count int) {
			t.Helper()
			stock := str(store.index.products["item"]["status"])
			run.record(t, step, fmt.Sprintf("%d 笔", len(store.db["orders"])), stock, fmt.Sprintf("v%d", store.storage.rev))
			want := "available"
			if count == 1 {
				want = "reserved"
			}
			if stock != want || len(store.db["orders"]) != count || len(store.index.pending) != count || store.storage.rev != rev+count || len(feedItems(t, store, "")) != 1-count {
				t.Fatal("库存、索引、版本号与订单没有一起提交")
			}
		}
		observe("写入之前", a, 0)
		code, count := 201, 1
		if failWrite {
			execSQL(t, a.storage.conn, "CREATE TRIGGER fail_sale BEFORE UPDATE ON market_products BEGIN SELECT RAISE(ABORT,'lesson rollback'); END")
			code, count = 503, 0
		}
		create := func(want int) Row { return result(t, a, want, "POST", "/orders", "buyer", Row{"productId": "item"}) }
		first := create(code)
		observe("首次写入", a, count)
		observe("重新打开数据库", reopen(t, a), count)
		if failWrite {
			execSQL(t, a.storage.conn, "DROP TRIGGER fail_sale")
		}
		second := create(201)
		if !failWrite && first["id"] != second["id"] {
			t.Fatal("重复请求生成了新订单")
		}
		observe("再次下单", reopen(t, a), 1)
		cases = append(cases, run)
	}
	exportLesson(t, cases)
}

// 从一笔已经分账的订单开始。上游只返回预设结果，何时可以提交退款由项目代码决定。
func TestLearnRefund(t *testing.T) {
	var cases []replay
	for _, outcome := range []string{"SUCCESS", "FAILED"} {
		t.Logf("模拟服务费回退结果 %s", outcome)
		submissions, returns, queries := 0, 0, 0
		var order Row
		a, buyer, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
			path := r.URL.Path
			if r.Method == "GET" && path == sharing+"returnorders" {
				return 404, Row{"code": "RESOURCE_NOT_EXISTS"}
			}
			if r.Method == "GET" && path == "/v3/ecommerce/refunds/out-refund-no/"+str(order["refundNo"]) {
				queries++
				return 404, Row{"code": "RESOURCE_NOT_EXISTS"}
			}
			if r.Method == "POST" && path == sharing+"returnorders" {
				returns++
				if num(b["amount"]) != 220 {
					t.Fatal("服务费应回退 220 分")
				}
				b["result"] = outcome
				return 200, b
			}
			if r.Method == "POST" && path == "/v3/ecommerce/refunds/apply" {
				submissions++
				if queries != 1 || returns != 1 || outcome != "SUCCESS" || b["out_refund_no"] != order["refundNo"] || num(object(b["amount"])["refund"]) != 22000 {
					t.Fatal("原路退款条件或金额有误")
				}
				return 200, Row{}
			}
			t.Fatalf("意外的微信请求 %s %s", r.Method, path)
			return 500, nil
		})
		order = a.createOrder(buyer, "item")
		order["transactionId"], order["shared"] = "wx-tx", true
		a.setInventory(order, "completed", "sold")
		var run replay
		observe := func(step, state string, requested int) {
			t.Helper()
			fee := "已分账"
			if order["shareReturned"] == true {
				fee = "已回退"
			} else if returns > 0 {
				fee = "回退失败"
			}
			run.record(t, step, str(order["status"]), fee, fmt.Sprintf("%d 次", submissions))
			if order["status"] != state || submissions != requested || a.index.products["item"]["status"] != "sold" {
				t.Fatal("退款状态、请求次数或已售库存不正确")
			}
		}
		path := "/orders/" + str(order["id"]) + "/actions"
		observe("交易完成", "completed", 0)
		result(t, a, 200, "POST", path, "buyer", Row{"action": "refund"})
		observe("买家申请", "refund_requested", 0)
		result(t, a, 200, "POST", path, "seller", Row{"action": "approveRefund"})
		if returns != 1 || (order["shareReturned"] == true) != (outcome == "SUCCESS") {
			t.Fatal("分账回退标记不正确")
		}
		if outcome == "SUCCESS" {
			observe("卖家同意", "refunding", 1)
			d := Row{"sub_mchid": "100002", "out_refund_no": order["refundNo"], "transaction_id": "wx-tx", "out_trade_no": order["subTradeNo"], "refund_status": "SUCCESS", "refund_id": "lesson-refund", "amount": Row{"total": 22000, "refund": 22000}}
			if notification(t, a, "refunds", d, false) != 204 {
				t.Fatal("退款通知未入账")
			}
			observe("核对结果", "refunded", 1)
		} else {
			observe("卖家同意", "refund_issue", 0)
			if queries != 0 {
				t.Fatal("回退失败后应先停止，等手动刷新再查询")
			}
			result(t, a, 409, "POST", path, "buyer", Row{"action": "refresh"})
			observe("核对结果", "refund_issue", 0)
		}
		if returns != 1 || queries != 1 {
			t.Fatal("服务费回退和原退款单查询应各执行一次")
		}
		cases = append(cases, run)
	}
	exportLesson(t, cases)
}
