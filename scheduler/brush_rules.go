package scheduler

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 刷流的入场与删种判断都是纯函数：输入任务配置和一条搜索结果 / 一个下载器里的种子，输出判定和原因，便于表驱动测试。

// BrushDiscountLevels 是刷流入场可选的优惠类型（与 site/v2 的 DiscountLevel 取值一致）。
// NONE 是没有优惠的普通种（#941）：只有任务明确勾了它才收，空值仍是只收免费；8 种全勾就是不限。
var BrushDiscountLevels = []v2.DiscountLevel{
	v2.DiscountFree, v2.Discount2xFree, v2.DiscountPercent30, v2.DiscountPercent50,
	v2.DiscountPercent70, v2.Discount2xUp, v2.Discount2x50, v2.DiscountNone,
}

// 刷流任务的分区（BrushTask.Section），只对 M-Team：综合区、成人区、两个都读；空值等于综合区。
const (
	BrushSectionNormal = v2.MTeamSectionNormal
	BrushSectionAdult  = v2.MTeamSectionAdult
	BrushSectionAll    = "all"
)

// BrushSections 是分区的全部取值（含空值）。
var BrushSections = []string{"", BrushSectionNormal, BrushSectionAdult, BrushSectionAll}

// brushSections 是这一轮要读的分区：M-Team 按任务设置（两个都读时先综合区、后成人区），
// 别的站点只读一次、不带分区（库里留着旧值也一样，不会把同一张列表读两遍）。
func brushSections(task models.BrushTask, kind v2.SiteKind) []string {
	if kind != v2.SiteMTorrent {
		return []string{""}
	}
	switch task.Section {
	case BrushSectionAdult:
		return []string{BrushSectionAdult}
	case BrushSectionAll:
		return []string{BrushSectionNormal, BrushSectionAdult}
	default:
		return []string{BrushSectionNormal}
	}
}

// brushSectionLabel 是分区的中文名；别的站点（空值）为空。
func brushSectionLabel(section string) string {
	switch section {
	case BrushSectionNormal:
		return "综合区"
	case BrushSectionAdult:
		return "成人区"
	}
	return ""
}

// brushAllowedDiscounts 解析任务的 Discounts；为空时只收免费（FREE、2XFREE）。
func brushAllowedDiscounts(task models.BrushTask) map[v2.DiscountLevel]bool {
	out := map[v2.DiscountLevel]bool{}
	for raw := range strings.SplitSeq(task.Discounts, ",") {
		if lv := v2.DiscountLevel(strings.ToUpper(strings.TrimSpace(raw))); lv != "" {
			out[lv] = true
		}
	}
	if len(out) == 0 {
		for _, lv := range v2.FreeDiscountLevels {
			out[lv] = true
		}
	}
	return out
}

// brushListFreeOnly 报告这一轮让站点只列免费种（NexusPHP 的 spstate=2、Unit3D 的 freeleech、Gazelle 的 freetorrent）：
// 允许的优惠恰好只有「免费」时为真。勾了别的类型（默认就勾着 2X 免费）时读不带筛选的列表，交给 admitBrushItem 在本地挑：
// 站点的免费筛选只列「免费」，2X 免费、50% 这些读不到。M-Team 等不看这个标记、本来就在本地挑的站点不受影响。
// 站点定义写了按优惠类型筛选的站点（HDSky）不走这里，见 brushListPlan。
func brushListFreeOnly(task models.BrushTask) bool {
	allowed := brushAllowedDiscounts(task)
	return len(allowed) == 1 && allowed[v2.DiscountFree]
}

// brushList 是这一轮要读的一张种子列表。
type brushList struct {
	// name 是运行记录里的名字：「免费列表」「2x 免费列表」（按优惠类型读的）、「免费种子列表」「全部种子列表」；M-Team 是分区名
	name  string
	query v2.SearchQuery
	// local 表示列表不按优惠筛选、在本地按优惠类型挑（运行记录里注明）
	local bool
	// pageable 表示候选不够时可以补读第 2 页（站点定义核实过能翻页）
	pageable bool
}

