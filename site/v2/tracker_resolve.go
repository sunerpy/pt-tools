package v2

import (
	"net/url"
	"regexp"
	"strings"
)

// TrackerResolver 按 tracker 或下载地址的主机名找出所属站点：先比主机名（TrackerHosts 与站点地址），
// 再比可注册域（如 tracker.hdsky.me 与 hdsky.me 同属 hdsky.me）。多个站点共用一个可注册域时只认主机名完全相同的。
//
// 它是注册表的一份快照；循环里判断很多种子时建一个复用，不要每次都调 ResolveSiteByTracker。
type TrackerResolver struct {
	byHost   map[string][]string
	byDomain map[string][]string
	defs     map[string]*SiteDefinition
}

// NewTrackerResolver 用当前注册的全部站点定义建一个解析器（含已停用的站点：旧种子仍归它们）。
func NewTrackerResolver() *TrackerResolver {
	return newTrackerResolver(GetDefinitionRegistry().GetAll())
}

// NewTrackerResolverFrom 用给定的站点定义建一个解析器（测试与只关心部分站点的调用方用）。
func NewTrackerResolverFrom(defs ...*SiteDefinition) *TrackerResolver {
	return newTrackerResolver(defs)
}

func newTrackerResolver(defs []*SiteDefinition) *TrackerResolver {
	r := &TrackerResolver{byHost: map[string][]string{}, byDomain: map[string][]string{}, defs: map[string]*SiteDefinition{}}
	for _, def := range defs {
		if def == nil || def.ID == "" {
			continue
		}
		r.defs[def.ID] = def
		for _, raw := range siteHostSources(def) {
			host := hostOf(raw)
			if host == "" {
				continue
			}
			r.byHost[host] = appendUnique(r.byHost[host], def.ID)
			r.byDomain[domainKey(host)] = appendUnique(r.byDomain[domainKey(host)], def.ID)
		}
	}
	return r
}

// siteHostSources 是能代表站点主机的地址：站点地址、网页地址、旧地址与 TrackerHosts。
func siteHostSources(def *SiteDefinition) []string {
	out := make([]string, 0, len(def.URLs)+len(def.LegacyURLs)+len(def.TrackerHosts)+1)
	out = append(out, def.URLs...)
	if def.WebURL != "" {
		out = append(out, def.WebURL)
	}
	out = append(out, def.LegacyURLs...)
	out = append(out, def.TrackerHosts...)
	return out
}

// Resolve 返回 tracker 地址（announce URL）所属站点的 ID。
func (r *TrackerResolver) Resolve(rawURL string) (string, bool) {
	if r == nil {
		return "", false
	}
	host := hostOf(rawURL)
	if host == "" {
		return "", false
	}
	if ids := r.byHost[host]; len(ids) == 1 {
		return ids[0], true
	}
	if ids := r.byDomain[domainKey(host)]; len(ids) == 1 {
		return ids[0], true
	}
	return "", false
}

// Definition 返回站点 ID 对应的定义。
func (r *TrackerResolver) Definition(siteID string) (*SiteDefinition, bool) {
	if r == nil {
		return nil, false
	}
	def, ok := r.defs[siteID]
	return def, ok
}

// ResolveDownloadURL 找出下载地址所属的站点与种子 ID；地址不属于任何内置站点或格式认不出时 ok 为 false。
func (r *TrackerResolver) ResolveDownloadURL(rawURL string) (siteID, torrentID string, ok bool) {
	siteID, ok = r.Resolve(rawURL)
	if !ok {
		return "", "", false
	}
	torrentID, ok = ParseDownloadURL(r.defs[siteID], rawURL)
	if !ok {
		return "", "", false
	}
	return siteID, torrentID, true
}

// ResolveSiteByTracker 是 NewTrackerResolver().Resolve 的简写，适合偶尔判断一次。
func ResolveSiteByTracker(announceURL string) (string, bool) {
	return NewTrackerResolver().Resolve(announceURL)
}

