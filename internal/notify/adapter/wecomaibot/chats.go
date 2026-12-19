package wecomaibot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
)

/*
 * 记下给机器人发过消息的会话。主动推送（aibot_send_msg）只能发到「用户在会话中给机器人发过消息」的会话
 * （文档「主动推送消息」），所以 pt-tools 推送以前先查这张表，查不到时直接说明原因，不发。
 *
 * 存在数据库的 app_meta 表里（程序自己的键值记录，体检与媒体库检查也这样存），每个机器人一项，
 * 键是「wecom_aibot_chats:」加 BotID 的 SHA-256 前 16 字节：
 *   - 重启、热重载以后照样认得，不用每个人再发一次；
 *   - 不写进通道配置：配置一改就会热重载、断开重连，每来一个新会话就重连一次说不过去；
 *   - 不另建表：只是一张不超过 maxChats 项的小名单，用不着结构变更与编号迁移；
 *   - 代价：通道删掉以后这一项留着（再用同一个机器人建通道时照样有效）；会话 ID 与 UserID 是明文，
 *     与绑定记录、操作审计里的一样。
 *
 * 没有接上数据库（测试、保存前的检查）时只记在内存里。
 */

const (
	// maxChats 是每个机器人最多记多少个会话，满了丢最久没发过消息的。
	maxChats = 500
	// touchEvery：同一个会话最近一次发消息的时间隔这么久才重新写库。
	touchEvery     = 6 * time.Hour
	chatsKeyPrefix = "wecom_aibot_chats:"
)

// chatsLoadRetry 是读名单失败以后多久才再读一次：消息回调在读协程里记会话，库一直读不出来时不能每条消息都等一次数据库（测试里调成 0）。
var chatsLoadRetry = time.Minute

// ChatStore 是会话名单的持久化：按键读写一段 JSON。
type ChatStore interface {
	LoadChats(key string) (string, error)
	SaveChats(key, value string) error
}

// chatEntry 是一个发过消息的会话：单聊的 ID 是成员的 UserID，群聊的是 chatid。
type chatEntry struct {
	ID    string    `json:"id"`
	Group bool      `json:"group,omitempty"`
	At    time.Time `json:"at"`
}

type chatFile struct {
	Version int         `json:"v"`
	Chats   []chatEntry `json:"chats"`
}

type chatBook struct {
	mu     sync.Mutex
	store  ChatStore
	loaded map[string]bool
	m      map[string]map[string]chatEntry
	// loadErr / retryAt 是上一次读名单失败的原因与下一次再读的时间
	loadErr map[string]error
	retryAt map[string]time.Time
	// dirty 是内存里有还没写进库的改动；gen 每改一次加一，写库成功时只在写的那份就是最新的才清掉 dirty
	dirty map[string]bool
	gen   map[string]uint64
	// saveMu 让写库一次一个：每次写的都是写的那一刻的全部名单
	saveMu sync.Mutex
}

var chats = &chatBook{
	loaded: map[string]bool{}, m: map[string]map[string]chatEntry{},
	loadErr: map[string]error{}, retryAt: map[string]time.Time{},
	dirty: map[string]bool{}, gen: map[string]uint64{},
}

// SetChatStore 接上会话名单的持久化（cmd 在运行时初始化以后调用）。传 nil 时只记在内存里。
func SetChatStore(s ChatStore) {
	chats.mu.Lock()
	defer chats.mu.Unlock()
	chats.store = s
	chats.loaded = map[string]bool{}
	chats.m = map[string]map[string]chatEntry{}
	chats.loadErr = map[string]error{}
	chats.retryAt = map[string]time.Time{}
	chats.dirty = map[string]bool{}
	chats.gen = map[string]uint64{}
}

func chatsKey(botID string) string {
	sum := sha256.Sum256([]byte(botID))
	return chatsKeyPrefix + hex.EncodeToString(sum[:16])
}

