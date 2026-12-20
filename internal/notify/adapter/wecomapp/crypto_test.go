package wecomapp

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 「加解密方案说明」（https://developer.work.weixin.qq.com/document/path/90968）「举例说明」里的官方示例数据。
const (
	sampleCorpID    = "wx5823bf96d3bd56c7"
	sampleToken     = "QDG6eK"
	sampleAESKey    = "jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C"
	sampleSignature = "477715d11cdb4164915debcba66cb864d751f3e6"
	sampleTimestamp = "1409659813"
	sampleNonce     = "1372623149"
	sampleEncrypt   = "RypEvHKD8QQKFhvQ6QleEB4J58tiPdvo+rtK1I9qca6aM/wvqnLSV5zEPeusUiX5L5X/0lWfrf0QADHHhGd3QczcdCUpj911L3vg3W/sYYvuJTs3TUUkSUXxaccAS0qhxchrRYt66wiSpGLYL42aM6A8dTT+6k4aSknmPj48kzJs8qLjvd4Xgpue06DOdnLxAUHzM6+kDZ+HMZfJYuR+LtwGc2hgf5gsijff0ekUNXZiqATP7PF5mZxZ3Izoun1s4zG4LUMnvw2r+KqCKIw+3IQH03v+BCA9nMELNqbSf6tiWSrXJB3LAVGUcallcrw8V2t9EL4EhzJWrQUax5wLVMNS0+rUPA3k22Ncx4XXZS9o0MBH27Bo6BpNelZpS+/uh9KsNlY6bHCmJU9p8g7m3fVKn28H3KDYA5Pl/T8Z1ptDAVe0lXdQ2YoyyH2uyPIGHBZZIs2pDBS8R07+qN+E7Q=="
)

func sampleCrypt(t *testing.T) *msgCrypt {
	t.Helper()
	key, err := decodeAESKey(sampleAESKey)
	require.NoError(t, err)
	return &msgCrypt{token: sampleToken, key: key, receiveID: sampleCorpID}
}

// encryptForTest 按规则加密：16 字节随机串 + 4 字节网络序长度 + msg + receiveid，PKCS#7 填充到 32 字节的倍数。
// pad 不为 nil 时用它代替正确的填充（造坏的填充用）。
func encryptForTest(t *testing.T, key []byte, msg, receiveID string, pad func(n int) []byte) string {
	t.Helper()
	plain := make([]byte, 0, 16+4+len(msg)+len(receiveID)+padBlock)
	plain = append(plain, []byte("0123456789abcdef")...)
	plain = binary.BigEndian.AppendUint32(plain, uint32(len(msg)))
	plain = append(plain, msg...)
	plain = append(plain, receiveID...)
	n := padBlock - len(plain)%padBlock
	if pad != nil {
		plain = append(plain, pad(n)...)
	} else {
		plain = append(plain, []byte(strings.Repeat(string(rune(n)), n))...)
	}
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(out, plain)
	return base64.StdEncoding.EncodeToString(out)
}

func TestCrypt_OfficialSample(t *testing.T) {
	m := sampleCrypt(t)
	assert.Equal(t, sampleSignature, m.signature(sampleTimestamp, sampleNonce, sampleEncrypt))
	require.NoError(t, m.verify(strings.ToUpper(sampleSignature), sampleTimestamp, sampleNonce, sampleEncrypt))

	msg, err := m.decrypt(sampleEncrypt)
	require.NoError(t, err)
	s := string(msg)
	assert.Contains(t, s, "<FromUserName><![CDATA[mycreate]]></FromUserName>")
	assert.Contains(t, s, "<Content><![CDATA[hello]]></Content>")
	assert.Contains(t, s, "<MsgId>4561255354251345929</MsgId>")
	assert.Contains(t, s, "<AgentID>218</AgentID>")
}

func TestCrypt_RejectsBadInput(t *testing.T) {
	m := sampleCrypt(t)
	assert.ErrorIs(t, m.verify(strings.Repeat("0", 40), sampleTimestamp, sampleNonce, sampleEncrypt), errBadSignature)
	assert.ErrorIs(t, m.verify(sampleSignature, "1409659814", sampleNonce, sampleEncrypt), errBadSignature)

	// 别的企业：receiveid 对不上
	other := &msgCrypt{token: sampleToken, key: m.key, receiveID: "wwotherc0rp"}
	_, err := other.decrypt(sampleEncrypt)
	assert.ErrorIs(t, err, errBadReceiver)

	_, err = m.decrypt("not base64!!")
	assert.ErrorIs(t, err, errBadBase64)
	// 16 字节：AES 块长对，但不是 32 的倍数
	_, err = m.decrypt(base64.StdEncoding.EncodeToString(make([]byte, 16)))
	assert.ErrorIs(t, err, errBadLength)
	_, err = m.decrypt("")
	assert.ErrorIs(t, err, errBadLength)

	cases := map[string]func(n int) []byte{
		"填充值为 0":   func(n int) []byte { return make([]byte, n) },
		"填充字节不一致":  func(n int) []byte { b := []byte(strings.Repeat(string(rune(n)), n)); b[0] = byte(n + 1); return b },
		"填充值超过 32": func(n int) []byte { b := []byte(strings.Repeat(string(rune(n)), n)); b[len(b)-1] = 33; return b },
	}
	for name, pad := range cases {
		_, perr := m.decrypt(encryptForTest(t, m.key, "<xml/>", sampleCorpID, pad))
		assert.ErrorIs(t, perr, errBadPadding, name)
	}

	// 长度字段比后面的内容还长
	plain := encryptForTest(t, m.key, "<xml/>", sampleCorpID, nil)
	ok, err := m.decrypt(plain)
	require.NoError(t, err)
	assert.Equal(t, "<xml/>", string(ok))
	_, err = m.decrypt(encryptForTest(t, m.key, "", "", nil))
	assert.ErrorIs(t, err, errBadReceiver)
}

func TestCrypt_LengthFieldOutOfRange(t *testing.T) {
	m := sampleCrypt(t)
	// 手工拼一个长度字段写成 1000、实际只有几个字节的明文
	plain := append([]byte("0123456789abcdef"), 0, 0, 0x03, 0xe8)
	plain = append(plain, []byte("short")...)
	n := padBlock - len(plain)%padBlock
	plain = append(plain, []byte(strings.Repeat(string(rune(n)), n))...)
	block, err := aes.NewCipher(m.key)
	require.NoError(t, err)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, m.key[:aes.BlockSize]).CryptBlocks(out, plain)
	_, err = m.decrypt(base64.StdEncoding.EncodeToString(out))
	assert.ErrorIs(t, err, errBadMsgLen)
}
