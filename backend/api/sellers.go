package main

import (
	"net/url"
	"slices"
	"strings"
)

// 审核通过和二级商户号缺一不可。冻结时保留原商户号用于历史订单核对。
func canCollect(u Row) bool {
	return u["onboardingStatus"] == "approved" && str(u["subMchid"]) != ""
}

func application(u Row) Row {
	return Row{"status": u["onboardingStatus"], "code": u["applicationCode"], "signUrl": u["signUrl"], "verificationUrl": u["verificationUrl"]}
}

func (a *app) onboard(p, m string, u Row) Row {
	if p == "/seller/onboarding" && m == "GET" {
		return application(u)
	}
	ensure(m == "POST", 405, "请求方法错误")
	defer a.begin("seller:" + str(u["id"]))()
	if p == "/seller/onboarding" {
		if u["applicationCode"] == nil {
			u["applicationCode"] = "XL-S-" + token(16)
			u["onboardingStatus"] = "requested"
			u["appliedAt"] = now()
			a.save("users")
		}
		return application(u)
	}
	ensure(p == "/seller/onboarding/refresh", 404, "接口不存在")
	if u["applicationCode"] == nil || u["onboardingStatus"] == "requested" {
		return application(u)
	}
	d := a.pay("GET", "/v3/ecommerce/applyments/out-request-no/"+url.PathEscape(str(u["applicationCode"])), nil)
	ensure(d["out_request_no"] == u["applicationCode"], 502, "微信申请单不匹配")
	status := map[string]string{
		"FINISH": "approved", "FROZEN": "blocked", "REJECTED": "rejected",
		"NEED_SIGN": "sign", "ACCOUNT_NEED_VERIFY": "verify", "CANCELED": "rejected",
		"AUDITING": "submitted", "CHECKING": "submitted",
	}[str(d["applyment_state"])]
	ensure(status != "", 502, "未知入驻状态")
	if status == "approved" {
		id := str(d["sub_mchid"])
		other := a.db["users"].find("subMchid", id)
		ensure(merchantID.MatchString(id) && (other == nil || other["id"] == u["id"]), 409, "二级商户号异常")
		u["subMchid"] = id
	}
	u["onboardingStatus"] = status
	delete(u, "signUrl")
	delete(u, "verificationUrl")
	if status == "sign" && strings.HasPrefix(str(d["sign_url"]), "https://") {
		u["signUrl"] = d["sign_url"]
	}
	if status == "verify" && strings.HasPrefix(str(d["legal_validation_url"]), "https://") {
		u["verificationUrl"] = d["legal_validation_url"]
	}
	a.save("users")
	return application(u)
}

// 只允许服务端运营命令提交进件。先保存 submitting，重试沿用原申请编号。
func (a *app) submitSeller(code string, b Row) Row {
	u := a.db["users"].find("applicationCode", code)
	ensure(u != nil, 404, "未找到入驻申请")
	defer a.begin("seller:" + str(u["id"]))()
	ensure(slices.Contains([]string{"requested", "submitting", "rejected"}, str(u["onboardingStatus"])), 409, "不可重复提交")
	ensure(slices.Contains([]string{"2401", "2500", "4", "2"}, str(b["organization_type"])), 400, "核对主体类型")
	b["out_request_no"] = code
	u["onboardingStatus"] = "submitting"
	a.save("users")
	d := a.pay("POST", "/v3/ecommerce/applyments/", b)
	ensure(d["out_request_no"] == code && d["applyment_id"] != nil, 502, "微信未确认申请")
	u["onboardingStatus"] = "submitted"
	a.save("users")
	return application(u)
}