// brushDiscountListNames 是按优惠类型读的列表在运行记录里的名字。
var brushDiscountListNames = map[v2.DiscountLevel]string{
	v2.DiscountFree: "免费列表", v2.Discount2xFree: "2x 免费列表", v2.DiscountPercent30: "30% 列表",
	v2.DiscountPercent50: "50% 列表", v2.DiscountPercent70: "70% 列表", v2.Discount2xUp: "2x 上传列表", v2.Discount2x50: "2x 50% 列表",
}

// brushListPlan 是这一轮要读的列表，按读的顺序：
//   - M-Team 按任务的分区读（见 brushSections），不补页；
//   - 站点定义（BrushList.DiscountFilters）给全了任务允许的每一种优惠时，每种读一张，按 BrushDiscountLevels 的顺序
//     （免费在前、2X 免费在后）；
//   - 否则读一张：只允许「免费」时读免费种子列表，不然读全部种子列表、在本地挑。
//
// 站点定义写了 BrushList.Paging（核实过能翻页）的，这些列表在候选不够时可以补读第 2 页。
func brushListPlan(task models.BrushTask, kind v2.SiteKind, spec *v2.BrushListConfig) []brushList {
	if kind == v2.SiteMTorrent {
		sections := brushSections(task, kind)
		lists := make([]brushList, 0, len(sections))
		for _, section := range sections {
			lists = append(lists, brushList{
				name: brushSectionLabel(section), query: v2.SearchQuery{FreeOnly: brushListFreeOnly(task), Section: section},
			})
		}
		return lists
	}
	pageable := spec != nil && spec.Paging
	allowed := brushAllowedDiscounts(task)
	var lists []brushList
	for _, lv := range BrushDiscountLevels {
		if !allowed[lv] {
			continue
		}
		if _, ok := spec.DiscountFilter(lv); !ok {
			lists = nil
			break
		}
		lists = append(lists, brushList{name: brushDiscountListNames[lv], query: v2.SearchQuery{BrushDiscount: lv}, pageable: pageable})
	}
	// 允许的优惠里有不在 BrushDiscountLevels 里的（库里的旧值）时也读全部列表：那一种没有筛选值
	if len(lists) > 0 && len(lists) == len(allowed) {
		return lists
	}
	if brushListFreeOnly(task) {
		return []brushList{{name: "免费种子列表", query: v2.SearchQuery{FreeOnly: true}, pageable: pageable}}
	}
	return []brushList{{name: "全部种子列表", local: true, pageable: pageable}}
}

// brushPlanPages 报告计划里有没有能补页的列表。
func brushPlanPages(plan []brushList) bool {
	for _, l := range plan {
		if l.pageable {
			return true
		}
	}
	return false
}

// brushPicker 按任务的入场条件从列表里挑候选（见 admitBrushItem）。补页时先用它数候选够不够，加种锁里再用它定候选。
type brushPicker struct {
	task *models.BrushTask
	def  *v2.SiteDefinition
	// siteHR 是站点定义的整站 H&R；hrSettingH、hrRatio 是站点设置里填的 H&R 做种要求（#727）与上传量达标（#542）
	siteHR     bool
	hrSettingH int
	hrRatio    float64
	// byHash 是任务当前下载器里的种子（键是小写的 info hash）
	byHash map[string]downloader.Torrent
	// skipSame 报告这个种子最近查到过别处已有这份数据（推送前辅种只查不辅种，#933）：不再挑它；为空时不看
	skipSame func(id string) bool
	// skipPlaced 报告这个种子最近被放置闸门拒绝过（已在别的下载器里受免费结束监控）：不再挑它；为空时不看
	skipPlaced func(id string) bool
}

