package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 模拟浏览器从 HTTP 入口进入，确保测试同时覆盖权限、序列化、路由和业务校验。
func deskRequest(t *testing.T, method, path, key string, body Row) *http.Request {
	t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, "/api/ops/"+path, &payload)
	r.Header.Set("X-Market-Desk", "1")
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	return r
}

func deskCall(t *testing.T, a *app, want int, method, path, key string, body Row) Row {
	t.Helper()
	w := httptest.NewRecorder()
	a.ServeHTTP(w, deskRequest(t, method, path, key, body))
	if w.Code != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	var out Row
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func deskLogin(t *testing.T, a *app) string {
	t.Helper()
	key := strings.Repeat("w", 32)
	t.Setenv("OPS_TOKEN", osToken())
	t.Setenv("OPS_WEB_TOKEN", key)
	session := str(deskCall(t, a, 200, "POST", "session", key, nil)["session"])
	if session == "" || session == key {
		t.Fatal("没有签发独立会话")
	}
	return session
}

func TestDeskSessionAndCommandPermissions(t *testing.T) {
	a := fixture(t, true)
	t.Setenv("OPS_TOKEN", osToken())
	for _, key := range []string{"", "abc", osToken()} {
		t.Setenv("OPS_WEB_TOKEN", key)
		deskCall(t, a, 404, "POST", "session", key, nil)
	}
	session := deskLogin(t, a)
	deskCall(t, a, 401, "POST", "session", osToken(), nil)
	for _, key := range []string{"", osToken(), strings.Repeat("w", 32)} {
		deskCall(t, a, 401, "GET", "dashboard", key, nil)
	}
	deskCall(t, a, 200, "GET", "dashboard", session, nil)
	deskCall(t, a, 404, "POST", "sellers/code", session, Row{"organization_type": "2401"})
	deskCall(t, a, 404, "POST", "reset", session, nil)
	result(t, a, 401, "GET", "/ops/queue", session, nil)
	result(t, a, 200, "GET", "/ops/queue", osToken(), nil)
	deskCall(t, a, 200, "DELETE", "session", session, nil)
	deskCall(t, a, 401, "GET", "dashboard", session, nil)
	session = deskLogin(t, a)
	a.opsSessions[session] = now() - 1
	deskCall(t, a, 401, "GET", "dashboard", session, nil)
}

func TestDeskPreviewIsolationAndPagination(t *testing.T) {
	a := fixture(t, false)
	deskCall(t, a, 404, "GET", "dashboard", "", nil)
	a.opsPreview = true
	a.seedDeskDemo()
	a.live = true
	deskCall(t, a, 404, "GET", "dashboard", "", nil)
	a.live = false
	result(t, a, 404, "POST", "/auth/demo", "", Row{"agreed": true})
	result(t, a, 404, "GET", "/feed", "", nil)
	result(t, a, 401, "GET", "/ops/queue", osToken(), nil)
	deskCall(t, a, 400, "GET", "dashboard?filter=invalid", "", nil)
	page := deskCall(t, a, 200, "GET", "dashboard?filter=all&page=90", "", nil)
	if page["preview"] != true || num(page["page"]) != 2 || len(objects(page["items"])) != 2 {
		t.Fatal(page)
	}
	query := "dashboard?q=王师傅"
	page = deskCall(t, a, 200, "GET", query, "", nil)
	if num(page["total"]) != 1 || num(object(page["counts"])["products"]) != 5 {
		t.Fatal(page)
	}
	deskCall(t, a, 409, "POST", "products/washer", "", Row{"approved": true})
	deskCall(t, a, 200, "POST", "products/bike", "", Row{"approved": true})
	deskCall(t, a, 200, "POST", "reset", "", nil)
	if a.index.products["bike"]["status"] != "pending_review" {
		t.Fatal("演示重置失败")
	}
}

func TestDeskReviewEligibilityAndPrivateReason(t *testing.T) {
	a, _, seller := wxFixture(t, nil)
	session := deskLogin(t, a)
	p := a.index.products["item"]
	p["status"] = "pending_review"
	seller["onboardingStatus"] = "submitted"
	a.save()
	deskCall(t, a, 409, "POST", "products/item", session, Row{"approved": true})
	deskCall(t, a, 400, "POST", "products/item", session, Row{"approved": false, "reason": "短"})
	reason := "请补充桌面破损处的实拍图"
	deskCall(t, a, 200, "POST", "products/item", session, Row{"approved": false, "reason": reason})
	deskCall(t, a, 409, "POST", "products/item", session, Row{"approved": true})
	me := result(t, a, 200, "GET", "/me", "seller", nil)
	if objects(me["listings"]).find("id", "item")["reviewReason"] != reason {
		t.Fatal("卖家看不到驳回原因")
	}
	if public(p)["reviewReason"] != nil || public(p)["reviewedAt"] != nil {
		t.Fatal("公开接口包含审核信息")
	}
	result(t, a, 404, "GET", "/products/item", "", nil)
	seller["onboardingStatus"] = "approved"
	other := copyRow(p)
	other["id"], other["status"] = "new", "pending_review"
	a.db["products"] = append(a.db["products"], other)
	a.save()
	deskCall(t, a, 200, "POST", "products/new", session, Row{"approved": true})
	if len(feedItems(t, a, "")) != 1 || a.catalogue.Load().byID["new"] == nil {
		t.Fatal("未更新可见商品索引")
	}
}

func TestDeskReportAndProductAreAtomic(t *testing.T) {
	a, _, _ := wxFixture(t, nil)
	session := deskLogin(t, a)
	persistFixture(t, a)
	result(t, a, 201, "POST", "/reports", "buyer", Row{"productId": "item", "reason": "实物有破损"})
	reports := objects(deskCall(t, a, 200, "GET", "dashboard?section=reports", session, nil)["items"])
	if len(reports) != 1 || reports[0]["canRemove"] != true || reports[0]["userId"] != nil {
		t.Fatal(reports)
	}
	path := "reports/" + str(reports[0]["id"])
	remove := Row{"resolution": "remove", "reason": "请补全瑕疵信息"}
	// 故意使商品更新失败，验证举报和商品一起回滚，随后可重试。
	execSQL(t, a.storage.conn, "CREATE TRIGGER reject_update BEFORE UPDATE ON market_products BEGIN SELECT RAISE(ABORT, 'test rollback'); END")
	deskCall(t, a, 503, "POST", path, session, remove)
	if a.db["reports"][0]["handledAt"] != nil || len(feedItems(t, a, "")) != 1 {
		t.Fatal("回滚后状态不一致")
	}
	execSQL(t, a.storage.conn, "DROP TRIGGER reject_update")
	deskCall(t, a, 200, "POST", path, session, remove)
	deskCall(t, a, 409, "POST", path, session, remove)
	current := reopen(t, a)
	if current.db["reports"][0]["resolution"] != "remove" || current.index.products["item"]["status"] != "rejected" || len(feedItems(t, current, "")) != 0 {
		t.Fatal("重启后状态不一致")
	}
}

func TestDeskCannotRemoveReservedItem(t *testing.T) {
	a, buyer, _ := wxFixture(t, nil)
	session := deskLogin(t, a)
	result(t, a, 201, "POST", "/reports", "buyer", Row{"productId": "item", "reason": "重复发布商品"})
	report := a.db["reports"][0]
	before := objects(deskCall(t, a, 200, "GET", "dashboard?section=reports", session, nil)["items"])
	if len(before) != 1 || before[0]["canRemove"] != true {
		t.Fatal("下单前应可处理")
	}
	path := "reports/" + str(report["id"])
	// 运营打开详情后，另一个请求刚好预订了商品。提交时必须再次检查库存。
	o := a.createOrder(buyer, "item")
	deskCall(t, a, 409, "POST", path, session, Row{"resolution": "remove", "reason": "下架重复商品"})
	if report["handledAt"] != nil || o["status"] != "pending" || a.index.products["item"]["status"] != "reserved" {
		t.Fatal("影响了预订库存")
	}
	deskCall(t, a, 200, "POST", path, session, Row{"resolution": "dismiss", "reason": "已核实为不同商品"})
	if report["resolution"] != "dismiss" {
		t.Fatal(report)
	}
}

func TestDeskSellerRefreshHidesPrivateData(t *testing.T) {
	a, _, seller := wxFixture(t, func(r *http.Request, _ Row) (int, Row) {
		if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/out-request-no/S1") {
			t.Fatal("只能查询原入驻申请")
		}
		return 200, Row{"out_request_no": "S1", "applyment_state": "FROZEN"}
	})
	session := deskLogin(t, a)
	seller["applicationCode"], seller["signUrl"] = "S1", "https://test.invalid/signed"
	page := deskCall(t, a, 200, "GET", "dashboard?section=sellers&filter=all", session, nil)
	row := objects(page["items"])[0]
	if row["id"] != "S1" || row["signUrl"] != nil || row["subMchid"] != nil {
		t.Fatal(row)
	}
	deskCall(t, a, 200, "POST", "sellers/S1/refresh", session, nil)
	if seller["onboardingStatus"] != "blocked" || len(feedItems(t, a, "")) != 0 {
		t.Fatal("受限卖家仍可交易")
	}
}

