package main

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 让上游停在指定位置，不用耗时阈值推测请求是否并发。
func pauseUpstream(t *testing.T) (func(), func(), func()) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	t.Cleanup(resume)
	wait := func() {
		t.Helper()
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("request never reached upstream")
		}
	}
	return func() { close(entered); <-release }, wait, resume
}

func asyncPost(a *app, path, user string, b Row) <-chan int {
	done := make(chan int, 1)
	go func() {
		code, _ := call(a, "POST", path, user, b)
		done <- code
	}()
	return done
}

func expectStatus(t *testing.T, done <-chan int, want int) {
	t.Helper()
	select {
	case code := <-done:
		if code != want {
			t.Fatalf("status %d, want %d", code, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("request blocked by another operation")
	}
}

func TestSlowPrepayAllowsOtherTrafficAndRejectsDuplicateActions(t *testing.T) {
	pause, wait, resume := pauseUpstream(t)
	a, buyer, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		pause()
		return 200, Row{"prepay_id": "one"}
	})
	order := a.createOrder(buyer, "item")
	req := Row{"orderId": order["id"]}
	first := asyncPost(a, "/payments/prepay", "buyer", req)
	wait()
	expectStatus(t, asyncPost(a, "/messages", "buyer", Row{"productId": "item", "text": "明天自提可以吗"}), 201)
	_, messages := call(a, "GET", "/messages", "seller", nil)
	if !strings.Contains(string(messages), "明天自提") {
		t.Fatal("unrelated write not visible")
	}
	expectStatus(t, asyncPost(a, "/payments/prepay", "buyer", req), 409)
	expectStatus(t, asyncPost(a, "/orders/"+str(order["id"])+"/actions", "buyer", Row{"action": "cancel"}), 409)
	resume()
	expectStatus(t, first, 200)
	if len(a.active) != 0 {
		t.Fatal("operation not released")
	}
}

func TestPaymentNotificationDuringCloseKeepsSoldStock(t *testing.T) {
	pause, wait, resume := pauseUpstream(t)
	var data Row
	a, buyer, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		if r.Method == "GET" {
			return 200, data
		}
		pause()
		return 200, Row{}
	})
	o := a.createOrder(buyer, "item")
	o["prepayAttempted"] = true
	data = paidData(o)
	objects(data["sub_orders"])[0]["trade_state"] = "NOTPAY"
	paid := paidData(o)
	cancel := asyncPost(a, "/orders/"+str(o["id"])+"/actions", "buyer", Row{"action": "cancel"})
	wait()
	notified := make(chan int, 1)
	go func() { notified <- notification(t, a, "payments", paid, false) }()
	expectStatus(t, notified, 204)
	resume()
	expectStatus(t, cancel, 200)
	if o["status"] != "paid" || a.db["products"][0]["status"] != "sold" {
		t.Fatal("late close overwrote payment")
	}
}

func TestSellerFreezeWhilePrepayInFlight(t *testing.T) {
	pause, wait, resume := pauseUpstream(t)
	a, buyer, seller := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		if r.Method == "GET" {
			return 200, Row{"out_request_no": "test", "applyment_state": "FROZEN"}
		}
		pause()
		return 200, Row{"prepay_id": "stale"}
	})
	seller["applicationCode"] = "test"
	o := a.createOrder(buyer, "item")
	pay := asyncPost(a, "/payments/prepay", "buyer", Row{"orderId": o["id"]})
	wait()
	expectStatus(t, asyncPost(a, "/seller/onboarding/refresh", "seller", nil), 200)
	resume()
	expectStatus(t, pay, 409)
	if o["status"] != "pending" || a.db["products"][0]["status"] != "reserved" {
		t.Fatal("payment attempt released stock before reconciliation")
	}
}

func TestRefundRefreshQueriesOnlyAndPreservesFinalNotification(t *testing.T) {
	var data Row
	calls := 0
	a, buyer, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		calls++
		if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/out-refund-no/R1") || r.URL.Query().Get("sub_mchid") != "100002" {
			t.Fatal("unexpected refund resubmission")
		}
		if calls == 1 {
			return 404, Row{"code": "RESOURCE_NOT_EXISTS"}
		}
		return 200, data
	})
	o := a.createOrder(buyer, "item")
	o["status"], o["transactionId"], o["refundNo"] = "refunding", "wx-tx", "R1"
	data = Row{"sub_mchid": "100002", "out_refund_no": "R1", "transaction_id": "wx-tx", "out_trade_no": o["subTradeNo"], "refund_status": "ABNORMAL", "amount": Row{"total": 22000, "refund": 22000}}
	if notification(t, a, "refunds", data, false) != 204 || o["status"] != "refund_issue" {
		t.Fatal("missing abnormal status")
	}
	refresh := func(code int) {
		result(t, a, code, "POST", "/orders/"+str(o["id"])+"/actions", "buyer", Row{"action": "refresh"})
	}
	refresh(409)
	if o["status"] != "refund_issue" || len(a.active) != 0 {
		t.Fatal("failed lookup changed status or kept lock")
	}
	data["refund_status"], data["refund_id"] = "SUCCESS", "wx-refund"
	refresh(200)
	data["refund_status"] = "ABNORMAL"
	if notification(t, a, "refunds", data, false) != 204 || calls != 2 || o["status"] != "refunded" || o["refundId"] != "wx-refund" {
		t.Fatal("refund reconciliation or late notification")
	}
}

func TestShippingRequestsShareOneAccessToken(t *testing.T) {
	var calls atomic.Int32
	a, _, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		if r.URL.Path == "/cgi-bin/token" {
			calls.Add(1)
			return 200, Row{"access_token": "access", "expires_in": 7200}
		}
		if r.URL.Query().Get("access_token") != "access" {
			t.Error("bad token")
		}
		return 200, Row{}
	})
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.wx.shippingAPI("get_order", Row{"transaction_id": "id"})
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal("duplicate refresh")
	}
}

func TestRefundSuccessWhileLookupReturnsMissingDoesNotReapply(t *testing.T) {
	pause, wait, resume := pauseUpstream(t)
	var submitted atomic.Bool
	a, buyer, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		if r.Method == "POST" {
			submitted.Store(true)
			return 200, Row{}
		}
		pause()
		return 404, Row{"code": "RESOURCE_NOT_EXISTS"}
	})
	o := a.createOrder(buyer, "item")
	o["transactionId"], o["refundNo"], o["status"] = "wx-tx", "R1", "refunding"
	paidBack := Row{"sub_mchid": "100002", "out_refund_no": "R1", "transaction_id": "wx-tx", "out_trade_no": o["subTradeNo"], "refund_status": "SUCCESS", "refund_id": "r-1", "amount": Row{"total": 22000, "refund": 22000}}
	refresh := asyncPost(a, "/orders/"+str(o["id"])+"/actions", "buyer", Row{"action": "refresh"})
	wait()
	notified := make(chan int, 1)
	go func() { notified <- notification(t, a, "refunds", paidBack, false) }()
	expectStatus(t, notified, 204)
	resume()
	expectStatus(t, refresh, 200)
	if o["status"] != "refunded" || submitted.Load() {
		t.Fatal("stale lookup resubmitted a completed refund")
	}
}
