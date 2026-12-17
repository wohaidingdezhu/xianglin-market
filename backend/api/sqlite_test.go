package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
)

func persistFixture(t *testing.T, a *app) {
	t.Helper()
	a.file = filepath.Join(t.TempDir(), "集市 #1.sqlite")
	var err error
	a.storage, err = openSQLite(a.file, emptyData())
	if err != nil {
		t.Fatal(err)
	}
	a.save()
}

func reopen(t *testing.T, a *app) *app {
	t.Helper()
	current := newApp(true, a.file)
	t.Cleanup(current.close)
	current.wx = a.wx
	return current
}

func execSQL(t *testing.T, db *sql.DB, statement string, args ...any) {
	t.Helper()
	if _, err := db.Exec(statement, args...); err != nil {
		t.Fatal(err)
	}
}

func v2Fixture(t *testing.T, invalid bool) *app {
	t.Helper()
	original, _, _ := wxFixture(t, nil)
	data := original.db
	data["products"] = append(data["products"], Row{"id": "extra", "sellerId": "seller", "status": "pending_review"})
	data["messages"] = Rows{{"id": "old", "productId": "item", "senderId": "buyer", "receiverId": "seller", "text": "旧记录"}}
	data["orders"] = Rows{{"id": "old1", "productId": "item", "buyerId": "buyer", "sellerId": "seller", "status": "cancelled"}}
	if invalid {
		data["orders"] = append(data["orders"], copyRow(data["orders"][0]))
	}
	file := filepath.Join(t.TempDir(), "market.sqlite")
	conn, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, conn, `CREATE TABLE state(id INTEGER PRIMARY KEY,rev INTEGER NOT NULL,payload TEXT NOT NULL);
		INSERT INTO state VALUES(1,9,'collections-v2');
		CREATE TABLE collections(name TEXT PRIMARY KEY,payload TEXT NOT NULL);`)
	for name, items := range data {
		raw, err := json.Marshal(items)
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, conn, "INSERT INTO collections VALUES(?,?)", name, string(raw))
	}
	conn.Close()
	a := newApp(true, file)
	t.Cleanup(a.close)
	a.wx = original.wx
	return a
}

func TestSQLiteV2FirstMessageAndReopen(t *testing.T) {
	a := v2Fixture(t, false)
	if a.storage.rows || a.storage.rev != 9 {
		t.Fatal("v2 changed on read")
	}
	result(t, a, 201, "POST", "/messages", "seller", Row{"productId": "item", "receiverId": "buyer", "text": "可以自提"})
	current := reopen(t, a)
	if !current.storage.rows || current.storage.rev != 10 || len(current.db["messages"]) != 0 || current.db["products"][0]["id"] != "item" || current.index.orders["old1"]["status"] != "cancelled" {
		t.Fatal("incorrect v2 migration")
	}
	result(t, current, 201, "POST", "/messages", "buyer", Row{"productId": "item", "text": "好的"})
	current.save("favorites")
	again := reopen(t, current)
	chat := objects(result(t, again, 200, "GET", "/messages?view=chat&productId=item", "buyer", nil)["items"])
	if len(chat) != 3 || chat[0]["text"] != "旧记录" || chat[1]["text"] != "可以自提" || chat[2]["text"] != "好的" {
		t.Fatal("lost or duplicated messages", chat)
	}
	result(t, again, 403, "POST", "/messages", "seller", Row{"productId": "item", "receiverId": "unknown", "text": "测试"})
}

func TestSQLiteRejectsDuplicateLegacyIDsWithoutPartialUpgrade(t *testing.T) {
	a := v2Fixture(t, true)
	result(t, a, 503, "PUT", "/favorites", "buyer", Row{"productId": "item", "saved": true})
	original := reopen(t, a)
	if original.storage.rows || original.storage.rev != 9 || len(original.db["orders"]) != 2 || len(original.db["favorites"]) != 0 {
		t.Fatal("partial migration")
	}
	var tables int
	if err := original.storage.conn.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name LIKE 'market_%'").Scan(&tables); err != nil || tables != 0 {
		t.Fatal("schema was not rolled back", err)
	}
}

