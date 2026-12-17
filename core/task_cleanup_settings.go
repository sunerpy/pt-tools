package core

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
)

// TaskCleanupSettings 是任务记录（任务列表与归档）自动清理的配置。
type TaskCleanupSettings struct {
	// RetentionDays 是保留天数：可以删的记录（没推送过的、种子已经不在任何启用的下载器里的）最后一次变动早于这么多天，
	// 自动清理就删掉它；0 是不自动清理。
	RetentionDays int `json:"retention_days"`
}

// ErrTaskCleanupDays 表示保留天数超出范围。
var ErrTaskCleanupDays = fmt.Errorf("保留天数在 0 到 %d 之间（0 表示不自动清理）", models.MaxTaskRecordRetentionDays)

// TaskCleanupSettings 读出任务记录清理的配置；全局设置行还不存在时返回默认的 30 天。
func (s *ConfigStore) TaskCleanupSettings() (TaskCleanupSettings, error) {
	out := TaskCleanupSettings{RetentionDays: models.DefaultTaskRecordRetentionDays}
	var gs models.SettingsGlobal
	err := s.db.DB.Select("task_record_retention_days").First(&gs).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("读取任务记录清理设置失败: %w", err)
	}
	out.RetentionDays = min(max(gs.TaskRecordRetentionDays, 0), models.MaxTaskRecordRetentionDays)
	return out, nil
}

// SaveTaskCleanupSettings 保存任务记录清理的配置，只写这一列。
//
// 不发布配置变更：自动清理每次运行时从库里读保留天数，没有要重新加载的东西；发布了反而会让 RSS 任务重新加载一遍。
func (s *ConfigStore) SaveTaskCleanupSettings(in TaskCleanupSettings) error {
	if in.RetentionDays < 0 || in.RetentionDays > models.MaxTaskRecordRetentionDays {
		return ErrTaskCleanupDays
	}
	var gs models.SettingsGlobal
	if err := s.db.DB.Select("id").First(&gs).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("全局设置尚未初始化，请先保存一次全局设置")
		}
		return fmt.Errorf("读取全局设置失败: %w", err)
	}
	if err := s.db.DB.Model(&models.SettingsGlobal{}).Where("id = ?", gs.ID).
		Update("task_record_retention_days", in.RetentionDays).Error; err != nil {
		return fmt.Errorf("保存任务记录清理设置失败: %w", err)
	}
	sLogger().Infof("[任务记录清理] 自动清理的保留天数改为 %d（0 是不自动清理）", in.RetentionDays)
	return nil
}