// brushPicked 是从列表里挑的结果。
type brushPicked struct {
	candidates []v2.TorrentItem
	// rejected 是不符合条件的原因与个数；rejectSteps 是逐个列出的（最多 brushRunMaxRejects 个）
	rejected    map[string]int
	rejectSteps []string
	// seenCount 是以前加过的，inDLCount 是下载器里已有的，sameDataCount 是最近查到别处已有这份数据的，
	// placedCount 是最近被放置闸门拒绝的，rejectCount 是不符合条件的
	seenCount, inDLCount, sameDataCount, placedCount, rejectCount int
}

// pick 挑出 items 里的候选：去掉 seen 里的（任何刷流任务在这个站点加过的）、下载器里已有的、不符合入场条件的。
func (p brushPicker) pick(items []v2.TorrentItem, seen map[string]bool, now time.Time) brushPicked {
	out := brushPicked{candidates: make([]v2.TorrentItem, 0, len(items)), rejected: map[string]int{}}
	for _, it := range items {
		if seen[it.ID] {
			out.seenCount++
			continue
		}
		if it.InfoHash != "" {
			if _, inDL := p.byHash[strings.ToLower(it.InfoHash)]; inDL {
				out.inDLCount++
				continue
			}
		}
		if p.skipSame != nil && p.skipSame(it.ID) {
			out.sameDataCount++
			continue
		}
		if p.skipPlaced != nil && p.skipPlaced(it.ID) {
			out.placedCount++
			continue
		}
		hr := brushHR{UploadRatio: p.hrRatio}
		if it.HasHR || p.siteHR {
			hr.SeedTimeH = v2.ResolveHRSeedTimeH(p.def, it.SizeBytes, p.hrSettingH)
		}
		ok, why := admitBrushItem(*p.task, it, p.siteHR, hr, now)
		if ok {
			out.candidates = append(out.candidates, it)
			continue
		}
		out.rejected[why]++
		out.rejectCount++
		if len(out.rejectSteps) < brushRunMaxRejects {
			out.rejectSteps = append(out.rejectSteps, it.Title+"："+why)
		}
	}
	return out
}

// brushRequiresFree 报告任务只收免费优惠（允许的优惠全是免费级别）：推送要求免费。
func brushRequiresFree(task models.BrushTask) bool {
	for lv := range brushAllowedDiscounts(task) {
		if !v2.IsFreeTorrent(lv) {
			return false
		}
	}
	return true
}

// brushSnapshot 是列表结果的资格快照：取得时间用驱动给的，没有时用这一轮读列表的时间。
func brushSnapshot(it v2.TorrentItem, searchAt time.Time) *v2.PromotionSnapshot {
	verified := it.FetchedAt
	if verified.IsZero() {
		verified = searchAt
	}
	s := it.Promotion(verified)
	return &s
}

// splitKeywords 按换行与逗号拆关键词，去空、转小写。
func splitKeywords(s string) []string {
	var out []string
	for _, line := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == ',' || r == '，' }) {
		if kw := strings.ToLower(strings.TrimSpace(line)); kw != "" {
			out = append(out, kw)
		}
	}
	return out
}

const gib = 1024 * 1024 * 1024

// brushHR 是一个种子的 H&R 要求：SeedTimeH 是做种要求（小时，站点定义按体积算出或站点设置里填的，0 是未知），
// UploadRatio 是站点设置里填的「H&R 上传量达标」（#542，下完以后上传量达到体积的这么多倍也算达标，0 是不用）。
type brushHR struct {
	SeedTimeH   int
	UploadRatio float64
}

// brushPromoEnd 是种子优惠的结束时间。普通种（无优惠、驱动没写优惠）没有优惠，带着的结束时间不算数：
// 有的驱动（如 Rousi）对映射成无优惠的促销也给结束时间，按它判断会拒收普通种、在下到一半时按免费到期删掉（#941）。
func brushPromoEnd(item v2.TorrentItem) time.Time {
	if item.DiscountLevel == "" || item.DiscountLevel == v2.DiscountNone {
		return time.Time{}
	}
	return item.DiscountEndTime
}

