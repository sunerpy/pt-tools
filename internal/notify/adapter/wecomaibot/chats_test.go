package wecomaibot

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
)

// 会话名单经 app_meta 表存取：每个机器人一项，键里没有 Bot ID 明文，长度在 app_meta 的 64 字符以内。
func TestAppMetaStoreRoundTrip(t *testing.T) {
	isolate(t)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "meta.db")), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(&models.AppMeta{}))
	SetChatStore(NewAppMetaStore(db))

	now := time.Now().Truncate(time.Second)
	dirty, err := chats.remember(testBotID, "wrkGROUP", true, now)
	require.NoError(t, err)
	require.True(t, dirty)
	require.NoError(t, chats.save(testBotID))

	key := chatsKey(testBotID)
	assert.LessOrEqual(t, len(key), 64)
	assert.NotContains(t, key, testBotID)
	raw, err := models.ReadAppMeta(db, key)
	require.NoError(t, err)
	assert.Contains(t, raw, "wrkGROUP")

	// 换一个进程（内存里的名单清空）以后从库里读回来
	SetChatStore(NewAppMetaStore(db))
	e, ok, err := chats.lookup(testBotID, "wrkGROUP")
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, e.Group)
	_, ok, _ = chats.lookup("another-bot", "wrkGROUP")
	assert.False(t, ok, "按机器人分开")
}

// 库里的名单坏了：报错但不卡住，当作空名单。
func TestChatsCorruptStore(t *testing.T) {
	isolate(t)
	store := &memStore{m: map[string]string{chatsKey(testBotID): "{not json"}}
	SetChatStore(store)
	_, ok, err := chats.lookup(testBotID, "zhangsan")
	require.Error(t, err)
	assert.False(t, ok)
	_, ok, err = chats.lookup(testBotID, "zhangsan")
	require.NoError(t, err, "只报一次")
	assert.False(t, ok)
}

// 监督协程连长连接以前就读好名单：库里已有的会话，连上以后马上能推送。
func TestChatsPreloadedBeforeConnect(t *testing.T) {
	isolate(t)
	store := &memStore{}
	SetChatStore(store)
	_, err := chats.remember(testBotID, "zhangsan", false, time.Now())
	require.NoError(t, err)
	require.NoError(t, chats.save(testBotID))
	SetChatStore(&countingStore{memStore: store})
	f := newFakeWeCom(t, false)
	startChannel(t, f, 7, baseConfig(admins))
	cs := chats.store.(*countingStore)
	assert.EqualValues(t, 1, cs.loads.Load(), "连上以前读过一次")
}

type countingStore struct {
	*memStore
	loads atomic.Int32
}

func (s *countingStore) LoadChats(key string) (string, error) {
	s.loads.Add(1)
	return s.memStore.LoadChats(key)
}