func TestSQLiteRollsBackOrderIfStockUpdateFails(t *testing.T) {
	a, _, _ := wxFixture(t, nil)
	persistFixture(t, a)
	rev := a.storage.rev
	execSQL(t, a.storage.conn, `CREATE TRIGGER reject_stock BEFORE UPDATE ON market_products BEGIN SELECT RAISE(ABORT,'test rollback'); END`)
	result(t, a, 503, "POST", "/orders", "buyer", Row{"productId": "item"})
	if a.stopped.Load() || a.storage.rev != rev || len(a.db["orders"]) != 0 || len(a.index.pending) != 0 || len(feedItems(t, a, "")) != 1 {
		t.Fatal("dirty memory after failed write")
	}
	restarted := reopen(t, a)
	if restarted.storage.rev != rev || len(restarted.db["orders"]) != 0 || restarted.index.products["item"]["status"] != "available" {
		t.Fatal("durable partial order")
	}
	execSQL(t, a.storage.conn, "DROP TRIGGER reject_stock")
	result(t, a, 201, "POST", "/orders", "buyer", Row{"productId": "item"})
}

func TestSQLitePendingIndexAndOneRowUpdates(t *testing.T) {
	a, _, _ := wxFixture(t, nil)
	a.db["products"] = append(a.db["products"], Row{"id": "extra", "sellerId": "seller", "status": "available"})
	persistFixture(t, a)
	execSQL(t, a.storage.conn, `CREATE TRIGGER unrelated BEFORE UPDATE ON market_products WHEN OLD.id='extra' BEGIN SELECT RAISE(ABORT,'unrelated product'); END;
	CREATE TRIGGER no_rewrite BEFORE DELETE ON market_products BEGIN SELECT RAISE(ABORT,'catalogue rewrite'); END;`)
	view := a.catalogue.Load()
	old := view.byID["item"].read()
	first := result(t, a, 201, "POST", "/orders", "buyer", Row{"productId": "item"})
	if a.catalogue.Load() != view || old["status"] != "available" || view.byID["item"].read()["status"] != "reserved" {
		t.Fatal("changed snapshot outside a single row")
	}
	b := reopen(t, a)
	rev := b.storage.rev
	retry := result(t, b, 201, "POST", "/orders", "buyer", Row{"productId": "item"})
	if first["id"] != retry["id"] || b.storage.rev != rev {
		t.Fatal("retry created a second pending order")
	}
	result(t, b, 200, "POST", "/orders/"+str(first["id"])+"/actions", "buyer", Row{"action": "cancel"})
	next := result(t, b, 201, "POST", "/orders", "buyer", Row{"productId": "item"})
	c := reopen(t, b)
	if next["id"] == first["id"] || c.index.pending["item"]["id"] != next["id"] || len(c.index.byUser["buyer"]) != 2 || len(c.index.byUser["seller"]) != 2 {
		t.Fatal("bad order index")
	}
}

func TestRollbackInvalidatesInFlightWechatResponse(t *testing.T) {
	pause, wait, resume := pauseUpstream(t)
	a, _, _ := wxFixture(t, func(r *http.Request, b Row) (int, Row) {
		pause()
		return 200, Row{"prepay_id": "stale"}
	})
	persistFixture(t, a)
	order := result(t, a, 201, "POST", "/orders", "buyer", Row{"productId": "item"})
	execSQL(t, a.storage.conn, `CREATE TRIGGER fail_message BEFORE INSERT ON market_messages BEGIN SELECT RAISE(ABORT,'test rollback'); END`)
	pay := asyncPost(a, "/payments/prepay", "buyer", Row{"orderId": order["id"]})
	wait()
	result(t, a, 503, "POST", "/messages", "buyer", Row{"productId": "item", "text": "测试"})
	resume()
	expectStatus(t, pay, 503)
	o := a.index.orders[str(order["id"])]
	if len(a.active) != 0 || o["status"] != "pending" || o["prepayAttempted"] != true || a.index.products["item"]["status"] != "reserved" {
		t.Fatal("lost payment intent")
	}
	if notification(t, a, "payments", paidData(o), false) != 204 || o["status"] != "paid" {
		t.Fatal("payment notification after recovery")
	}
}

func TestConcurrentBrowseDuringStockUpdates(t *testing.T) {
	a := fixture(t, false)
	buyer := loginDemo(t, a)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 60; i++ {
			for _, path := range []string{"/products/bike", "/feed?sort=latest"} {
				if code, _ := call(a, "GET", path, "", nil); code != 200 {
					t.Errorf("browse %d", code)
					return
				}
			}
		}
	}()
	for i := 0; i < 30; i++ {
		o := result(t, a, 201, "POST", "/orders", buyer, Row{"productId": "bike"})
		result(t, a, 200, "POST", "/orders/"+str(o["id"])+"/actions", buyer, Row{"action": "cancel"})
	}
	wg.Wait()
}