// admitBrushItem 判断一条搜索结果能不能进入刷流。siteHR 是站点定义的整站 H&R（与 RSS 路径同一规则：
// hasHR = item.HasHR || def.HREnabled）。M-Team 的搜索忽略 FreeOnly、结果里会混入非免费种，所以优惠类型一律在这里判。
//
// hr 是这个种子的 H&R 要求；有 H&R 时要算得出什么时候能删：做种要求已知，或填了上传量要求、体积也已知，否则拒收。
func admitBrushItem(task models.BrushTask, item v2.TorrentItem, siteHR bool, hr brushHR, now time.Time) (bool, string) {
	if item.ID == "" {
		return false, "没有种子 ID"
	}
	allowed := brushAllowedDiscounts(task)
	level := item.DiscountLevel
	if level == "" {
		level = v2.DiscountNone // 驱动没写优惠的种子按普通种算
	}
	if !allowed[level] {
		return false, brushRejectDiscount(level)
	}
	if end := brushPromoEnd(item); !end.IsZero() {
		if !end.After(now) {
			return false, "优惠已到期"
		}
		if task.MinFreeRemainMin > 0 && end.Sub(now) < time.Duration(task.MinFreeRemainMin)*time.Minute {
			return false, fmt.Sprintf("优惠剩余不足 %d 分钟", task.MinFreeRemainMin)
		}
	}
	if brushRequiresFree(task) {
		// 只收免费：结束时间未知（缺失或解析不了）不能当长期免费
		switch item.Promotion(now).Validity {
		case v2.FreeUnknown:
			return false, "免费结束时间未知"
		case v2.FreeNotFree:
			return false, "不是免费"
		}
	}
	if task.MinSizeGB > 0 || task.MaxSizeGB > 0 {
		if item.SizeBytes <= 0 {
			return false, "体积未知"
		}
		sizeGB := float64(item.SizeBytes) / gib
		if task.MinSizeGB > 0 && sizeGB < task.MinSizeGB {
			return false, fmt.Sprintf("体积 %.2f GB 小于 %.2f GB", sizeGB, task.MinSizeGB)
		}
		if task.MaxSizeGB > 0 && sizeGB > task.MaxSizeGB {
			return false, fmt.Sprintf("体积 %.2f GB 大于 %.2f GB", sizeGB, task.MaxSizeGB)
		}
	}
	if task.MaxSeeders > 0 && item.Seeders > task.MaxSeeders {
		return false, fmt.Sprintf("做种 %d 人多于 %d", item.Seeders, task.MaxSeeders)
	}
	if task.MinLeechers > 0 && item.Leechers < task.MinLeechers {
		return false, fmt.Sprintf("下载 %d 人少于 %d", item.Leechers, task.MinLeechers)
	}
	if task.MaxPublishAgeMin > 0 {
		if item.UploadedAt <= 0 {
			return false, "发布时间未知"
		}
		if age := now.Sub(time.Unix(item.UploadedAt, 0)); age > time.Duration(task.MaxPublishAgeMin)*time.Minute {
			return false, fmt.Sprintf("发布已 %d 分钟，超过 %d 分钟", int(age.Minutes()), task.MaxPublishAgeMin)
		}
	}
	if task.ExcludeHR && (item.HasHR || siteHR) {
		return false, "有 H&R"
	}
	if (item.HasHR || siteHR) && hr.SeedTimeH <= 0 {
		// 不排除 H&R 时也只收算得出什么时候能删的：做种要求未知时只能按上传量判断，那就要填了上传量要求、体积也已知
		switch {
		case hr.UploadRatio <= 0:
			return false, brushRejectHRUnknown
		case item.SizeBytes <= 0:
			return false, brushRejectHRNoSize
		}
	}
	text := strings.ToLower(item.Title + " " + item.Subtitle)
	if inc := splitKeywords(task.IncludeKeywords); len(inc) > 0 {
		hit := false
		for _, kw := range inc {
			if strings.Contains(text, kw) {
				hit = true
				break
			}
		}
		if !hit {
			return false, "标题不含任何包含词"
		}
	}
	for _, kw := range splitKeywords(task.ExcludeKeywords) {
		if strings.Contains(text, kw) {
			return false, fmt.Sprintf("标题含排除词 %s", kw)
		}
	}
	return true, ""
}

