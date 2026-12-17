package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func headers(w *wechat, raw []byte) http.Header {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	h := http.Header{}
	h.Set("Wechatpay-Timestamp", ts)
	h.Set("Wechatpay-Serial", w.kid)
	h.Set("Wechatpay-Nonce", "test-nonce")
	h.Set("Wechatpay-Signature", w.sign(ts+"\ntest-nonce\n"+string(raw)+"\n"))
	return h
}
func wxFixture(t *testing.T, reply func(*http.Request, Row) (int, Row)) (*app, Row, Row) {
	t.Helper()
	t.Setenv("WX_APP_ID", "pilot")
	t.Setenv("LOGIN_MODE", "wechat")
	a := fixture(t, true)
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	w := &wechat{private: key, public: &key.PublicKey, kid: "test-key", mch: "100001", appid: "pilot", v3: "01234567890123456789012345678901", notify: "https://test.invalid/api/payments/notify", fee: 100, receiver: "100009"}
	w.client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		var b Row
		json.NewDecoder(r.Body).Decode(&b)
		code, d := reply(r, b)
		raw, _ := json.Marshal(d)
		return &http.Response{StatusCode: code, Header: headers(w, raw), Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}
	a.wx = w
	buyer := Row{"id": "buyer", "openid": "openid", "name": "买家"}
	seller := Row{"id": "seller", "onboardingStatus": "approved", "subMchid": "100002", "name": "卖家"}
	a.db["users"] = Rows{buyer, seller}
	for _, u := range a.db["users"] {
		a.db["sessions"] = append(a.db["sessions"], Row{"token": u["id"], "userId": u["id"], "scope": "pilot", "expiresAt": now() + 60000})
	}
	a.db["products"] = Rows{{"id": "item", "sellerId": "seller", "status": "available", "price": 22000, "title": "木桌", "image": "chair"}}
	a.save()
	return a, buyer, seller
}
func paidData(o Row) Row {
	return Row{"combine_out_trade_no": o["id"], "combine_mchid": "100001", "combine_appid": "pilot", "combine_payer_info": Row{"openid": "openid"}, "sub_orders": Rows{{"out_trade_no": o["subTradeNo"], "mchid": "100001", "sub_mchid": "100002", "trade_state": "SUCCESS", "amount": Row{"total_amount": o["amount"], "currency": "CNY"}, "transaction_id": "wx-tx"}}}
}
func notification(t *testing.T, a *app, path string, d Row, tamper bool) int {
	t.Helper()
	raw, _ := json.Marshal(d)
	block, _ := aes.NewCipher([]byte(a.wx.v3))
	g, _ := cipher.NewGCM(block)
	nonce := []byte("012345678901")
	ct := g.Seal(nil, nonce, raw, []byte("event"))
	env, _ := json.Marshal(Row{"resource": Row{"algorithm": "AEAD_AES_256_GCM", "nonce": string(nonce), "associated_data": "event", "ciphertext": base64.StdEncoding.EncodeToString(ct)}})
	r := httptest.NewRequest("POST", "/api/"+path+"/notify", bytes.NewReader(env))
	r.Header = headers(a.wx, env)
	if tamper {
		r.Header.Set("Wechatpay-Signature", "invalid")
	}
	res := httptest.NewRecorder()
	a.ServeHTTP(res, r)
	return res.Code
}
func TestWechatTransactionSettlementAndRefund(t *testing.T) {
	var o Row
	var shared, finished, returned, requested, shipped bool
	received := false
	missing := Row{"code": "RESOURCE_NOT_EXISTS"}
	a, _, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		p := r.URL.Path
		switch {
		case p == "/v3/combine-transactions/jsapi":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "WECHATPAY2-") || num(object(objects(b["sub_orders"])[0]["amount"])["total_amount"]) != 22000 {
				t.Fatal("prepay payload")
			}
			return 200, Row{"prepay_id": "test"}
		case p == "/cgi-bin/token":
			return 200, Row{"access_token": "stub", "expires_in": 7000}
		case strings.HasSuffix(p, "/get_order"):
			state := 1
			if received {
				state = 3
			}
			return 200, Row{"order": Row{"order_state": state, "in_complaint": false}}
		case strings.HasSuffix(p, "/upload_combined_shipping_info"):
			if num(objects(b["sub_orders"])[0]["logistics_type"]) != 4 {
				t.Fatal("pickup")
			}
			shipped = true
			return 200, Row{}
		case p == sharing+"orders" && r.Method == "POST":
			shared = true
			return 200, Row{}
		case p == sharing+"finish-order":
			finished = true
			return 200, Row{}
		case p == sharing+"orders":
			id := r.URL.Query().Get("out_order_no")
			d := Row{"status": "FINISHED", "out_order_no": id, "sub_mchid": "100002", "transaction_id": "wx-tx"}
			if strings.HasPrefix(id, "P") && shared {
				d["receivers"] = Rows{{"receiver_account": "100009", "amount": 220, "result": "SUCCESS"}}
				return 200, d
			}
			if strings.HasPrefix(id, "F") && finished {
				d["finish_amount"] = 21780
				return 200, d
			}
			return 404, missing
		case p == sharing+"returnorders":
			if r.Method == "GET" {
				return 404, missing
			}
			returned = true
			b["result"] = "SUCCESS"
			return 200, b
		case strings.HasPrefix(p, "/v3/ecommerce/refunds/out-refund-no/"):
			return 404, missing
		case p == "/v3/ecommerce/refunds/apply":
			if !returned || b["out_refund_no"] != o["refundNo"] {
				t.Fatal("refund before commission return")
			}
			requested = true
			return 200, Row{}
		default:
			t.Fatalf("unexpected %s %s", r.Method, p)
			return 500, nil
		}
	})
	persistFixture(t, a)
	result(t, a, 404, "POST", "/auth/demo", "", Row{"agreed": true})
	created := result(t, a, 201, "POST", "/orders", "buyer", Row{"productId": "item", "amount": 1})
	o = a.db["orders"].find("id", created["id"])
	id := str(o["id"])
	act := func(user, action string, want int) {
		result(t, a, want, "POST", "/orders/"+id+"/actions", user, Row{"action": action})
	}
	act("buyer", "pay", 409)
	result(t, a, 403, "POST", "/payments/prepay", "seller", Row{"orderId": id})
	result(t, a, 200, "POST", "/payments/prepay", "buyer", Row{"orderId": id})
	good := paidData(o)
	wrong := paidData(o)
	objects(wrong["sub_orders"])[0]["amount"] = Row{"total_amount": 1, "currency": "CNY"}
	if notification(t, a, "payments", good, true) != 400 || notification(t, a, "payments", wrong, false) != 400 || notification(t, a, "payments", good, false) != 204 || notification(t, a, "payments", good, false) != 204 || o["status"] != "paid" {
		t.Fatal("verification and replay")
	}
	act("seller", "deliver", 200)
	act("buyer", "confirm", 409)
	if !shipped || shared {
		t.Fatal("shipping required before settlement")
	}
	received = true
	act("buyer", "confirm", 200)
	for i := 0; i < 3; i++ {
		act("buyer", "refresh", 200)
	}
	if !shared || !finished || o["status"] != "completed" {
		t.Fatal("settlement")
	}
	act("buyer", "refund", 200)
	act("seller", "approveRefund", 200)
	if !returned || !requested || o["status"] != "refunding" {
		t.Fatal("refund intent")
	}
	d := Row{"sub_mchid": "100002", "out_refund_no": o["refundNo"], "transaction_id": "wx-tx", "out_trade_no": o["subTradeNo"], "refund_status": "SUCCESS", "refund_id": "wx-r", "amount": Row{"total": 22000, "refund": 22000}}
	if notification(t, a, "refunds", d, false) != 204 || o["status"] != "refunded" || a.db["products"][0]["status"] != "sold" {
		t.Fatal("refund result")
	}
	stored := reopen(t, a)
	done := stored.index.orders[id]
	if done["status"] != "refunded" || done["shareReturned"] != true || done["refundId"] != "wx-r" || stored.index.products["item"]["status"] != "sold" {
		t.Fatal("lost settlement and refund on restart")
	}
}
func TestPendingPaymentCannotReleaseInventoryUntilKnown(t *testing.T) {
	var o Row
	found := false
	a, buyer, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		if found {
			return 200, paidData(o)
		}
		return 404, Row{"code": "ORDER_NOT_EXIST"}
	})
	o = a.createOrder(buyer, "item")
	o["prepayAttempted"] = true
	path := "/orders/" + str(o["id"]) + "/actions"
	result(t, a, 409, "POST", path, "buyer", Row{"action": "cancel"})
	if a.db["products"][0]["status"] != "reserved" {
		t.Fatal("unknown payment released")
	}
	found = true
	result(t, a, 200, "POST", path, "buyer", Row{"action": "cancel"})
	if o["status"] != "paid" {
		t.Fatal("lost payment")
	}
}
func TestSellerNeedsWeChatApprovalBeforePublicReview(t *testing.T) {
	var applyCode string
	a, _, seller := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		if r.URL.Path == "/sns/jscode2session" {
			return 200, Row{"openid": "wx-login"}
		}
		if r.Method == "POST" {
			applyCode = str(b["out_request_no"])
			return 200, Row{"out_request_no": applyCode, "applyment_id": "123"}
		}
		return 200, Row{"out_request_no": applyCode, "applyment_state": "FINISH", "sub_mchid": "100003"}
	})
	t.Setenv("OPS_TOKEN", strings.Repeat("o", 32))
	token := str(result(t, a, 200, "POST", "/auth/wechat", "", Row{"agreed": true, "code": "123"})["token"])
	result(t, a, 200, "GET", "/me", token, nil)
	seller["onboardingStatus"] = "not_started"
	delete(seller, "subMchid")
	p := a.db["products"][0]
	p["status"] = "pending_review"
	a.save()
	if len(feedItems(t, a, "")) != 0 {
		t.Fatal("unreviewed inventory exposed")
	}
	result(t, a, 401, "GET", "/ops/queue", "seller", nil)
	op := osToken()
	result(t, a, 409, "POST", "/ops/products/item", op, Row{"approved": true})
	code := str(result(t, a, 200, "POST", "/seller/onboarding", "seller", nil)["code"])
	result(t, a, 200, "POST", "/ops/sellers/"+code, op, Row{"organization_type": "2401"})
	result(t, a, 200, "POST", "/seller/onboarding/refresh", "seller", nil)
	result(t, a, 200, "POST", "/ops/products/item", op, Row{"approved": true})
	if len(feedItems(t, a, "")) != 1 || seller["subMchid"] != "100003" {
		t.Fatal("approval")
	}
}
func osToken() string { return strings.Repeat("o", 32) }

func TestFractionalCentsDoNotChangePaymentOrRefund(t *testing.T) {
	a, buyer, _ := wxFixture(t, nil)
	o := a.createOrder(buyer, "item")
	o["prepayAttempted"] = true
	wrong := paidData(o)
	objects(wrong["sub_orders"])[0]["amount"] = Row{"total_amount": 22000.9, "currency": "CNY"}
	if notification(t, a, "payments", wrong, false) != 400 || o["status"] != "pending" || a.index.products["item"]["status"] != "reserved" {
		t.Fatal("小数分不能截断后入账")
	}
	if notification(t, a, "payments", paidData(o), false) != 204 {
		t.Fatal("正确的整分金额应入账")
	}
	o["status"], o["refundNo"] = "refunding", "R1"
	refund := Row{"sub_mchid": "100002", "out_refund_no": "R1", "transaction_id": "wx-tx", "out_trade_no": o["subTradeNo"], "refund_status": "SUCCESS", "refund_id": "r-1", "amount": Row{"total": 22000, "refund": 22000.5}}
	if notification(t, a, "refunds", refund, false) != 400 || o["status"] != "refunding" || o["refundId"] != nil {
		t.Fatal("小数分不能截断后确认退款")
	}
}
