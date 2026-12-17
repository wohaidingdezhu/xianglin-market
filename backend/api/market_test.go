package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestMain(m *testing.M) {
	dir, e := os.MkdirTemp("", "market-java-*")
	if e != nil {
		panic(e)
	}
	if out, e := exec.Command("javac", "--release", "17", "-d", dir, "../feed/FeedRanker.java").CombinedOutput(); e != nil {
		panic(string(out))
	}
	os.Setenv("FEED_CLASSPATH", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
func fixture(t *testing.T, live bool) *app {
	t.Helper()
	a := newApp(live, "")
	a.wx = newWechat(false)
	t.Cleanup(a.close)
	return a
}
func call(a *app, method, path, token string, b Row) (int, []byte) {
	data, _ := json.Marshal(b)
	if b == nil {
		data = nil
	}
	r := httptest.NewRequest(method, "/api"+path, bytes.NewReader(data))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w.Code, w.Body.Bytes()
}
func result(t *testing.T, a *app, want int, method, path, token string, b Row) Row {
	t.Helper()
	code, data := call(a, method, path, token, b)
	if code != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, code, want, data)
	}
	d := Row{}
	json.Unmarshal(data, &d)
	return d
}
func loginDemo(t *testing.T, a *app) string {
	t.Helper()
	return str(result(t, a, 200, "POST", "/auth/demo", "", Row{"agreed": true})["token"])
}
func listing() Row {
	return Row{"title": "乡邻闲置收纳筐", "description": "自家闲置，有正常使用痕迹，可当面验货。", "price": float64(1800), "category": "home", "village": "溪口镇", "area": "上田村", "condition": "九成新", "image": "chair"}
}
func feedItems(t *testing.T, a *app, qs string) Rows {
	t.Helper()
	return objects(result(t, a, 200, "GET", "/feed"+qs, "", nil)["items"])
}
func TestPublishedListingAppearsFirstAndReservedLeavesFeed(t *testing.T) {
	a := fixture(t, false)
	token := loginDemo(t, a)
	p := result(t, a, 201, "POST", "/products", token, listing())
	rows := feedItems(t, a, "")
	if rows[0]["id"] != p["id"] || rows[0]["sellerId"] != nil {
		t.Fatal("public ranking or fields")
	}
	if len(feedItems(t, a, "?village="+url.QueryEscape("溪口镇")+"&q="+url.QueryEscape("收纳筐"))) != 1 {
		t.Fatal("filters")
	}
	o := result(t, a, 201, "POST", "/orders", token, Row{"productId": "bike", "amount": 1})
	if num(o["amount"]) != 26000 || feedItems(t, a, "").find("id", "bike") != nil {
		t.Fatal("reservation")
	}
	duplicate := result(t, a, 201, "POST", "/orders", token, Row{"productId": "bike"})
	if duplicate["id"] != o["id"] {
		t.Fatal("lost idempotency")
	}
	result(t, a, 200, "POST", "/orders/"+str(o["id"])+"/actions", token, Row{"action": "cancel"})
	if feedItems(t, a, "").find("id", "bike") == nil {
		t.Fatal("release")
	}
	result(t, a, 400, "POST", "/orders", token, Row{"productId": p["id"]})
}
func TestRankingModesAndCurrentInventoryDuringPaging(t *testing.T) {
	a := fixture(t, false)
	a.db["products"] = Rows{}
	for i := 0; i < 20; i++ {
		p := listing()
		p["id"] = fmt.Sprint(i)
		p["status"] = "available"
		p["sellerId"] = "A"
		if i == 2 {
			p["sellerId"] = "B"
		}
		p["createdAt"] = 20 - i
		p["price"] = 100 + i
		if i == 3 {
			p["village"] = "外镇"
		}
		a.db["products"] = append(a.db["products"], p)
	}
	for _, status := range []string{"pending_review", "rejected", "reserved", "sold"} {
		a.db["products"] = append(a.db["products"], Row{"id": status, "status": status})
	}
	a.save()
	page := result(t, a, 200, "GET", "/feed?near="+url.QueryEscape("溪口镇"), "", nil)
	first := objects(page["items"])
	if len(first) != 12 || first[0]["id"] != "0" || first[1]["id"] != "2" {
		t.Fatal("seller diversification")
	}
	sent := map[string]bool{}
	for _, p := range first {
		sent[str(p["id"])] = true
	}
	if sent["3"] {
		t.Fatal("home town preference")
	}
	a.db["products"].find("id", "19")["status"] = "reserved"
	a.save()
	next := feedItems(t, a, "?cursor="+str(page["nextCursor"]))
	if len(next) != 7 {
		t.Fatal("available count", len(next))
	}
	for _, p := range next {
		if sent[str(p["id"])] || p["id"] == "19" {
			t.Fatal("unstable cursor")
		}
	}
	if feedItems(t, a, "?sort=latest")[1]["id"] != "1" || feedItems(t, a, "?sort=price")[0]["id"] != "0" {
		t.Fatal("explicit sort")
	}
	result(t, a, 410, "GET", "/feed?cursor=expired", "", nil)
}
func TestAuthMessagingAndLogout(t *testing.T) {
	a := fixture(t, false)
	result(t, a, 401, "GET", "/orders", "", nil)
	result(t, a, 400, "POST", "/auth/demo", "", Row{})
	token := loginDemo(t, a)
	result(t, a, 400, "PUT", "/me", token, Row{"name": "无效资料", "village": "错误乡镇"})
	me := result(t, a, 200, "GET", "/me", token, nil)
	if me["name"] == "无效资料" || me["openid"] != nil {
		t.Fatal("profile")
	}
	result(t, a, 400, "POST", "/uploads", token, Row{"base64": "bad"})
	m := result(t, a, 201, "POST", "/messages", token, Row{"productId": "bike", "text": "方便试骑吗"})
	if m["peerId"] != "seller_lin" || m["senderId"] != nil {
		t.Fatal("message fields")
	}
	a.db["messages"] = append(a.db["messages"], Row{"senderId": "x", "receiverId": "y", "text": "unrelated"})
	_, b := call(a, "GET", "/messages", token, nil)
	if strings.Contains(string(b), "unrelated") {
		t.Fatal("message visibility")
	}
	result(t, a, 200, "POST", "/auth/logout", token, nil)
	result(t, a, 401, "GET", "/me", token, nil)
}
func TestConcurrentReservationAndDemoRefund(t *testing.T) {
	a := fixture(t, false)
	token := loginDemo(t, a)
	a.db["users"] = append(a.db["users"], Row{"id": "other"})
	a.db["sessions"] = append(a.db["sessions"], Row{"token": "other", "userId": "other", "expiresAt": now() + 60000})
	var wg sync.WaitGroup
	for _, s := range []string{token, "other"} {
		wg.Add(1)
		go func(s string) {
			defer wg.Done()
			code, _ := call(a, "POST", "/orders", s, Row{"productId": "bike"})
			if code != 201 && code != 409 {
				t.Errorf("reserve %d", code)
			}
		}(s)
	}
	wg.Wait()
	if len(a.db["orders"]) != 1 {
		t.Fatal("double reservation")
	}
	o := a.db["orders"][0]
	if o["buyerId"] == "other" {
		token = "other"
	}
	for _, act := range []string{"pay", "refund", "demoRefund"} {
		result(t, a, 200, "POST", "/orders/"+str(o["id"])+"/actions", token, Row{"action": act})
	}
	if o["status"] != "refunded" || a.db["products"].find("id", "bike")["status"] != "available" {
		t.Fatal("demo refund")
	}
	result(t, a, 503, "POST", "/payments/prepay", token, nil)
}
func TestExistingDemoAndSQLiteSnapshots(t *testing.T) {
	for _, live := range []bool{false, true} {
		file := filepath.Join(t.TempDir(), "db")
		a := newApp(live, file)
		t.Cleanup(a.close)
		a.db["orders"] = Rows{{"id": "existing", "refundNo": "R123", "amount": 1800, "status": "refunding"}}
		a.save()
		b := newApp(live, file)
		t.Cleanup(b.close)
		if b.db["orders"][0]["refundNo"] != "R123" || num(b.db["orders"][0]["amount"]) != 1800 {
			t.Fatal("snapshot")
		}
		if live && len(b.db["products"]) != 0 {
			t.Fatal("live samples")
		}
	}
}

func TestFavoriteFromFeedCanBeRetried(t *testing.T) {
	a := fixture(t, false)
	session := loginDemo(t, a)
	for _, saved := range []bool{true, true, false, false} {
		r := result(t, a, 200, "PUT", "/favorites", session, Row{"productId": "bike", "saved": saved})
		if r["saved"] != saved {
			t.Fatal("unexpected saved state")
		}
		ids := result(t, a, 200, "GET", "/favorites", session, nil)["ids"].([]any)
		if saved && (len(ids) != 1 || ids[0] != "bike") || !saved && len(ids) != 0 {
			t.Fatal("duplicate or stale favorite", ids)
		}
	}
	result(t, a, 401, "PUT", "/favorites", "", Row{"productId": "bike", "saved": true})
}
