package main

import (
	"bytes"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type wechat struct {
	tokenMu                                                       sync.Mutex
	client                                                        *http.Client
	appid, secret, mch, serial, kid, v3, notify, receiver, access string
	private                                                       *rsa.PrivateKey
	public                                                        *rsa.PublicKey
	fee                                                           int
	until                                                         time.Time
}
type upstream struct{ code string }

func object(v any) Row {
	switch m := v.(type) {
	case map[string]any:
		return Row(m)
	case Row:
		return m
	}
	return nil
}
func objects(v any) Rows {
	if r, ok := v.(Rows); ok {
		return r
	}
	xs, _ := v.([]any)
	r := Rows{}
	for _, x := range xs {
		r = append(r, object(x))
	}
	return r
}

var merchantID = regexp.MustCompile("^[0-9]{6,32}$")

func keyBytes(path string) []byte {
	b, e := os.ReadFile(path)
	if e != nil {
		log.Fatal("无法读取微信密钥文件")
	}
	p, _ := pem.Decode(b)
	if p == nil {
		log.Fatal("无效的 PEM")
	}
	return p.Bytes
}
func newWechat(live bool) *wechat {
	w := &wechat{client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, appid: os.Getenv("WX_APP_ID"), secret: os.Getenv("WX_APP_SECRET")}
	if !live {
		return w
	}
	for _, k := range strings.Fields("WX_APP_ID WX_APP_SECRET WX_MCH_ID WX_CERT_SERIAL WX_PRIVATE_KEY_PATH WX_PAY_PUBLIC_KEY_PATH WX_PAY_PUBLIC_KEY_ID WX_API_V3_KEY WX_NOTIFY_URL") {
		if os.Getenv(k) == "" {
			log.Fatal("缺少 " + k)
		}
	}
	w.mch = os.Getenv("WX_MCH_ID")
	w.serial = os.Getenv("WX_CERT_SERIAL")
	w.kid = os.Getenv("WX_PAY_PUBLIC_KEY_ID")
	w.v3 = os.Getenv("WX_API_V3_KEY")
	w.notify = os.Getenv("WX_NOTIFY_URL")
	w.receiver = os.Getenv("WX_FEE_RECEIVER_MCH_ID")
	var e error
	w.fee, e = strconv.Atoi(env("WX_PLATFORM_FEE_BPS", "0"))
	u, ue := url.Parse(w.notify)
	if e != nil || ue != nil || u.Scheme != "https" || u.Host == "" || u.Path != "/api/payments/notify" || u.RawQuery != "" || u.Fragment != "" || len(w.v3) != 32 || len(os.Getenv("OPS_TOKEN")) < 32 || env("LOGIN_MODE", "demo") != "wechat" || w.fee < 0 || w.fee > 100 || w.fee > 0 && !merchantID.MatchString(w.receiver) {
		log.Fatal("微信交易配置无效，请核对 .env.example")
	}
	raw := keyBytes(os.Getenv("WX_PRIVATE_KEY_PATH"))
	k, _ := x509.ParsePKCS8PrivateKey(raw)
	w.private, _ = k.(*rsa.PrivateKey)
	if w.private == nil {
		w.private, _ = x509.ParsePKCS1PrivateKey(raw)
	}
	p, _ := x509.ParsePKIXPublicKey(keyBytes(os.Getenv("WX_PAY_PUBLIC_KEY_PATH")))
	w.public, _ = p.(*rsa.PublicKey)
	if w.private == nil || w.public == nil {
		log.Fatal("需要 RSA 私钥和微信支付公钥")
	}
	return w
}
func (w *wechat) sign(s string) string {
	h := sha256.Sum256([]byte(s))
	b, e := rsa.SignPKCS1v15(rand.Reader, w.private, crypto.SHA256, h[:])
	if e != nil {
		fail(500, "签名失败")
	}
	return base64.StdEncoding.EncodeToString(b)
}
func (w *wechat) verify(h http.Header, data []byte) {
	ts := h.Get("Wechatpay-Timestamp")
	n := h.Get("Wechatpay-Nonce")
	t, e := strconv.ParseInt(ts, 10, 64)
	ensure(e == nil && t >= time.Now().Unix()-300 && t <= time.Now().Unix()+300 && n != "" && h.Get("Wechatpay-Serial") == w.kid, 400, "微信签名信息无效")
	sig, e := base64.StdEncoding.DecodeString(h.Get("Wechatpay-Signature"))
	hash := sha256.Sum256([]byte(ts + "\n" + n + "\n" + string(data) + "\n"))
	ensure(e == nil && rsa.VerifyPKCS1v15(w.public, crypto.SHA256, hash[:], sig) == nil, 400, "微信验签失败")
}
func (w *wechat) notification(h http.Header, b []byte) Row {
	w.verify(h, b)
	var event struct {
		Resource struct {
			Algorithm, Nonce, Ciphertext string
			AAD                          string `json:"associated_data"`
		}
	}
	ensure(json.Unmarshal(b, &event) == nil, 400, "通知格式无效")
	r := event.Resource
	block, e := aes.NewCipher([]byte(w.v3))
	ensure(e == nil, 500, "支付配置无效")
	g, _ := cipher.NewGCM(block)
	ct, e := base64.StdEncoding.DecodeString(r.Ciphertext)
	ensure(r.Algorithm == "AEAD_AES_256_GCM" && e == nil && len(r.Nonce) == g.NonceSize(), 400, "无效通知")
	plain, e := g.Open(nil, []byte(r.Nonce), ct, []byte(r.AAD))
	d := Row{}
	ensure(e == nil && json.Unmarshal(plain, &d) == nil, 400, "通知解密失败")
	return d
}
func (w *wechat) send(req *http.Request) (*http.Response, []byte) {
	res, e := w.client.Do(req)
	ensure(e == nil, 502, "微信连接暂时不可用")
	defer res.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	ensure(e == nil, 502, "微信响应未完成")
	return res, raw
}
func request(method, addr string, b Row) (*http.Request, string) {
	var raw []byte
	if b != nil {
		raw, _ = json.Marshal(b)
	}
	r, e := http.NewRequest(method, addr, bytes.NewReader(raw))
	if e != nil {
		fail(500, "接口配置错误")
	}
	r.Header.Set("Content-Type", "application/json")
	return r, string(raw)
}
func (w *wechat) pay(method, path string, b Row) Row {
	r, raw := request(method, "https://api.mch.weixin.qq.com"+path, b)
	return w.signedRequest(r, path, raw)
}
func (w *wechat) signedRequest(r *http.Request, path, raw string) Row {
	method := r.Method
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	n := token(16)
	s := w.sign(method + "\n" + path + "\n" + ts + "\n" + n + "\n" + raw + "\n")
	r.Header.Set("Authorization", fmt.Sprintf(`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",timestamp="%s",serial_no="%s",signature="%s"`, w.mch, n, ts, w.serial, s))
	r.Header.Set("Wechatpay-Serial", w.kid)
	r.Header.Set("Accept", "application/json")
	res, data := w.send(r)
	ok := res.StatusCode/100 == 2
	if ok || res.Header.Get("Wechatpay-Signature") != "" {
		w.verify(res.Header, data)
	}
	d := Row{}
	if len(data) > 0 {
		ensure(json.Unmarshal(data, &d) == nil, 502, "微信返回格式异常")
	}
	if !ok {
		panic(upstream{str(d["code"])})
	}
	return d
}
func (w *wechat) mini(path string, q url.Values, b Row) Row {
	method := "GET"
	if b != nil {
		method = "POST"
	}
	r, _ := request(method, "https://api.weixin.qq.com/"+path+"?"+q.Encode(), b)
	res, data := w.send(r)
	d := Row{}
	ensure(res.StatusCode/100 == 2 && json.Unmarshal(data, &d) == nil, 502, "微信服务暂时不可用")
	return d
}
func (w *wechat) login(code string) string {
	d := w.mini("sns/jscode2session", url.Values{"appid": {w.appid}, "secret": {w.secret}, "js_code": {code}, "grant_type": {"authorization_code"}}, nil)
	ensure(str(d["openid"]) != "" && num(d["errcode"]) == 0, 401, "微信登录失效，请重新登录")
	return str(d["openid"])
}
func (w *wechat) accessToken() string {
	w.tokenMu.Lock()
	defer w.tokenMu.Unlock()
	if w.access == "" || time.Now().After(w.until) {
		d := w.mini("cgi-bin/token", url.Values{"appid": {w.appid}, "secret": {w.secret}, "grant_type": {"client_credential"}}, nil)
		w.access = str(d["access_token"])
		w.until = time.Now().Add(time.Duration(num(d["expires_in"])-120) * time.Second)
		ensure(w.access != "", 502, "微信凭据获取失败")
	}
	return w.access
}
func (w *wechat) shippingAPI(path string, b Row) Row {
	for i := 0; i < 2; i++ {
		access := w.accessToken()
		d := w.mini("wxa/sec/order/"+path, url.Values{"access_token": {access}}, b)
		switch num(d["errcode"]) {
		case 0:
			return d
		case 40001, 42001:
			w.tokenMu.Lock()
			if w.access == access {
				w.access = ""
			}
			w.tokenMu.Unlock()
		default:
			fail(502, "微信订单同步失败")
		}
	}
	fail(502, "微信订单同步失败")
	return nil
}
func query(path string, b Row) string {
	q := url.Values{}
	for k, v := range b {
		q.Set(k, str(v))
	}
	return path + "?" + q.Encode()
}
func lookup(f func() Row) (data Row, found bool) {
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(upstream); ok && (e.code == "ORDER_NOT_EXIST" || e.code == "ORDERNOTEXIST" || e.code == "RESOURCE_NOT_EXISTS") {
				return
			}
			panic(v)
		}
	}()
	return f(), true
}
