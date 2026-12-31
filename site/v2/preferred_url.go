package v2

import (
	"strings"

	"github.com/sunerpy/pt-tools/models"
)

// MatchURL 在站点定义的地址（URLs）里找 raw：不分大小写，末尾的 / 不算，找到时返回定义里的写法。
// 只认 URLs：网页地址（WebURL）、旧地址（LegacyURLs）与 tracker 主机都不算，协议、路径不同的也不算。
// 站点设置里的「首选地址」只能是这里认的地址：Cookie、API Key 只发给站点定义里的地址。
func (d *SiteDefinition) MatchURL(raw string) (string, bool) {
	want := normalizeSiteURL(raw)
	if d == nil || want == "" {
		return "", false
	}
	for _, u := range d.URLs {
		if normalizeSiteURL(u) == want {
			return u, true
		}
	}
	return "", false
}

// AllowsPreferredURL 报告这个站点能不能选首选地址：定义里另有网页地址（WebURL）的站点（M-Team、猪猪）不能。
// 它们的请求发到接口地址（BaseURL/api/…），URLs 里除了接口地址还有网页前端，网页前端不一定提供这些接口，
// 选了它可能整个站点都用不了。
func (d *SiteDefinition) AllowsPreferredURL() bool {
	return d != nil && d.WebURL == ""
}

// ResolvePreferredURL 返回站点 siteID 实际用的首选地址：stored 是站点定义的地址之一时返回定义里的写法；
// 空串、没有这个站点的定义、站点不能选首选地址（AllowsPreferredURL）、站点定义已经去掉了这个地址时返回空串，
// 调用方照旧用站点设置里的地址或定义的第一个地址。不认的地址一律不用，也不换成定义里别的地址。
func ResolvePreferredURL(siteID, stored string) string {
	if strings.TrimSpace(stored) == "" {
		return ""
	}
	def, ok := GetDefinitionRegistry().Get(siteID)
	if !ok || !def.AllowsPreferredURL() {
		return ""
	}
	u, _ := def.MatchURL(stored)
	return u
}

// SettingRequestBaseURL 是按一行站点设置访问站点用的地址（与 models.SiteConfig.RequestBaseURL 同一条规则）：
// 首选地址还在站点定义里时用它，否则用 APIUrl；空串交给 SiteRegistry.CreateSite，用定义的第一个地址。
// 直接拿 models.SiteSetting 新建站点实例的地方（登录探测）用它。
func SettingRequestBaseURL(setting models.SiteSetting) string {
	if u := ResolvePreferredURL(strings.ToLower(setting.Name), setting.PreferredURL); u != "" {
		return u
	}
	return setting.APIUrl
}

func normalizeSiteURL(raw string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "/"))
}
