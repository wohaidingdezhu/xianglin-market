package main

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Row 是与 JSON 字段一一对应的动态记录。map 赋值只复制引用，
// 公开读取前要复制记录，不能在返回结果上直接删改数据库字段。
type Row map[string]any
type Rows []Row
type Data map[string]Rows

//go:embed catalog.json
var catalogBytes []byte
var catalog struct {
	Categories Rows
	Villages   []string
	Products   Rows
}

type app struct {
	opsPreview  bool
	opsSessions map[string]int64
	mu          sync.Mutex
	active      map[string]bool
	feedMu      sync.Mutex
	catalogue   atomic.Pointer[inventory]
	db          Data
	file        string
	storage     *sqliteStore
	stopped     atomic.Bool
	generation  uint64
	index       tradeIndex
	live        bool
	wx          *wechat
	feeds       map[string]feedPage
	ranker      rankProcess
	cursor      int
}

func str(x any) string { s, _ := x.(string); return s }
func num(x any) int64 {
	switch n := x.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	}
	return 0
}
func now() int64 { return time.Now().UnixMilli() }
func token(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func (rows Rows) find(key string, v any) Row {
	for _, r := range rows {
		if r[key] == v {
			return r
		}
	}
	return nil
}
func copyRow(r Row, omit ...string) Row {
	o := Row{}
	for k, v := range r {
		o[k] = v
	}
	for _, k := range omit {
		delete(o, k)
	}
	return o
}
func imageURL(r Row) string {
	img := str(r["image"])
	if strings.HasPrefix(img, "upload-") {
		return "/uploads/" + img
	}
	return "/assets/" + img + ".png"
}

// 公开商品统一从这里输出。审核原因只由 account 补给该商品的发布者。
func public(r Row) Row {
	o := copyRow(r, "sellerId", "reviewReason", "reviewedAt")
	o["imageUrl"] = imageURL(r)
	o["illustration"] = !strings.HasPrefix(str(r["image"]), "upload-")
	return o
}
func profile(u Row) Row { return copyRow(u, "openid", "subMchid", "signUrl", "verificationUrl") }
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func emptyData() Data {
	data := Data{}
	for _, k := range strings.Fields("products users sessions orders messages favorites reports uploads") {
		data[k] = Rows{}
	}
	return data
}

func newApp(live bool, file string) *app {
	if catalog.Categories == nil {
		if err := json.Unmarshal(catalogBytes, &catalog); err != nil {
			panic(err)
		}
	}
	a := &app{db: emptyData(), live: live, file: file, feeds: map[string]feedPage{}, active: map[string]bool{}}
	if !live {
		for _, p := range catalog.Products {
			a.db["products"] = append(a.db["products"], copyRow(p))
		}
	}
	if file == "" {
		a.rebuildIndexes()
		return a
	}
	if e := os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		panic(e)
	}
	if live {
		var err error
		a.storage, err = openSQLite(file, a.db)
		if err != nil {
			panic(err)
		}
	} else if b, e := os.ReadFile(file); e == nil {
		if e = json.Unmarshal(b, &a.db); e != nil {
			panic(e)
		}
	} else if !os.IsNotExist(e) {
		panic(e)
	}
	a.rebuildIndexes()
	return a
}

// replace 用于整组写入，商品、订单和消息的日常变更只传变动的行。
type writeSet struct {
	replace                    []string
	products, orders, messages Rows
}

func (a *app) close() {
	if a.storage != nil {
		a.storage.conn.Close()
	}
	a.ranker.stop()
}

func (a *app) save(changed ...string) {
	if len(changed) == 0 {
		for name := range a.db {
			changed = append(changed, name)
		}
	}
	a.commit(writeSet{replace: changed})
}

// 先持久化整次业务变更，再更新交易索引与只读快照，避免读者看见未提交的库存。
func (a *app) commit(change writeSet) {
	if a.storage != nil {
		if err := a.storage.commit(a.db, change); err != nil {
			a.restoreAfterFailure(err)
			fail(503, "数据暂不可用，请稍后重试")
		}
		delete(a.db, "messages")
	} else if a.file != "" {
		a.saveDemo()
	}

	if slices.Contains(change.replace, "orders") {
		a.rebuildOrders()
	} else {
		for _, o := range change.orders {
			a.index.track(o)
		}
	}
	if slices.Contains(change.replace, "products") || a.live && slices.Contains(change.replace, "users") {
		a.snapshotListings()
	} else if len(change.products) > 0 {
		// 预订、售出、释放只替换对应商品的只读副本。发布和审核会改变可见范围。
		if len(change.orders) == 1 && len(change.products) == 1 && a.refreshStock(change.products[0]) {
			return
		}
		a.snapshotListings()
	}
}

// 写入失败时从同一已提交版本恢复，避免半笔订单留在内存。
// 若版本已经改变或无法核实，则停止业务请求，防止旧实例覆盖其他实例的写入。
func (a *app) restoreAfterFailure(cause error) {
	a.generation++
	if !errors.Is(cause, errStaleRevision) {
		clean := emptyData()
		reloaded := &sqliteStore{conn: a.storage.conn}
		if err := reloaded.load(clean); err == nil && reloaded.rev == a.storage.rev && reloaded.rows == a.storage.rows {
			a.db = clean
			a.rebuildIndexes()
			log.Printf("数据库写入回滚，已恢复版本 %d: %v", reloaded.rev, cause)
			return
		}
	}
	a.stopped.Store(true)
	log.Printf("数据库版本异常，已停止处理业务请求: %v", cause)
}

func (a *app) saveDemo() {
	b, e := json.Marshal(a.db)
	if e != nil {
		log.Fatal(e)
	}
	tmp, e := os.CreateTemp(filepath.Dir(a.file), ".snapshot-*")
	if e != nil {
		log.Fatal(e)
	}
	if _, e = bytes.NewReader(b).WriteTo(tmp); e == nil {
		e = tmp.Sync()
	}
	if ce := tmp.Close(); e == nil {
		e = ce
	}
	if e == nil {
		e = os.Rename(tmp.Name(), a.file)
	}
	if e != nil {
		log.Fatal(e)
	}
}
