package v2

// 网页搜索的站点分类筛选（SearchQuery.Filters）在各驱动里共用的取值：站点的筛选编号都是数字，
// 别的值一律不往站点发（接口层已经按分类配置校验过，这里是驱动自己的保险）。

// filterDigits 是这一项里全是数字的值，按原来的顺序放进新切片（不改调用方的切片）；没有时是 nil。
func filterDigits(vals []string) []string {
	var out []string
	for _, v := range vals {
		if isFilterNumber(v) {
			out = append(out, v)
		}
	}
	return out
}

// filterSingle 是单选筛选项的值：恰好一个、全是数字时才有。
func filterSingle(vals []string) (string, bool) {
	if len(vals) != 1 || !isFilterNumber(vals[0]) {
		return "", false
	}
	return vals[0], true
}

// isFilterNumber 判断是不是站点的筛选编号：1 到 9 位数字（转成 int 不会溢出）。
func isFilterNumber(s string) bool {
	if s == "" || len(s) > 9 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
