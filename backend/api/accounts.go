package main

import (
	"cmp"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
)

func (a *app) user(r *http.Request) Row {
	s := a.db["sessions"].find("token", strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	ensure(s != nil && num(s["expiresAt"]) > now() && (!a.live || s["scope"] == os.Getenv("WX_APP_ID")), 401, "请先登录")
	u := a.db["users"].find("id", s["userId"])
	ensure(u != nil, 401, "登录已失效")
	return u
}
func (a *app) auth(b Row, path string) Row {
	ensure(b["agreed"] == true, 400, "请先同意用户协议与隐私说明")
	mode := env("LOGIN_MODE", "demo")
	openid := "demo-local-buyer"
	name := "乡邻体验官"
	scope := "demo"
	if path == "/auth/wechat" {
		ensure(mode == "wechat", 503, "微信登录尚未配置")
		code := text(b, "code", 1, 256)
		openid = outsideStore(a, func() string { return a.wx.login(code) })
		scope = os.Getenv("WX_APP_ID")
		name = "新乡邻"
	} else {
		ensure(mode == "demo", 404, "体验登录未开启")
	}
	u := a.db["users"].find("openid", openid)
	changed := []string{"sessions"}
	if u == nil {
		changed = append(changed, "users")
		u = Row{"id": token(16), "name": name, "openid": openid, "village": "青山镇", "onboardingStatus": "not_started"}
		a.db["users"] = append(a.db["users"], u)
	}
	t := token(32)
	a.db["sessions"] = slices.DeleteFunc(a.db["sessions"], func(s Row) bool { return num(s["expiresAt"]) <= now() })
	a.db["sessions"] = append(a.db["sessions"], Row{"token": t, "userId": u["id"], "scope": scope, "expiresAt": now() + 7*86400000})
	a.save(changed...)
	return Row{"token": t, "user": profile(u)}
}
func (a *app) favoriteIDs(u Row) []string {
	ids := []string{}
	for _, f := range a.db["favorites"] {
		if f["userId"] == u["id"] {
			ids = append(ids, str(f["productId"]))
		}
	}
	return ids
}

func (a *app) account(u Row, q url.Values) Row {
	o := profile(u)
	if q.Get("view") == "basic" {
		return o
	}
	ids := a.favoriteIDs(u)
	o["favorites"] = ids
	view := a.catalogue.Load()
	if q.Get("include") == "saved" {
		saved := make(Rows, 0, len(ids))
		for _, id := range ids {
			if item := view.byID[id].read(); item != nil {
				saved = append(saved, public(item))
			}
		}
		slices.SortStableFunc(saved, func(x, y Row) int {
			return cmp.Compare(num(y["createdAt"]), num(x["createdAt"]))
		})
		o["saved"] = saved
	}
	ls := Rows{}
	for _, v := range view.byOwner[str(u["id"])] {
		product := v.read()
		item := public(product)
		if product["status"] == "rejected" {
			item["reviewReason"] = product["reviewReason"]
		}
		ls = append(ls, item)
	}
	o["listings"] = ls
	return o
}

func (a *app) updateProfile(u, b Row) {
	name := text(b, "name", 1, 16)
	ensure(slices.Contains(catalog.Villages[1:], str(b["village"])), 400, "请选择乡镇")
	u["name"] = name
	u["village"] = b["village"]
	updated := Rows{}
	for _, v := range a.db["products"] {
		if v["sellerId"] == u["id"] {
			updated = append(updated, v)
			v["seller"] = name
			v["avatar"] = string([]rune(name)[0])
		}
	}
	a.commit(writeSet{replace: []string{"users"}, products: updated})
}

func (a *app) favorite(u, b Row, m string) Row {
	id := str(b["productId"])
	index := slices.IndexFunc(a.db["favorites"], func(f Row) bool { return f["userId"] == u["id"] && f["productId"] == id })
	save := index < 0
	if m == "PUT" {
		var ok bool
		save, ok = b["saved"].(bool)
		ensure(ok, 400, "缺少收藏状态")
	}
	if save && index < 0 {
		ensure(a.catalogue.Load().byID[id] != nil, 404, "物品不存在")
		a.db["favorites"] = append(a.db["favorites"], Row{"userId": u["id"], "productId": id})
		a.save("favorites")
	}
	if !save && index >= 0 {
		a.db["favorites"] = slices.Delete(a.db["favorites"], index, index+1)
		a.save("favorites")
	}
	return Row{"saved": save}
}