// sortBrushCandidates 把候选按下载人数多、做种人数少、发布新排在前面：抢在人多的时候进场，上传空间最大。
func sortBrushCandidates(items []v2.TorrentItem) {
	sort.SliceStable(items, func(a, b int) bool {
		x, y := items[a], items[b]
		if x.Leechers != y.Leechers {
			return x.Leechers > y.Leechers
		}
		if x.Seeders != y.Seeders {
			return x.Seeders < y.Seeders
		}
		return x.UploadedAt > y.UploadedAt
	})
}

// brushRemoval 判断一个刷流种子这一轮要不要删，返回原因。samples 是 SamplesSince(now - 窗口) 的结果
// （第一条是窗口起点之前最近的一条），只在低速规则里用到。offHoursRemove 为真时（不加种的时段、任务选了删除）
// 没下完的种子也删。
//
// H&R 保护与自动清理（cleanup_monitor 的 hrInfo）同一判断：有 H&R 且要求的做种时长还没满时一律不删，
// 包括免费到期还没下完的情况 —— 删掉未完成的 H&R 种子同样会被站点记一次 H&R。hrRatio 是站点设置里现在填的
// 「H&R 上传量达标」（#542，0 是不用）：下完、上传量达到体积的这么多倍也算做满（体积用记录的，没有时用下载器给的）。
func brushRemoval(task models.BrushTask, bt models.BrushTorrent, t downloader.Torrent, samples []models.BrushTorrentSample, hrRatio float64, offHoursRemove bool, now time.Time) (bool, string) {
	if brushHRPending(bt, t, hrRatio) {
		return false, ""
	}
	completed := brushCompleted(t)
	if task.RemoveFreeExpiredIncomplete && !completed && bt.FreeEndAt != nil {
		// 下一轮检查之前就会到期的，这一轮就删：等到下一轮，到期之后那段已经按非免费计了下载
		interval := time.Duration(max(task.IntervalMin, 1)) * time.Minute
		if !now.Before(bt.FreeEndAt.Add(-interval)) {
			return true, "免费即将到期，尚未下完"
		}
	}
	// 不加种的时段里没下完的种子：任务选了删除时删（H&R 保护在上面，保留与保护标签在调用方先判）。
	// 校验、出错的种子进度不可信（qBittorrent 校验时报的是校验进度，重启后校验续传数据时接近 0）：不按没下完删
	if offHoursRemove && t.Progress < 1 && t.State != downloader.TorrentChecking && t.State != downloader.TorrentError {
		return true, "不加种的时段，删除没下完的种子"
	}
	if task.RemoveSeedTimeH > 0 && completed && float64(t.SeedingTime) >= task.RemoveSeedTimeH*3600 {
		return true, fmt.Sprintf("做种 %.1f 小时，达到 %.1f 小时", float64(t.SeedingTime)/3600, task.RemoveSeedTimeH)
	}
	if task.RemoveRatio > 0 && t.Ratio >= task.RemoveRatio {
		return true, fmt.Sprintf("分享率 %.2f，达到 %.2f", t.Ratio, task.RemoveRatio)
	}
	maxGap := brushSampleMaxGap(task)
	if task.RemoveLowSpeedKBs > 0 && completed && task.RemoveLowSpeedWindowMin > 0 {
		window := time.Duration(task.RemoveLowSpeedWindowMin) * time.Minute
		// 整个窗口都在做种才判：刚下完的种子不算（采样要连续、种子一直在传、计数没退回，见 brushWindowUpload）
		if t.SeedingTime >= int64(window.Seconds()) {
			if speed, ok := brushWindowUpload(samples, t, now, window, maxGap); ok && speed < task.RemoveLowSpeedKBs {
				return true, fmt.Sprintf("最近 %d 分钟平均上传 %s KB/s，低于 %.1f KB/s", task.RemoveLowSpeedWindowMin, brushSpeedText(speed), task.RemoveLowSpeedKBs)
			}
		}
	}
	// 刷流暂停着的（#932 P3）不按「没有活动」判：没活动是因为刷流把它停了
	if task.RemoveInactiveH > 0 && bt.PausedAt == nil {
		if last, ok := brushLastActivity(bt, t); ok {
			idle := now.Sub(last)
			if idle >= time.Duration(task.RemoveInactiveH*float64(time.Hour)) {
				return true, fmt.Sprintf("已 %.1f 小时没有上传或下载", idle.Hours())
			}
		}
	}
	for i, rule := range task.LowYieldRules {
		if ok, why := brushLowYield(rule, i, bt, t, samples, now, maxGap); ok {
			return true, why
		}
	}
	return false, ""
}

