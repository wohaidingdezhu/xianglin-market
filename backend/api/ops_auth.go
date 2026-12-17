package main

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
	"time"
)

func hasOpsKey(r *http.Request, key string) bool {
	return len(key) >= 32 && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}

// 会话表只驻留在当前 Go 进程，读写均在 dispatch 的业务锁内。
// 登录和注销直接返回响应，其他请求验证通过后返回 nil 继续匹配具体操作。
func (a *app) authorizeDesk(r *http.Request, p string) Row {
	m := r.Method

	key := os.Getenv("OPS_WEB_TOKEN")
	ensure(len(key) >= 32 && key != os.Getenv("OPS_TOKEN"), 404, "网页工作台未启用，请配置独立的运营口令")
	if p == "/ops/session" && m == "POST" {
		ensure(hasOpsKey(r, key), 401, "运营口令不正确")
		if a.opsSessions == nil {
			a.opsSessions = map[string]int64{}
		}
		for k, until := range a.opsSessions {
			if until <= now() {
				delete(a.opsSessions, k)
			}
		}
		ensure(len(a.opsSessions) < 64, 429, "当前登录会话过多")
		id := token(32)
		a.opsSessions[id] = now() + (30 * time.Minute).Milliseconds()
		return Row{"session": id}
	}
	session, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	ensure(bearer && a.opsSessions[session] > now(), 401, "请登录运营工作台")
	if p == "/ops/session" && m == "DELETE" {
		delete(a.opsSessions, session)
		return Row{"ok": true}
	}

	return nil
}