func TestDeskRefundOnlyQueriesOriginalNumber(t *testing.T) {
	var o Row
	calls := 0
	a, buyer, _ := wxFixture(t, func(r *http.Request, _ Row) (int, Row) {
		calls++
		if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/out-refund-no/R1") || r.URL.Query().Get("sub_mchid") != "100002" {
			t.Fatal("运营操作只能按原单查询")
		}
		if calls == 1 {
			return 404, Row{"code": "RESOURCE_NOT_EXISTS"}
		}
		return 200, Row{"sub_mchid": "100002", "out_refund_no": "R1", "transaction_id": "wx-tx", "out_trade_no": o["subTradeNo"], "status": "SUCCESS", "refund_id": "r-1", "amount": Row{"total": 22000, "refund": 22000}}
	})
	session := deskLogin(t, a)
	o = a.createOrder(buyer, "item")
	o["transactionId"], o["refundNo"], o["status"] = "wx-tx", "R1", "refund_issue"
	path := "orders/" + str(o["id"]) + "/refund-status"
	deskCall(t, a, 409, "POST", path, session, nil)
	if o["status"] != "refund_issue" || calls != 1 {
		t.Fatal("缺失原单时不可重提退款")
	}
	deskCall(t, a, 200, "POST", path, session, nil)
	deskCall(t, a, 409, "POST", path, session, nil)
	if o["status"] != "refunded" || calls != 2 {
		t.Fatal("应停止重复查单")
	}
}