// brushHRPending 报告 H&R 种子的要求还没做满（不能删）：要求时长未知（<= 0）时按未满处理（fail-closed），只有上传量能放行；
// 入场时已经拒收两样都判断不了的种子，这里兜底。hrRatio 见 brushRemoval。
func brushHRPending(bt models.BrushTorrent, t downloader.Torrent, hrRatio float64) bool {
	if !bt.HasHR {
		return false
	}
	size := bt.SizeBytes
	if size <= 0 {
		size = t.TotalSize
	}
	seeded := bt.HRSeedTimeH > 0 && t.SeedingTime >= int64(bt.HRSeedTimeH)*3600
	return !seeded && !hrUploadMet(hrRatio, size, t.TotalUploaded, t.Progress)
}

// brushSampleMaxGap 是窗口里相邻两次采样最多隔多久：每轮采一次，隔一个检查间隔，再加一轮最长的运行时间和一分钟的
// 检查节拍，并放过一轮没跑上的。隔得更久说明那段时间没采到（下载器连不上、任务关过、pt-tools 停过），这段时间上传了
// 多少不知道，按整段算平均会偏低。
func brushSampleMaxGap(task models.BrushTask) time.Duration {
	interval := time.Duration(max(task.IntervalMin, 1)) * time.Minute
	return 2*interval + brushRunTimeout + brushTick
}

// brushWindowUpload 是最近 window 的平均上传速度（KB/s）：从窗口起点那条采样（窗口开始时或之前最近的一条）到现在
// （下载器这一刻的累计上传）。samples 按时间升序（见 BrushRepository.SamplesSince），可以比这个窗口长：几条规则的
// 窗口不一样时一起读、各取各的起点。下面几种情况平均值不可信，不算（ok 为假），等攒满新的一个窗口：
//   - 采样还没覆盖整个窗口（刚开始采样的种子）；
//   - 从起点到现在，相邻两次采样（最后一次到现在）隔得超过 maxGap：中间有一段没采到；
//   - 有一次采样时种子不在下载或做种（排队、暂停、校验时上传不涨），或者不知道（升级前的采样）；
//   - 累计上传在哪一段变小了：下载器重启或种子重新加入后计数会退回去，退掉的那段会被当成没上传。
func brushWindowUpload(samples []models.BrushTorrentSample, t downloader.Torrent, now time.Time, window, maxGap time.Duration) (float64, bool) {
	from := now.Add(-window)
	first := -1
	for i, s := range samples {
		if s.At.After(from) {
			break
		}
		first = i
	}
	if first < 0 {
		return 0, false
	}
	start, prev := samples[first], samples[first]
	for _, s := range samples[first:] {
		if s.At.After(now) {
			break
		}
		if s.Active == nil || !*s.Active || s.At.Sub(prev.At) > maxGap || s.Uploaded < prev.Uploaded {
			return 0, false
		}
		prev = s
	}
	if now.Sub(prev.At) > maxGap || t.TotalUploaded < prev.Uploaded {
		return 0, false
	}
	elapsed := now.Sub(start.At).Seconds()
	if elapsed <= 0 {
		return 0, false
	}
	return float64(t.TotalUploaded-start.Uploaded) / elapsed / 1024, true
}

