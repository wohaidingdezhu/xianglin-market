package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type problem struct {
	status  int
	message string
}

func fail(code int, msg string) { panic(problem{code, msg}) }

func ensure(ok bool, c int, msg string) {
	if !ok {
		fail(c, msg)
	}
}

func text(r Row, key string, lo, hi int) string {
	s := strings.TrimSpace(str(r[key]))
	n := utf8.RuneCountInString(s)
	ensure(n >= lo && n <= hi, 400, "请核对字段 "+key)
	return s
}

// dispatch 按数据来源划分锁的范围。公开浏览只读配置和已发布的商品快照。
// 其余路由在业务锁内执行，返回副本后释放锁，慢客户端写响应时不阻塞其他交易。
func (a *app) dispatch(r *http.Request, b Row, raw []byte) (int, any) {
	p := strings.TrimPrefix(r.URL.Path, "/api")
	m := r.Method
	q := r.URL.Query()
	ensure(!a.stopped.Load(), 503, "数据暂不可用，请稍后重试")
	switch {
	case m == "GET" && p == "/config":
		return 200, Row{"categories": catalog.Categories, "villages": catalog.Villages, "loginMode": env("LOGIN_MODE", "demo"), "paymentMode": env("PAYMENT_MODE", "demo"), "livePaymentsReady": a.live, "support": os.Getenv("APP_SUPPORT")}
	case m == "GET" && p == "/feed":
		return 200, a.feed(q)
	case m == "GET" && p == "/products":
		v := Rows{}
		for _, item := range a.products(q, false) {
			v = append(v, public(item))
		}
		return 200, v
	case m == "GET" && strings.HasPrefix(p, "/products/"):
		v := a.catalogue.Load().byID[p[len("/products/"):]].read()
		ensure(v != nil, 404, "物品不存在")
		return 200, public(v)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	// 等待锁期间，其他写入可能触发了无法恢复的数据库错误。
	ensure(!a.stopped.Load(), 503, "数据暂不可用，请稍后重试")
	switch {
	case m == "POST" && (p == "/auth/demo" || p == "/auth/wechat"):
		return 200, a.auth(b, p)
	case m == "POST" && (p == "/payments/notify" || p == "/refunds/notify"):
		ensure(a.live, 404, "支付未开启")
		data := a.wx.notification(r.Header, raw)
		if p == "/payments/notify" {
			a.paid(data)
		} else {
			a.refundResult(nil, data)
		}
		return 204, nil
	case strings.HasPrefix(p, "/ops/"):
		return 200, a.handleOps(r, p, b)
	}
	// 运营请求和微信通知各自鉴权。以下路径必须有普通用户会话。
	u := a.user(r)
	switch {
	case m == "POST" && p == "/auth/logout":
		t := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		a.db["sessions"] = slices.DeleteFunc(a.db["sessions"], func(s Row) bool { return s["token"] == t })
		a.save("sessions")
	case m == "GET" && p == "/me":
		return 200, a.account(u, q)
	case (m == "PUT" || m == "PATCH") && p == "/me":
		a.updateProfile(u, b)
	case m == "POST" && p == "/uploads":
		return 201, a.upload(b, u)
	case m == "POST" && p == "/products":
		return 201, a.publish(b, u)
	case m == "GET" && p == "/favorites":
		return 200, Row{"ids": a.favoriteIDs(u)}
	case (m == "POST" || m == "PUT") && p == "/favorites":
		return 200, a.favorite(u, b, m)
	case m == "POST" && p == "/reports":
		return 201, a.report(b, u)
	case m == "GET" && p == "/messages":
		return 200, a.messages(u, q)
	case m == "POST" && p == "/messages":
		return 201, a.sendMessage(u, b)
	case strings.HasPrefix(p, "/seller/onboarding"):
		ensure(a.live, 503, "当前环境未开通平台收付通")
		return 200, a.onboard(p, m, u)
	case m == "GET" && p == "/orders":
		out := Rows{}
		for _, o := range a.index.byUser[str(u["id"])] {
			out = append(out, orderView(o, u))
		}
		slices.Reverse(out)
		return 200, out
	case m == "POST" && p == "/orders":
		return 201, orderView(a.createOrder(u, str(b["productId"])), u)
	case m == "POST" && strings.HasPrefix(p, "/orders/") && strings.HasSuffix(p, "/actions"):
		o := a.owned(strings.TrimSuffix(strings.TrimPrefix(p, "/orders/"), "/actions"), u)
		defer a.begin("order:" + str(o["id"]))()
		a.action(o, u, str(b["action"]))
		return 200, orderView(o, u)
	case m == "POST" && p == "/payments/prepay":
		ensure(a.live, 503, "演示环境未开启微信支付")
		o := a.owned(str(b["orderId"]), u)
		defer a.begin("order:" + str(o["id"]))()
		return 200, Row{"mode": "wechat", "payment": a.prepay(o, u)}
	default:
		fail(404, "接口不存在")
	}
	return 200, Row{"ok": true}
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if ex := recover(); ex != nil {
			p, ok := ex.(problem)
			if _, up := ex.(upstream); up {
				p = problem{502, "微信服务暂未受理，请稍后同步"}
				ok = true
			}
			if !ok {
				p = problem{500, "服务暂时不可用"}
				log.Printf("request failed: %T", ex)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(p.status)
			json.NewEncoder(w).Encode(Row{"error": p.message})
		}
	}()
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "no-store")
	}
	if r.URL.Path == "/ops" || strings.HasPrefix(r.URL.Path, "/ops/") {
		serveDesk(w, r)
		return
	}
	if a.opsPreview {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/ops/", http.StatusTemporaryRedirect)
			return
		}
		ensure(strings.HasPrefix(r.URL.Path, "/api/ops/"), 404, "演示后台只提供运营功能")
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		if strings.HasPrefix(r.URL.Path, "/uploads/") {
			id := strings.TrimPrefix(r.URL.Path, "/uploads/")
			ok, _ := regexp.MatchString("^upload-[0-9a-f-]+\\.(png|jpg)$", id)
			a.mu.Lock()
			exists := a.db["uploads"].find("id", id) != nil
			a.mu.Unlock()
			ensure(!a.stopped.Load(), 503, "数据暂不可用，请稍后重试")
			ensure(ok && exists, 404, "图片不存在")
			http.ServeFile(w, r, filepath.Join(env("UPLOAD_DIR", ".data/uploads"), id))
			return
		}
		http.FileServer(http.Dir("dist/h5")).ServeHTTP(w, r)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 3<<20))
	ensure(e == nil, 413, "内容过大")
	b := Row{}
	if len(bytes.TrimSpace(raw)) > 0 {
		ensure(json.Unmarshal(raw, &b) == nil && b != nil, 400, "请求格式错误")
	}
	code, result := a.dispatch(r, b, raw)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if code != 204 {
		json.NewEncoder(w).Encode(result)
	}
}

func serveDesk(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
	if r.URL.Path == "/ops" {
		http.Redirect(w, r, "/ops/", http.StatusTemporaryRedirect)
		return
	}
	http.StripPrefix("/ops", http.FileServer(http.Dir("dist/ops"))).ServeHTTP(w, r)
}
