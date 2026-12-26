package meta

// ExplicitComplete 只认写明的合集（Complete、全 N 集、N 集全、多季范围）。
// Parse 也把只有季号的标题当作整季候选，但单集种子的目录名也常常只有季号。
func ExplicitComplete(title, subtitle string) bool {
	for _, text := range []string{title, subtitle} {
		if completeRe.MatchString(text) || seasonRangeRe.MatchString(text) || cnTotalRe.MatchString(text) || cnTotalAltRe.MatchString(text) {
			return true
		}
	}
	return false
}