// ensure 在第一次用到这个机器人时从库里读名单（b.mu 已持有）。
//   - 读库失败（数据库一时锁住、磁盘出错）：不记成读过，过 chatsLoadRetry 以后用到时再读；内存里记下的会话照样能查，
//     但 save 不写库，免得只把新来的几个写进去、冲掉库里原有的会话。读出来以后与内存里的合在一起（同一个会话取较新的）。
//   - 库里的内容坏了：记一条错误、当作空名单，下次写库时覆盖。
func (b *chatBook) ensure(botID string) error {
	if b.loaded[botID] {
		return nil
	}
	set := b.m[botID]
	if set == nil {
		set = map[string]chatEntry{}
		b.m[botID] = set
	}
	if b.store == nil {
		b.loaded[botID] = true
		return nil
	}
	if err := b.loadErr[botID]; err != nil && time.Now().Before(b.retryAt[botID]) {
		return err
	}
	raw, err := b.store.LoadChats(chatsKey(botID))
	if err != nil {
		b.loadErr[botID] = fmt.Errorf("读取企业微信智能机器人的会话名单失败: %w", err)
		b.retryAt[botID] = time.Now().Add(chatsLoadRetry)
		return b.loadErr[botID]
	}
	b.loaded[botID] = true
	delete(b.loadErr, botID)
	delete(b.retryAt, botID)
	if raw == "" {
		return nil
	}
	var f chatFile
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		return fmt.Errorf("企业微信智能机器人的会话名单格式不对: %w", err)
	}
	for _, e := range f.Chats {
		if !validID(e.ID) {
			continue
		}
		if cur, ok := set[e.ID]; ok && !e.At.After(cur.At) {
			continue
		}
		set[e.ID] = e
	}
	trimChats(set)
	return nil
}

// trimChats 把名单裁到 maxChats 个，丢掉最久没发过消息的。
func trimChats(set map[string]chatEntry) {
	for len(set) > maxChats {
		var oldest string
		var oldestAt time.Time
		for id, e := range set {
			if oldest == "" || e.At.Before(oldestAt) {
				oldest, oldestAt = id, e.At
			}
		}
		delete(set, oldest)
	}
}

// preload 先把这个机器人的名单从库里读进来：监督协程连长连接以前调用，第一条消息回调不用在读协程里等数据库。
func (b *chatBook) preload(botID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ensure(botID)
}

// remember 记下一个发过消息的会话，返回要不要写库（新会话，或者上次写库以后过了 touchEvery，或者以前的改动还没写进去：
// 上次写库失败、读库失败时只记在内存里）。
func (b *chatBook) remember(botID, chatID string, group bool, now time.Time) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	err := b.ensure(botID)
	set := b.m[botID]
	old, ok := set[chatID]
	if ok && old.Group == group && now.Sub(old.At) < touchEvery {
		return b.store != nil && b.dirty[botID], err
	}
	set[chatID] = chatEntry{ID: chatID, Group: group, At: now}
	trimChats(set)
	b.dirty[botID] = true
	b.gen[botID]++
	return b.store != nil, err
}

// lookup 查一个会话有没有给机器人发过消息。
func (b *chatBook) lookup(botID, chatID string) (chatEntry, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	err := b.ensure(botID)
	e, ok := b.m[botID][chatID]
	return e, ok, err
}

// save 把这个机器人此刻的名单写进库。
func (b *chatBook) save(botID string) error {
	b.saveMu.Lock()
	defer b.saveMu.Unlock()
	b.mu.Lock()
	store := b.store
	if store != nil {
		// 库里的名单还没读出来（上次读失败）：先再读一次，还读不出来就不写，免得冲掉库里原有的会话
		if err := b.ensure(botID); err != nil && !b.loaded[botID] {
			b.mu.Unlock()
			return err
		}
	}
	list := make([]chatEntry, 0, len(b.m[botID]))
	for _, e := range b.m[botID] {
		list = append(list, e)
	}
	gen := b.gen[botID]
	b.mu.Unlock()
	if store == nil {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].At.After(list[j].At) })
	data, err := json.Marshal(chatFile{Version: 1, Chats: list})
	if err != nil {
		return err
	}
	if err := store.SaveChats(chatsKey(botID), string(data)); err != nil {
		return fmt.Errorf("保存企业微信智能机器人的会话名单失败: %w", err)
	}
	b.mu.Lock()
	if b.store == store && b.gen[botID] == gen {
		delete(b.dirty, botID)
	}
	b.mu.Unlock()
	return nil
}

func (b *chatBook) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.loaded = map[string]bool{}
	b.m = map[string]map[string]chatEntry{}
	b.loadErr = map[string]error{}
	b.retryAt = map[string]time.Time{}
	b.dirty = map[string]bool{}
	b.gen = map[string]uint64{}
}

// appMetaStore 把会话名单存在 app_meta 表里。
type appMetaStore struct{ db *gorm.DB }

// NewAppMetaStore 返回存在 app_meta 表里的 ChatStore。
func NewAppMetaStore(db *gorm.DB) ChatStore { return appMetaStore{db: db} }

func (s appMetaStore) LoadChats(key string) (string, error) {
	if s.db == nil {
		return "", errors.New("数据库未初始化")
	}
	return models.ReadAppMeta(s.db, key)
}

func (s appMetaStore) SaveChats(key, value string) error {
	return models.WriteAppMeta(s.db, key, value)
}
