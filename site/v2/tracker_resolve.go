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
	gayTorrentID     = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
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
	case SchemaGayTorrent:
		if path == "/download.php" && gayTorrentID.MatchString(q.Get("id")) {
			return q.Get("id"), true
		}
		if rest, ok := strings.CutPrefix(path, "/download.php/"); ok {
			if id, _, ok := strings.Cut(rest, "/"); ok && gayTorrentID.MatchString(id) {
				return id, true
			}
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
	if def == nil {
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
	case SchemaGayTorrent:
		if u.Path == "/details.php" && gayTorrentID.MatchString(u.Query().Get("id")) {
			return u.Query().Get("id"), true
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

// TorrentPageURL 拼种子在站点网页上的详情页地址（通知里给人点开用），写法与各驱动搜索、取详情时给的 TorrentItem.URL 相同：
// NexusPHP 按站点定义的详情路径（NexusRoutes.DetailURLPath：HDCiTY 是 /t-{id}，没写时是 /details.php?id={id}，这里不带 hit），
// HDDolby 是 /details.php?id={id}，IPTorrents 是 /t/{id}，TTG 是 /t/{id}/，猪猪与 M-Team 是网页地址上的 /detail/{id}。
// baseURL 是访问站点用的地址（首选地址或站点设置里的地址），空时用站点定义的第一个地址；定义里另有网页地址（WebURL）的
// 站点用网页地址（它们的 baseURL 是接口地址）。地址只取协议、主机与路径，不带用户名密码、参数与 #。
// 种子编号不是纯数字、地址不是 http(s)，或者拼不出可靠的详情页时返回 false：FireFly 视频区与音乐区的详情页不同，只凭编号
// 分不出；Rousi 的详情页用 UUID；Gazelle、Unit3D 与 ColaPT 的网页详情页没有核实。
func TorrentPageURL(def *SiteDefinition, baseURL, torrentID string) (string, bool) {
	torrentID = strings.TrimSpace(torrentID)
	if def == nil || !(numericID.MatchString(torrentID) || def.Schema == SchemaGayTorrent && gayTorrentID.MatchString(torrentID)) {
		return "", false
	}
	base := strings.TrimSpace(baseURL)
	if def.WebURL != "" {
		base = def.WebURL
	} else if base == "" && len(def.URLs) > 0 {
		base = def.URLs[0]
	}
	root, ok := pageRoot(base)
	if !ok {
		return "", false
	}
	switch def.Schema {
	case SchemaNexusPHP:
		path, params := def.NexusRoutes.DetailURLPath(torrentID)
		// hit=1 是站点列表上的链接带的「记一次点击」，给人点开的地址不替站点记
		params.Del("hit")
		if len(params) > 0 {
			return root + path + "?" + params.Encode(), true
		}
		return root + path, true
	case SchemaHDDolby:
		return root + "/details.php?id=" + torrentID, true
	case SchemaIPTorrents:
		return root + "/t/" + torrentID, true
	case SchemaTTG:
		return root + "/t/" + torrentID + "/", true
	case SchemaGayTorrent:
		return root + "/details.php?id=" + torrentID, true
	case SchemaPigGo:
		if def.WebURL != "" {
			return root + "/detail/" + torrentID, true
		}
	case SchemaMTorrent:
		// ColaPT 也是 mTorrent 架构，但用自己的驱动，网页上的详情页没有核实
		if def.WebURL != "" && def.CreateDriver == nil {
			return root + "/detail/" + torrentID, true
		}
	}
	return "", false
}

// pageRoot 是拼网页地址用的站点根：只留协议、主机与路径（去掉结尾的 /）；不是 http(s) 地址时返回 false。
func pageRoot(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/"), true
}

// torrentPageParams 是详情页地址里认得的查询参数：种子编号与 NexusPHP 的 hit。别的参数都可能是凭据
// （passkey、torrent_pass、rsskey、sign、token……），带了就不认。
var torrentPageParams = map[string]bool{"id": true, "tid": true, "torrentid": true, "torrent_id": true, "hit": true}

// IsTorrentPageLink 报告 raw 能不能当种子详情页地址给人看（TorrentPageURL 拼不出时看 RSS 条目的 guid 用）。只按地址的样子判断：
// 要是这个站点主机上的 http(s) 地址，不带用户名密码与 #，路径不是首页；不能是下载地址（ParseDownloadURL 认得出的、路径里
// 有一段含 download 或 rss、以 dl 开头，或者以 .torrent 结尾的都不算）；查询参数只能是种子编号一类（见 torrentPageParams）。
func IsTorrentPageLink(def *SiteDefinition, raw string) bool {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if def == nil || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.Fragment != "" {
		return false
	}
	if !belongsToSite(def, strings.ToLower(u.Hostname())) {
		return false
	}
	if _, ok := ParseDownloadURL(def, raw); ok {
		return false
	}
	path := strings.ToLower(strings.Trim(u.EscapedPath(), "/"))
	if path == "" || strings.HasSuffix(path, ".torrent") {
		return false
	}
	for _, seg := range strings.Split(path, "/") {
		if strings.Contains(seg, "download") || strings.Contains(seg, "rss") || strings.HasPrefix(seg, "dl") {
			return false
		}
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for k := range q {
		if !torrentPageParams[strings.ToLower(k)] {
			return false
		}
	}
	return true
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