// brushSpeedText 是写进删除原因的速度：往下取到一位小数，免得 0.96 写成「1.0 KB/s，低于 1 KB/s」。
func brushSpeedText(kbs float64) string {
	return strconv.FormatFloat(math.Floor(max(kbs, 0)*10)/10, 'f', 1, 64)
}

// brushWindowSeeds 是最近 window 里采样到的做种人数的最大值；窗口里一次都没读到时 ok 为假。
func brushWindowSeeds(samples []models.BrushTorrentSample, now time.Time, window time.Duration) (int, bool) {
	from := now.Add(-window)
	best, ok := 0, false
	for _, s := range samples {
		if s.Seeds == nil || s.At.Before(from) || s.At.After(now) {
			continue
		}
		if !ok || *s.Seeds > best {
			best, ok = *s.Seeds, true
		}
	}
	return best, ok
}

// brushLowYield 判断一个种子是否满足第 i 组低收益规则（#934），满足时给出写进运行记录的原因（组名与实际数字）。
// 只判正在下载或做种的种子：暂停、停止、排队、校验、出错的不判。窗口平均要有前提：已下完的种子做种满一个窗口；
// 下载中的种子做种时长还是 0，改看加入下载器满一个窗口。做种人数取窗口里的最大值，一次都没读到时不算满足。
// H&R 保护在 brushRemoval 前面，这里不再判。
func brushLowYield(rule models.BrushLowYieldRule, i int, bt models.BrushTorrent, t downloader.Torrent, samples []models.BrushTorrentSample, now time.Time, maxGap time.Duration) (bool, string) {
	if rule.WindowMin <= 0 || rule.MaxUploadKBs <= 0 {
		return false, "" // 保存时已经拒绝；库里的旧值不对时不删
	}
	switch t.State {
	case downloader.TorrentDownloading, downloader.TorrentSeeding:
	default:
		return false, ""
	}
	completed := brushCompleted(t)
	switch rule.Progress {
	case models.BrushProgressDownloading:
		if completed {
			return false, ""
		}
	case models.BrushProgressCompleted:
		if !completed {
			return false, ""
		}
	case models.BrushProgressAny:
	default:
		return false, "" // 保存时只认这三种；库里的值不认识时不删
	}
	size := bt.SizeBytes
	if size <= 0 {
		size = t.TotalSize
	}
	sized := rule.MinSizeGB > 0 || rule.MaxSizeGB > 0
	if sized && size <= 0 {
		return false, "" // 体积未知时不按体积判
	}
	if rule.MinSizeGB > 0 && float64(size) < rule.MinSizeGB*gib {
		return false, ""
	}
	if rule.MaxSizeGB > 0 && float64(size) > rule.MaxSizeGB*gib {
		return false, ""
	}
	window := time.Duration(rule.WindowMin) * time.Minute
	if completed {
		if t.SeedingTime < int64(window.Seconds()) {
			return false, ""
		}
	} else if now.Sub(bt.AddedAt) < window {
		return false, ""
	}
	speed, ok := brushWindowUpload(samples, t, now, window, maxGap)
	if !ok || speed >= rule.MaxUploadKBs {
		return false, ""
	}
	name := rule.Name
	if name == "" {
		name = fmt.Sprintf("第 %d 组", i+1)
	}
	why := fmt.Sprintf("低收益「%s」：最近 %d 分钟平均上传 %s KB/s，低于 %g KB/s", name, rule.WindowMin, brushSpeedText(speed), rule.MaxUploadKBs)
	if rule.MinSeeds > 0 {
		seeds, ok := brushWindowSeeds(samples, now, window)
		if !ok || seeds < rule.MinSeeds {
			return false, ""
		}
		why += fmt.Sprintf("；做种人数最多 %d，不少于 %d", seeds, rule.MinSeeds)
	}
	if sized {
		why += fmt.Sprintf("；体积 %.1f GB", float64(size)/gib)
	}
	return true, why
}