var (
	numericID        = regexp.MustCompile(`^\d+$`)
	unit3dDownloadRe = regexp.MustCompile(`^/torrents?/download/(\d+)(?:\.[^/]*)?/?$`)
	// iptDownloadRe 是 IPTorrents 的下载地址 /download.php/{id}/{文件名}.torrent（文件名可能编码过，也可能没有）
	iptDownloadRe = regexp.MustCompile(`^/download\.php/(\d+)(?:/[^/]*)?$`)
	// piggoDownloadRe 是猪猪实验室接口签发的下载地址 /v1/web/torrents/{id}/dl/{令牌}（约 24 小时有效，汇报成功后作废）
	piggoDownloadRe = regexp.MustCompile(`^/v1/web/torrents/(\d+)/dl/[^/]+$`)
	// piggoPageRe 是猪猪的种子页面：网页详情页 /detail/{id}（接口回的 page_url）、/torrents/{id}，以及实验室接口的
	// /v1/api/torrents/{id}
	piggoPageRe = regexp.MustCompile(`^(?:/v1/api)?/(?:detail|torrents)/(\d+)/?$`)
	// ttgDownloadRe 是 TTG 的下载地址 /dl/{id}/{一段}：网页上是 Cookie 下载用的一串数字（每次打开页面都不同），
	// 「种子链接」与 RSS 里是个人 passkey。打包下载 /dl/{id}/zip/{…} 不是种子文件，不认
	ttgDownloadRe = regexp.MustCompile(`^/dl/(\d+)/[^/]+/?$`)
	// ttgPageRe 是 TTG 的种子页 /t/{id}/（结尾的 / 可以没有）
	ttgPageRe = regexp.MustCompile(`^/t/(\d+)/?$`)
)

