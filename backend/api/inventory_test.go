package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
)

func TestFreezeHidesReviewedListingsAndRestoresOnlyEligibleItems(t *testing.T) {
	state := "FROZEN"
	a, _, seller := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		return 200, Row{"out_request_no": "test", "applyment_state": state, "sub_mchid": "100002"}
	})
	seller["applicationCode"] = "test"
	hidden := copyRow(a.db["products"][0])
	hidden["id"], hidden["status"] = "hidden", "pending_review"
	a.db["products"] = append(a.db["products"], hidden)
	a.save("products")
	result(t, a, 200, "PUT", "/favorites", "buyer", Row{"productId": "item", "saved": true})
	for _, status := range []string{"FROZEN", "FINISH"} {
		state = status
		result(t, a, 200, "POST", "/seller/onboarding/refresh", "seller", nil)
		count, want := 0, 404
		if state == "FINISH" {
			count, want = 1, 200
		}
		if len(feedItems(t, a, "")) != count {
			t.Fatal("incorrect seller eligibility in feed")
		}
		result(t, a, want, "GET", "/products/item", "", nil)
		result(t, a, 404, "GET", "/products/hidden", "", nil)
		user := result(t, a, 200, "GET", "/me?include=saved", "buyer", nil)
		if len(objects(user["saved"])) != count {
			t.Fatal("unavailable favorite exposed")
		}
		if state == "FROZEN" {
			owner := result(t, a, 200, "GET", "/me", "seller", nil)
			if objects(owner["listings"]).find("id", "item")["status"] != "paused" {
				t.Fatal("missing suspension notice")
			}
			result(t, a, 409, "POST", "/orders", "buyer", Row{"productId": "item"})
		}
	}
}

func TestProfileProjectionAndSnapshotReuse(t *testing.T) {
	a := fixture(t, false)
	token := loginDemo(t, a)
	p := result(t, a, 201, "POST", "/products", token, listing())
	view := a.catalogue.Load()
	result(t, a, 200, "PUT", "/favorites", token, Row{"productId": "bike", "saved": true})
	result(t, a, 201, "POST", "/messages", token, Row{"productId": "bike", "text": "可以看看吗"})
	if view != a.catalogue.Load() {
		t.Fatal("unrelated write rebuilt inventory")
	}
	basic := result(t, a, 200, "GET", "/me?view=basic", token, nil)
	if basic["id"] == nil || basic["listings"] != nil || basic["favorites"] != nil || basic["saved"] != nil {
		t.Fatal("basic account returned collections")
	}
	user := result(t, a, 200, "GET", "/me?include=saved", token, nil)
	saved, owned := objects(user["saved"]), objects(user["listings"])
	if len(saved) != 1 || saved[0]["id"] != "bike" || saved[0]["sellerId"] != nil || len(owned) != 1 || owned[0]["id"] != p["id"] {
		t.Fatal("incorrect profile projection")
	}
}

func TestRankerOfflineDoesNotBreakBrowsing(t *testing.T) {
	a := fixture(t, false)
	t.Setenv("FEED_CLASSPATH", t.TempDir())
	a.db["products"] = Rows{
		{"id": "cheapest", "price": 100, "createdAt": 1, "sample": true, "status": "available"},
		{"id": "new", "price": 300, "createdAt": 3, "status": "available"},
		{"id": "near", "price": 200, "createdAt": 2, "village": "溪口镇", "status": "available"},
	}
	a.save("products")
	if feedItems(t, a, "?sort=latest")[0]["id"] != "new" || feedItems(t, a, "?sort=price")[0]["id"] != "cheapest" || !a.ranker.retryAt.IsZero() {
		t.Fatal("simple sorting tried to use Java")
	}
	qs := "?near=" + url.QueryEscape("溪口镇")
	for i := 0; i < 2; i++ {
		items := feedItems(t, a, qs)
		if len(items) != 3 || items[0]["id"] != "near" || items[1]["id"] != "new" {
			t.Fatal("fallback priorities")
		}
	}
	if a.ranker.retryAt.IsZero() {
		t.Fatal("no backoff after missing ranker")
	}
}