// brushSampleWindow 是删种规则要用的最长采样窗口（平均上传低速与各组低收益规则里最长的）；都不用时为 0，这一轮不读采样。
func brushSampleWindow(task models.BrushTask) time.Duration {
	var minutes int
	if task.RemoveLowSpeedKBs > 0 && task.RemoveLowSpeedWindowMin > 0 {
		minutes = task.RemoveLowSpeedWindowMin
	}
	for _, r := range task.LowYieldRules {
		minutes = max(minutes, r.WindowMin)
	}
	window := time.Duration(minutes) * time.Minute
	if task.SmartReplace {
		window = max(window, brushSmartWindow)
	}
	return window
}

// brushNeedsSeeds 报告有没有低收益规则组按做种人数判断：有时每轮采样顺带读做种人数，没有时不读（Transmission 要读 tracker）。
func brushNeedsSeeds(task models.BrushTask) bool {
	return slices.ContainsFunc(task.LowYieldRules, func(r models.BrushLowYieldRule) bool { return r.MinSeeds > 0 })
}

// brushSwarmSeeds 是种子群现在的做种人数：qBittorrent 的列表里有种子群的（SwarmSeeds，tracker 报的）和连上的（NumSeeds），
// 取大的；Transmission 的 NumSeeds 不是做种人数，读 tracker（见 swarmReader）。读不到时 ok 为假。
func brushSwarmSeeds(r *swarmReader, t downloader.Torrent) (int, bool) {
	if r.dl.GetType() == downloader.DownloaderQBittorrent {
		n := max(t.SwarmSeeds, t.NumSeeds)
		return n, n >= 0
	}
	sc, err := r.counts(t)
	if err != nil {
		return 0, false
	}
	return sc.seeds, true
}

// brushLastActivity 是种子最后一次上传或下载数据的时间：先看下载器记的（qB 的 last_activity、Transmission 的 activityDate，
// 与自动删种的「不活跃」同一个来源），下载器没给时用刷流自己采样记下的（累计上传或下载量涨了的那次采样）。都不知道时 ok 为假。
// 刷流恢复过的（#932 P3）从恢复的时刻重新起算：停了一夜的种子不会一恢复就被当成不活跃删掉。
func brushLastActivity(bt models.BrushTorrent, t downloader.Torrent) (time.Time, bool) {
	var last time.Time
	switch {
	case t.LastActivity > 0:
		last = time.Unix(t.LastActivity, 0)
	case bt.LastActivityAt != nil:
		last = *bt.LastActivityAt
	default:
		return time.Time{}, false
	}
	if bt.ResumedAt != nil && bt.ResumedAt.After(last) {
		last = *bt.ResumedAt
	}
	return last, true
}

// brushCompleted 报告种子是否已经下完：进度 100%，并且不在校验、出错这类进度还不可信的状态里
// （qBittorrent 的 checkingResumeData、missingFiles 也可能报 100%）。暂停的已完成种子算完成。
func brushCompleted(t downloader.Torrent) bool {
	if t.Progress < 1 {
		return false
	}
	switch t.State {
	case downloader.TorrentChecking, downloader.TorrentError:
		return false
	}
	return true
}

// hasTag 报告种子的标签（qB tags / TR labels，逗号分隔）里是否有 tag（大小写不敏感）。
func hasTag(t downloader.Torrent, tag string) bool {
	for raw := range strings.SplitSeq(t.Tags+","+t.Label, ",") {
		if strings.EqualFold(strings.TrimSpace(raw), tag) {
			return true
		}
	}
	return false
}
