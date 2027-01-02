package v2

import (
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/models"
)

// AttendanceUsesUTC 只影响签到日，不改变站点页面时间和调度时间窗的解析。
func AttendanceUsesUTC(name string) bool {
	def, ok := GetDefinitionRegistry().Get(strings.ToLower(name))
	return ok && def.Attendance != nil && def.Attendance.UTCDay
}

// AttendanceDay 的 now 带有调度器的本地时区。
func AttendanceDay(name string, now time.Time) string {
	if AttendanceUsesUTC(name) {
		now = now.UTC()
	}
	return now.Format(time.DateOnly)
}

// CurrentAttendanceLogs 一次查出本地和 UTC 日期，再按各站签到日取当前记录。
func CurrentAttendanceLogs(repo *models.SiteAttendanceRepository, now time.Time) (map[string]models.SiteAttendanceLog, error) {
	local, utc := now.Format(time.DateOnly), now.UTC().Format(time.DateOnly)
	rows, err := repo.ListRange(min(local, utc), max(local, utc))
	if err != nil {
		return nil, err
	}
	current := make(map[string]models.SiteAttendanceLog, len(rows))
	for _, row := range rows {
		if row.Day == AttendanceDay(row.SiteName, now) {
			current[row.SiteName] = row
		}
	}
	return current, nil
}
