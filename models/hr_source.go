package models

// HRSource 分开保存入场时的整站规则与单种标记。HRMarked 为 nil 表示没有单种来源
// （包括升级前的记录），不能把旧的合并结果拆成两条事实。HasHR 是当时判定的结果。
type HRSource struct {
	HRSite   bool  `gorm:"not null;default:false" json:"hr_site"`
	HRMarked *bool `json:"hr_marked"`
}

func NewHRSource(site, marked bool) HRSource {
	return HRSource{HRSite: site, HRMarked: &marked}
}
