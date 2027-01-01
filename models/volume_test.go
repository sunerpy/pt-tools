package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVolumeGroupAt(t *testing.T) {
	dirs := []DownloaderDirectory{{Path: "/data", VolumeGroup: "A"}, {Path: "/data/cache/", VolumeGroup: "B"}, {Path: "D:/Media", VolumeGroup: "C"}, {Path: "/uncertain", VolumeGroup: "A"}, {Path: "/uncertain/", VolumeGroup: "C"}}
	for p, g := range map[string]string{"/data": "A", "/data/cache/show": "B", "/data/cache2": "A", "/database": "", "/Data/cache": "", "d:\\MEDIA\\tv": "C", "/uncertain/temp": ""} {
		assert.Equal(t, g, VolumeGroupAt(dirs, p), p)
	}
}