// 两个窗口同时对同一件商品给出相反结论。无论谁先到，后到的请求都不能覆盖前者。
func TestDeskCompetingReviews(t *testing.T) {
	a, _, _ := wxFixture(t, nil)
	a.index.products["item"]["status"] = "pending_review"
	a.save()
	start := make(chan struct{})
	outcomes := make(chan int, 2)
	for _, approved := range []bool{true, false} {
		req := deskRequest(t, "POST", "products/item", deskLogin(t, a), Row{"approved": approved, "reason": "请补充实拍照片"})
		go func() {
			<-start
			w := httptest.NewRecorder()
			a.ServeHTTP(w, req)
			outcomes <- w.Code
		}()
	}
	close(start)
	first, second := <-outcomes, <-outcomes
	if !(first == 200 && second == 409 || first == 409 && second == 200) {
		t.Fatalf("两个审核请求应只有一个成功，收到 %d 和 %d", first, second)
	}
	item := a.index.products["item"]
	visible := len(feedItems(t, a, ""))
	switch item["status"] {
	case "available":
		if visible != 1 || item["reviewReason"] != "" {
			t.Fatal("通过后商品或原因不一致")
		}
	case "rejected":
		if visible != 0 || item["reviewReason"] != "请补充实拍照片" {
			t.Fatal("驳回后商品或原因不一致")
		}
	default:
		t.Fatal("缺少最终审核结果")
	}
}
