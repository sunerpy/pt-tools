package core

import (
	"fmt"
	"strings"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// siteConfigOf 把一行站点设置转成运行时的站点配置（Load、ListSites、GetSiteConf 共用），RSS 由调用方补上。
// 首选地址只取站点定义里还有的：不在定义里的（定义去掉了这个地址、或者库被直接改过）当作没选，用定义的第一个地址。
func siteConfigOf(ss models.SiteSetting, cookie string) models.SiteConfig {
	return models.SiteConfig{
		Enabled: boolPtr(ss.Enabled), AuthMethod: ss.AuthMethod, Cookie: cookie, APIKey: ss.APIKey, APIUrl: ss.APIUrl, Passkey: ss.Passkey,
		UploadLimitKBs: ss.UploadLimitKBs, DownloadLimitKBs: ss.DownloadLimitKBs, SeedingCapacityGB: ss.SeedingCapacityGB,
		HRMarkOnly: boolPtr(ss.HRMarkOnly), HRSeedTimeH: ss.HRSeedTimeH, HRUploadRatio: ss.HRUploadRatio,
		PreferredURL: v2.ResolvePreferredURL(strings.ToLower(ss.Name), ss.PreferredURL),
		RSS:          []models.RSSConfig{},
	}
}

// NormalizePreferredURL 检查站点 site 的首选地址（#1001）：空串是用站点定义的第一个地址；否则必须是站点定义 URLs 里的一个
// （不分大小写，末尾的 / 不算），返回定义里的写法。别的地址一律拒绝，不把 Cookie、API Key 发到站点定义以外的地址。
// 另有网页地址的站点（M-Team、猪猪，见 v2.SiteDefinition.AllowsPreferredURL）只能是空串。
// 错误里只列可选的地址，不回显填进来的值。
func NormalizePreferredURL(site, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	def, ok := v2.GetDefinitionRegistry().Get(strings.ToLower(site))
	if !ok || len(def.URLs) == 0 {
		return "", fmt.Errorf("站点 %s 没有内置的站点地址，不能设首选地址", site)
	}
	if !def.AllowsPreferredURL() {
		return "", fmt.Errorf("站点 %s 的请求发到接口地址，网页地址另算，不能设首选地址", site)
	}
	if u, ok := def.MatchURL(raw); ok {
		return u, nil
	}
	return "", fmt.Errorf("首选地址只能是站点 %s 内置的地址之一：%s", site, strings.Join(def.URLs, "、"))
}
