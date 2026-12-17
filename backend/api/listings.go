package main

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"slices"
)

func (a *app) publish(b, u Row) Row {
	n, ok := b["price"].(float64)
	ensure(ok && n == float64(int64(n)) && n >= 100 && n <= 10000000, 400, "价格须为 1–100000 元")
	ensure(catalog.Categories.find("id", str(b["category"])) != nil && b["category"] != "all" && slices.Contains(catalog.Villages[1:], str(b["village"])), 400, "请选择分类和乡镇")
	img := str(b["image"])
	upload := a.db["uploads"].find("id", img)
	owned := upload != nil && upload["userId"] == u["id"]
	ensure(!a.live || owned, 400, "请上传实拍图")
	if !owned && catalog.Products.find("id", img) == nil {
		img = "pot"
	}
	cond := "正常使用"
	if b["condition"] != nil {
		cond = text(b, "condition", 1, 10)
	}
	status := "available"
	// 本地体验可立即展示，正式商品必须先通过运营审核。
	if a.live || env("LOGIN_MODE", "demo") == "wechat" {
		status = "pending_review"
	}
	p := Row{
		"id": token(16), "title": text(b, "title", 4, 40), "description": text(b, "description", 10, 1000),
		"price": int64(n), "original": int64(n), "category": b["category"],
		"village": b["village"], "area": text(b, "area", 1, 30), "condition": cond, "image": img,
		"sellerId": u["id"], "seller": u["name"], "avatar": string([]rune(str(u["name"]))[0]),
		"status": status, "delivery": "当面自提", "createdAt": now(), "sample": false,
	}
	a.db["products"] = append(Rows{p}, a.db["products"]...)
	a.commit(writeSet{products: Rows{p}})
	return public(p)
}

func (a *app) upload(b, u Row) Row {
	raw, e := base64.StdEncoding.DecodeString(str(b["base64"]))
	ensure(e == nil && len(raw) >= 16 && len(raw) <= 2<<20, 400, "图片须为 2MB 以内的 JPG 或 PNG")
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png"}[http.DetectContentType(raw)]
	ensure(ext != "", 400, "只支持 JPG、PNG")
	id := "upload-" + token(16) + ext
	dir := env("UPLOAD_DIR", ".data/uploads")
	if e = os.MkdirAll(dir, 0700); e != nil {
		fail(500, "图片保存失败")
	}
	if e = os.WriteFile(filepath.Join(dir, id), raw, 0600); e != nil {
		fail(500, "图片保存失败")
	}
	a.db["uploads"] = append(a.db["uploads"], Row{"id": id, "userId": u["id"]})
	a.save("uploads")
	return Row{"image": id, "url": "/uploads/" + id}
}

// 只有公开详情存在的物品才可新建举报。是否能下架由处理时的库存决定。
func (a *app) report(b, u Row) Row {
	id := str(b["productId"])
	ensure(a.catalogue.Load().byID[id] != nil, 404, "物品不存在")
	report := Row{
		"id": token(16), "userId": u["id"], "productId": id,
		"reason": text(b, "reason", 4, 300), "createdAt": now(),
	}
	a.db["reports"] = append(a.db["reports"], report)
	a.save("reports")
	return Row{"ok": true, "message": "举报已记录"}
}