// ParseDownloadURL 按站点架构从种子下载地址里取出种子 ID：
// NexusPHP 与 HDDolby 是 download.php?id=，Unit3D 是 /torrents/download/{id}（RSS 链接带 .{key} 后缀），
// Gazelle 是 torrents.php?action=download&id=，IPTorrents 是 /download.php/{id}/{文件名}.torrent，
// FireFly（Star-space）是 /p_torrent/download.php?tid=（视频区与音乐区共用，带 passkey），
// 猪猪是 /v1/web/torrents/{id}/dl/{令牌}（临时地址，取出的种子 ID 用来重新签发），也认它换程序以前的 download.php?id=
// （种子编号沿用旧站的，同样只取编号、重新签发），TTG 是 /dl/{id}/{数字或 passkey}。
// M-Team 的下载地址是临时签名链接、不含种子 ID，返回 false；
// 地址的主机不属于这个站点时也返回 false。
func ParseDownloadURL(def *SiteDefinition, rawURL string) (string, bool) {
	if def == nil {
		return "", false
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return "", false
	}
	if !belongsToSite(def, strings.ToLower(u.Hostname())) {
		return "", false
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	q := u.Query()
	switch def.Schema {
	case SchemaNexusPHP, SchemaHDDolby:
		if strings.HasSuffix(path, "/download.php") && numericID.MatchString(q.Get("id")) {
			return q.Get("id"), true
		}
		// 改过路由的站点（HDCiTY 的 /download?id=…&cuhash=…）：按站点定义里的下载路径认
		if r := def.NexusRoutes; r != nil && r.DownloadPath != "" && path == strings.TrimRight(r.DownloadPath, "/") &&
			numericID.MatchString(q.Get("id")) {
			return q.Get("id"), true
		}
	case SchemaUnit3D:
		if m := unit3dDownloadRe.FindStringSubmatch(u.EscapedPath()); m != nil {
			return m[1], true
		}
	case SchemaGazelle:
		if strings.HasSuffix(path, "/torrents.php") && q.Get("action") == "download" && numericID.MatchString(q.Get("id")) {
			return q.Get("id"), true
		}
	case SchemaIPTorrents:
		if m := iptDownloadRe.FindStringSubmatch(u.EscapedPath()); m != nil {
			return m[1], true
		}
	case SchemaFireFly:
		if strings.HasSuffix(path, "/p_torrent/download.php") && numericID.MatchString(q.Get("tid")) {
			return q.Get("tid"), true
		}
	case SchemaPigGo:
		if m := piggoDownloadRe.FindStringSubmatch(u.EscapedPath()); m != nil {
			return m[1], true
		}
		if strings.HasSuffix(path, "/download.php") && numericID.MatchString(q.Get("id")) {
			return q.Get("id"), true
		}
	case SchemaTTG:
		if m := ttgDownloadRe.FindStringSubmatch(u.EscapedPath()); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// ParseTorrentPageURL 从站点上种子的地址里取出种子 ID（RSS 条目的 guid、link 与附件用）：下载地址照 ParseDownloadURL；
// 另认两种架构的种子页面：FireFly（Star-space）视频区与音乐区的详情页（/p_torrent/video_detail.php?tid=、
// /p_music/music_detail.php?tid=）与下载地址共用编号；猪猪的网页详情页 /detail/{id}、/torrents/{id} 与实验室接口的
// /v1/api/torrents/{id}（它的订阅格式没有核实，guid 可能是详情页地址）；TTG 的种子页 /t/{id}/ 与 details.php?id=
// （它的订阅格式也没有核实）；改过路由的 NexusPHP 站点按定义里的详情路径认（HDCiTY 的 /t-{id}）。别的架构的详情页不认；
// 地址的主机不属于这个站点时返回 false。
func ParseTorrentPageURL(def *SiteDefinition, rawURL string) (string, bool) {
	if id, ok := ParseDownloadURL(def, rawURL); ok {
		return id, true
	}
	if def != nil && def.Schema == SchemaNexusPHP && def.NexusRoutes != nil {
		u, err := url.Parse(strings.TrimSpace(rawURL))
		if err == nil && u.Hostname() != "" && belongsToSite(def, strings.ToLower(u.Hostname())) {
			if id := def.NexusRoutes.TorrentIDFromPath(u.String()); id != "" {
				return id, true
			}
		}
		return "", false
	}
	if def == nil || (def.Schema != SchemaFireFly && def.Schema != SchemaPigGo && def.Schema != SchemaTTG) {
		return "", false
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" || !belongsToSite(def, strings.ToLower(u.Hostname())) {
		return "", false
	}
	switch def.Schema {
	case SchemaFireFly:
		path := strings.TrimRight(u.EscapedPath(), "/")
		if !strings.HasSuffix(path, "/p_torrent/video_detail.php") && !strings.HasSuffix(path, "/p_music/music_detail.php") {
			return "", false
		}
		if tid := u.Query().Get("tid"); numericID.MatchString(tid) {
			return tid, true
		}
	case SchemaPigGo:
		if m := piggoPageRe.FindStringSubmatch(u.EscapedPath()); m != nil {
			return m[1], true
		}
	case SchemaTTG:
		if m := ttgPageRe.FindStringSubmatch(u.EscapedPath()); m != nil {
			return m[1], true
		}
		if strings.HasSuffix(u.EscapedPath(), "/details.php") && numericID.MatchString(u.Query().Get("id")) {
			return u.Query().Get("id"), true
		}
	}
	return "", false
}

// belongsToSite 判断 host 是不是站点的主机：与站点地址、tracker 主机里的任一个相同，或同属一个可注册域名。
// 改过路由的站点（HDCiTY）只认相同的主机：同可注册域名下还有放静态文件、DirectLink 的别的主机，
// 那些地址里的编号不是站点的种子编号（与驱动的 isSiteHost 一致）。
func belongsToSite(def *SiteDefinition, host string) bool {
	domain := domainKey(host)
	exact := def != nil && def.NexusRoutes != nil
	for _, raw := range siteHostSources(def) {
		h := hostOf(raw)
		if h != "" && (h == host || (!exact && domainKey(h) == domain)) {
			return true
		}
	}
	return false
}

// hostOf 取出地址里的小写主机名；只写了主机名（TrackerHosts 常见）也认。
func hostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "//" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// domainKey 是主机名的可注册域（eTLD+1）；IP 与算不出可注册域的主机名原样使用。
func domainKey(host string) string {
	if d := registrableDomain(host); d != "" {
		return d
	}
	return host
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
