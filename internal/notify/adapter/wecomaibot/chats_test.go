package wecomaibot

import (
	"errors"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

// 会话名单经 app_meta 表存取：每个机器人一项，键里没有 Bot ID 明文，长度在 app_meta 的 64 字符以内。
func TestAppMetaStoreRoundTrip(t *testing.T) {
	isolate(t)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "meta.db")), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, derr := db.DB(); derr == nil {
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

// failingStore 在 fail 为 true 时读写都报错（数据库一时锁住、磁盘出错）。
type failingStore struct {
	*memStore
	fail atomic.Bool
}

func (s *failingStore) LoadChats(key string) (string, error) {
	if s.fail.Load() {
		return "", errors.New("database is locked")
	}
	return s.memStore.LoadChats(key)
}

// 读库失败时不能当成空名单：以前会把它记成读过，下一次写库只写进新来的会话，库里原有的全被冲掉。
// 现在读不出来时不写库、下次再读；读出来以后和内存里新记下的合在一起，推送照常认得内存里的会话。
func TestChatsLoadErrorDoesNotOverwrite(t *testing.T) {
	isolate(t)
	retry := chatsLoadRetry
	chatsLoadRetry = 0
	t.Cleanup(func() { chatsLoadRetry = retry })
	mem := &memStore{}
	SetChatStore(mem)
	now := time.Now().Truncate(time.Second)
	_, err := chats.remember(testBotID, "zhangsan", false, now)
	require.NoError(t, err)
	require.NoError(t, chats.save(testBotID))

	store := &failingStore{memStore: mem}
	store.fail.Store(true)
	SetChatStore(store) // 换一个进程：内存里的名单清空，读库失败
	_, err = chats.remember(testBotID, "lisi", false, now.Add(time.Minute))
	require.Error(t, err)
	require.Error(t, chats.save(testBotID), "名单没读出来，不写库")
	raw, _ := mem.LoadChats(chatsKey(testBotID))
	assert.Contains(t, raw, "zhangsan", "库里原有的会话还在")
	_, err = pushTarget(&Config{BotID: testBotID}, notify.Notification{Targets: map[string]string{"chat_id": "lisi"}})
	require.NoError(t, err, "内存里记下的会话照样能推送")

	store.fail.Store(false)
	_, ok, err := chats.lookup(testBotID, "zhangsan")
	require.NoError(t, err)
	assert.True(t, ok, "库恢复以后读回原有的会话")
	_, ok, _ = chats.lookup(testBotID, "lisi")
	assert.True(t, ok, "内存里新记下的还在")
	require.NoError(t, chats.save(testBotID))
	raw, _ = mem.LoadChats(chatsKey(testBotID))
	assert.Contains(t, raw, "zhangsan")
	assert.Contains(t, raw, "lisi")
}

// 读库一直失败时，过 chatsLoadRetry 才再读一次：消息回调在读协程里记会话，不能每条消息都等一次数据库。
func TestChatsLoadErrorRetriesAtMostOncePerInterval(t *testing.T) {
	isolate(t)
	store := &failingStore{memStore: &memStore{}}
	store.fail.Store(true)
	cs := &countingStore{memStore: store.memStore}
	SetChatStore(&countingFailing{countingStore: cs, failing: store})
	for i := 0; i < 5; i++ {
		_, err := chats.remember(testBotID, "u"+strconv.Itoa(i), false, time.Now())
		require.Error(t, err)
	}
	assert.EqualValues(t, 1, cs.loads.Load(), "一分钟里只读一次")
}

// countingFailing 记读库次数，按 failing 的开关决定报不报错。
type countingFailing struct {
	*countingStore
	failing *failingStore
}

func (s *countingFailing) LoadChats(key string) (string, error) {
	s.loads.Add(1)
	return s.failing.LoadChats(key)
}

// flakyStore 按开关让读库、写库失败。
type flakyStore struct {
	*memStore
	failLoad, failSave atomic.Bool
}

func (s *flakyStore) LoadChats(key string) (string, error) {
	if s.failLoad.Load() {
		return "", errors.New("database is locked")
	}
	return s.memStore.LoadChats(key)
}

func (s *flakyStore) SaveChats(key, value string) error {
	if s.failSave.Load() {
		return errors.New("database is locked")
	}
	return s.memStore.SaveChats(key, value)
}

// 写库失败以后名单还是「要写」：同一个会话 6 小时里再发消息也要再写一次，不然进程重启以后这个会话就推送不了。
// 读库失败时只记在内存里的会话，同样要在库恢复以后的下一条消息写进去。
func TestChatsDirtyUntilSaved(t *testing.T) {
	isolate(t)
	retry := chatsLoadRetry
	chatsLoadRetry = 0
	t.Cleanup(func() { chatsLoadRetry = retry })
	store := &flakyStore{memStore: &memStore{}}
	SetChatStore(store)
	now := time.Now().Truncate(time.Second)

	store.failSave.Store(true)
	dirty, err := chats.remember(testBotID, "zhangsan", false, now)
	require.NoError(t, err)
	require.True(t, dirty)
	require.Error(t, chats.save(testBotID))
	store.failSave.Store(false)
	dirty, err = chats.remember(testBotID, "zhangsan", false, now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, dirty, "上次没写进去，还要写")
	require.NoError(t, chats.save(testBotID))
	raw, _ := store.memStore.LoadChats(chatsKey(testBotID))
	assert.Contains(t, raw, "zhangsan")
	dirty, err = chats.remember(testBotID, "zhangsan", false, now.Add(2*time.Minute))
	require.NoError(t, err)
	assert.False(t, dirty, "写进去以后不再每条消息都写")

	store.failLoad.Store(true)
	SetChatStore(store) // 换一个进程：内存里的名单清空，读库失败
	_, err = chats.remember(testBotID, "lisi", false, now)
	require.Error(t, err)
	store.failLoad.Store(false)
	dirty, err = chats.remember(testBotID, "lisi", false, now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, dirty, "库恢复以后把内存里记下的会话写进去")
	require.NoError(t, chats.save(testBotID))
	raw, _ = store.memStore.LoadChats(chatsKey(testBotID))
	assert.Contains(t, raw, "zhangsan")
	assert.Contains(t, raw, "lisi")
}