func TestLegacySQLiteAtomicMigrationAndRevisionGuard(t *testing.T) {
	file := filepath.Join(t.TempDir(), "legacy.sqlite")
	legacy := Data{
		"orders":   {{"id": "order", "productId": "item", "status": "pending", "amount": 22000}},
		"products": {{"id": "item", "status": "reserved", "sellerId": "seller"}},
		"users":    {{"id": "seller", "onboardingStatus": "approved", "subMchid": "100002"}},
		"messages": {{"text": "旧消息 ' 核对"}},
	}
	b, _ := json.Marshal(legacy)
	db, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE state(id INTEGER PRIMARY KEY CHECK(id=1),rev INTEGER NOT NULL,payload TEXT NOT NULL); INSERT INTO state VALUES(1,17,?);", string(b)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	a := newApp(true, file)
	t.Cleanup(a.close)
	if a.storage.rows || a.storage.rev != 17 {
		t.Fatal("old snapshot changed on read")
	}
	a.db["favorites"] = Rows{{"userId": "buyer", "productId": "item"}}
	a.save("favorites")
	stale := newApp(true, file)
	t.Cleanup(stale.close)
	messages, err := queryRows(stale.storage.conn, "SELECT payload FROM market_messages")
	if err != nil || len(messages) != 1 {
		t.Fatal("legacy message lost", err)
	}
	if !stale.storage.rows || stale.storage.rev != 18 || len(stale.db["favorites"]) != 1 || messages[0]["text"] != "旧消息 ' 核对" {
		t.Fatal("old rows lost at migration")
	}
	a.setInventory(a.db["orders"][0], "paid", "sold")
	stale.db["favorites"] = Rows{}
	if err := stale.storage.commit(stale.db, writeSet{replace: []string{"products", "orders", "favorites"}}); !errors.Is(err, errStaleRevision) {
		t.Fatal("stale writer accepted")
	}
	current := newApp(true, file)
	t.Cleanup(current.close)
	if current.storage.rev != 19 || current.db["orders"][0]["status"] != "paid" || current.catalogue.Load().byID["item"].read()["status"] != "sold" || len(current.db["favorites"]) != 1 {
		t.Fatal("inconsistent restart or conflict wrote partial data")
	}
	current.db["favorites"] = Rows{}
	current.save("favorites")
	restarted := newApp(true, file)
	t.Cleanup(restarted.close)
	if len(restarted.db["favorites"]) != 0 {
		t.Fatal("deleted favorite came back on restart")
	}
}

func TestBrowseWhileJavaBusy(t *testing.T) {
	a := fixture(t, false)
	a.ranker.mu.Lock()
	defer a.ranker.mu.Unlock()
	for _, path := range []string{"/feed", "/feed?sort=latest", "/feed?sort=price"} {
		done := make(chan int, 1)
		go func() { status, _ := call(a, "GET", path, "", nil); done <- status }()
		expectStatus(t, done, 200)
	}
}

// 在临时 SQLite 库生成 5000 件在售商品，交替收藏和取消。
// 库初始化、初次迁移及最后的个人页读取不计入写入耗时。
func BenchmarkFavoriteWith5000Listings(b *testing.B) {
	b.Setenv("WX_APP_ID", "fixture")
	a := newApp(true, filepath.Join(b.TempDir(), "bench.sqlite"))
	b.Cleanup(a.close)
	a.db["users"] = Rows{{"id": "buyer", "openid": "stub", "name": "示例用户"}, {"id": "seller", "onboardingStatus": "approved", "subMchid": "100002"}}
	a.db["sessions"] = Rows{{"token": "buyer", "userId": "buyer", "scope": "fixture", "expiresAt": now() + 3600000}}
	for i := 0; i < 5000; i++ {
		p := copyRow(catalog.Products[i%len(catalog.Products)])
		p["sample"], p["id"], p["sellerId"] = false, fmt.Sprintf("%032d", i), "seller"
		a.db["products"] = append(a.db["products"], p)
	}
	a.save()
	id := a.db["products"][0]["id"]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		status, _ := call(a, "PUT", "/favorites", "buyer", Row{"productId": id, "saved": i%2 == 0})
		if status != 200 {
			b.Fatal(status)
		}
	}
	b.StopTimer()
	if status, _ := call(a, "PUT", "/favorites", "buyer", Row{"productId": id, "saved": true}); status != 200 {
		b.Fatal(status)
	}
	for path, metric := range map[string]string{"/me?include=saved": "bytes/profile", "/products": "bytes/catalogue"} {
		status, body := call(a, "GET", path, "buyer", nil)
		if status != 200 {
			b.Fatal(status)
		}
		b.ReportMetric(float64(len(body)), metric)
	}
}

func TestFeedRevalidationIncludesQueryAndStock(t *testing.T) {
	a := fixture(t, false)
	user := loginDemo(t, a)
	get := func(params string) Row { return result(t, a, 200, "GET", "/feed?"+params, "", nil) }
	original := get("sort=latest")
	version := str(original["version"])
	if version == "" {
		t.Fatal("missing feed version")
	}
	match := "sort=latest&ifVersion=" + version
	result(t, a, 200, "PUT", "/favorites", user, Row{"productId": "bike", "saved": true})
	if r := get(match); r["unchanged"] != true || r["items"] != nil {
		t.Fatal("favorite invalidated feed")
	}
	for _, params := range []string{"sort=price", "sort=latest&category=home", "sort=latest&near=other", "sort=latest&village=other", "sort=latest&q=test"} {
		if r := get(params + "&ifVersion=" + version); r["unchanged"] == true || r["items"] == nil {
			t.Fatal("reused wrong filter")
		}
	}
	result(t, a, 201, "POST", "/orders", user, Row{"productId": "bike"})
	updated := get(match)
	if updated["version"] == version || updated["items"] == nil || objects(updated["items"]).find("id", "bike") != nil {
		t.Fatal("reserved listing still cached")
	}
	p := result(t, a, 201, "POST", "/products", user, listing())
	if r := get("sort=latest&ifVersion=" + str(updated["version"])); objects(r["items"])[0]["id"] != p["id"] {
		t.Fatal("new listing not shown")
	}
}
