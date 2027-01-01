package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// apiBrushPathSpace 只读检测下载器内的保存目录。不会创建目录、清除预留或触发清理。
func (s *Server) apiBrushPathSpace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		DownloaderID uint   `json:"downloader_id"`
		SavePath     string `json:"save_path"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	info, status, err := s.brushPathSpace(r.Context(), in.DownloaderID, strings.TrimSpace(in.SavePath), true)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	writeJSON(w, info)
}

// 刷流预览和保存按同一规则校验，推送还会在锁内重新检查。
func (s *Server) brushPathSpace(ctx context.Context, id uint, path string, probe bool) (ptinternal.PathSpaceInfo, int, error) {
	var info ptinternal.PathSpaceInfo
	if id == 0 {
		return info, http.StatusBadRequest, errors.New("请选择下载器")
	}
	if utf8.RuneCountInString(path) > 500 || !downloader.ValidVolumePath(path) {
		return info, http.StatusBadRequest, errors.New("请填写下载器内已存在的绝对保存目录，最多 500 个字")
	}
	if global.GlobalDB == nil {
		return info, http.StatusServiceUnavailable, errors.New("数据库未初始化")
	}
	var target models.DownloaderSetting
	if err := global.GlobalDB.DB.WithContext(ctx).Select("id", "name", "enabled", "type").First(&target, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return info, http.StatusBadRequest, errors.New("选中的下载器已经不存在")
		}
		return info, http.StatusInternalServerError, errors.New("读取下载器设置失败")
	}
	if target.Type != string(downloader.DownloaderQBittorrent) {
		return info, http.StatusBadRequest, errors.New("按目录检查空间仅支持 qBittorrent 5.3 及以上版本")
	}
	if !probe {
		return info, 0, nil
	}
	if !target.Enabled {
		return info, http.StatusBadRequest, errors.New("选中的下载器未启用")
	}
	dm := s.getDownloaderManager()
	if dm == nil {
		return info, http.StatusServiceUnavailable, errors.New("下载器服务未启动")
	}
	dl, err := acquireDownloader(ctx, dm, target.Name)
	if err != nil {
		return info, http.StatusBadGateway, errors.New("无法连接选中的下载器，请检查下载器设置")
	}
	info, err = ptinternal.CheckBrushPathSpace(ctx, dl, target, path)
	if err != nil {
		return info, http.StatusBadGateway, err
	}
	return info, http.StatusOK, nil
}
