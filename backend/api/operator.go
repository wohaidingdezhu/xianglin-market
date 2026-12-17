package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func (w *wechat) media(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	ensure(slices.Contains([]string{".jpg", ".bmp", ".png", ".pdf"}, ext), 400, "仅支持 JPG、BMP、PNG 或 PDF")
	file, e := os.Open(path)
	ensure(e == nil, 400, "无法读取资料")
	defer file.Close()
	limit := int64(5 << 20)
	if ext == ".pdf" {
		limit = 15 << 19
	}
	raw, e := io.ReadAll(io.LimitReader(file, limit+1))
	ensure(e == nil && len(raw) > 0 && int64(len(raw)) <= limit, 400, "资料超出大小限制")
	filename := "merchant-material" + ext
	sum := sha256.Sum256(raw)
	meta, _ := json.Marshal(Row{"filename": filename, "sha256": hex.EncodeToString(sum[:])})
	var buf bytes.Buffer
	multi := multipart.NewWriter(&buf)
	part, e := multi.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="meta"`}, "Content-Type": {"application/json"}})
	if e != nil {
		panic(e)
	}
	part.Write(meta)
	part, e = multi.CreateFormFile("file", filename)
	if e != nil {
		panic(e)
	}
	part.Write(raw)
	multi.Close()
	endpoint := "/v3/merchant/media/upload"
	r, e := http.NewRequest("POST", "https://api.mch.weixin.qq.com"+endpoint, &buf)
	if e != nil {
		panic(e)
	}
	r.Header.Set("Content-Type", multi.FormDataContentType())
	d := w.signedRequest(r, endpoint, string(meta))
	id := str(d["media_id"])
	ensure(id != "", 502, "微信未返回资料编号")
	return id
}
func runOperator(args []string) {
	defer func() {
		if v := recover(); v != nil {
			if p, ok := v.(problem); ok {
				log.Fatal(p.message)
			}
			log.Fatal("操作未完成，请核对配置或微信后台")
		}
	}()
	ensure(len(args) > 0, 400, "使用 ops queue | submit | review | encrypt | media")
	switch args[0] {
	case "encrypt":
		k, e := x509.ParsePKIXPublicKey(keyBytes(os.Getenv("WX_PAY_PUBLIC_KEY_PATH")))
		ensure(e == nil, 400, "微信公钥格式无效")
		pub, ok := k.(*rsa.PublicKey)
		ensure(ok, 400, "需要 RSA 公钥")
		raw, e := io.ReadAll(io.LimitReader(os.Stdin, 4096))
		ensure(e == nil, 400, "资料读取失败")
		out, e := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, raw, nil)
		ensure(e == nil, 400, "字段加密失败")
		fmt.Println(base64.StdEncoding.EncodeToString(out))
		return
	case "media":
		ensure(len(args) == 2, 400, "使用 ops media <文件>")
		fmt.Println(newWechat(true).media(args[1]))
		return
	}
	endpoint, method := "/api/ops/queue", "GET"
	var b Row
	switch args[0] {
	case "queue":
	case "submit":
		ensure(len(args) == 2, 400, "使用 ops submit <申请编号>")
		method = "POST"
		endpoint = "/api/ops/sellers/" + url.PathEscape(args[1])
		ensure(json.NewDecoder(io.LimitReader(os.Stdin, 3<<20)).Decode(&b) == nil && b != nil, 400, "需要 JSON 进件资料")
	case "review":
		ensure(len(args) == 3 && (args[2] == "approve" || args[2] == "reject"), 400, "使用 ops review <物品ID> approve|reject")
		method = "POST"
		endpoint = "/api/ops/products/" + url.PathEscape(args[1])
		b = Row{"approved": args[2] == "approve"}
	default:
		fail(400, "未知运营命令")
	}
	ensure(len(os.Getenv("OPS_TOKEN")) >= 32, 400, "需要运营凭据")
	r, _ := request(method, "http://127.0.0.1:"+env("PORT", "3210")+endpoint, b)
	r.Header.Set("Authorization", "Bearer "+os.Getenv("OPS_TOKEN"))
	client := http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(r)
	ensure(e == nil, 502, "无法连接本机运营接口")
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	ensure(e == nil, 502, "响应未完成")
	if res.StatusCode/100 != 2 {
		var d Row
		json.Unmarshal(data, &d)
		fail(res.StatusCode, str(d["error"]))
	}
	fmt.Println(string(data))
}
