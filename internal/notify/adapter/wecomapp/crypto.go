package wecomapp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1" // 企业微信的消息签名规定用 SHA1（「加解密方案说明」）
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
)

/*
 * 回调消息的签名与加解密，照「加解密方案说明」（https://developer.work.weixin.qq.com/document/path/90968）：
 *
 *   msg_signature = sha1(sort(token, timestamp, nonce, msg_encrypt))，小写十六进制
 *   AESKey        = Base64_Decode(EncodingAESKey + "=")，32 字节；AES-256-CBC，IV 取 AESKey 前 16 字节
 *   明文          = 16 字节随机串 + 4 字节网络序的 msg 长度 + msg + receiveid，PKCS#7 填充到 32 字节的倍数
 *
 * 企业自建应用的 receiveid 是企业 ID（corpid）。
 */

// padBlock 是 PKCS#7 填充的块长（企业微信用 32，不是 AES 的 16）。
const padBlock = 32

// 解密失败的原因（只进日志，不回给请求方）。
var (
	errBadSignature = errors.New("签名不对")
	errBadBase64    = errors.New("密文不是合法的 Base64")
	errBadLength    = errors.New("密文长度不对")
	errBadPadding   = errors.New("PKCS#7 填充不对")
	errBadMsgLen    = errors.New("明文里的长度字段不对")
	errBadReceiver  = errors.New("receiveid 和企业 ID 对不上")
)

// msgCrypt 是一个应用的签名与加解密参数。
type msgCrypt struct {
	token     string
	key       []byte
	receiveID string
}

// signature 按规则算出签名。
func (m *msgCrypt) signature(timestamp, nonce, encrypt string) string {
	parts := []string{m.token, timestamp, nonce, encrypt}
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	return hex.EncodeToString(sum[:])
}

// verify 按常量时间比较签名。
func (m *msgCrypt) verify(signature, timestamp, nonce, encrypt string) error {
	want := m.signature(timestamp, nonce, encrypt)
	got := strings.ToLower(strings.TrimSpace(signature))
	if subtle.ConstantTimeCompare([]byte(want), []byte(got)) != 1 {
		return errBadSignature
	}
	return nil
}

// decrypt 解出 msg，并严格校验：密文长度是 32 的倍数、PKCS#7 填充合法、长度字段不越界、receiveid 等于企业 ID。
func (m *msgCrypt) decrypt(encrypt string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(encrypt)
	if err != nil {
		return nil, errBadBase64
	}
	if len(data) < padBlock || len(data)%padBlock != 0 {
		return nil, errBadLength
	}
	block, err := aes.NewCipher(m.key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, m.key[:aes.BlockSize]).CryptBlocks(plain, data)

	n := int(plain[len(plain)-1])
	if n < 1 || n > padBlock {
		return nil, errBadPadding
	}
	for _, b := range plain[len(plain)-n:] {
		if int(b) != n {
			return nil, errBadPadding
		}
	}
	content := plain[:len(plain)-n]
	if len(content) < 16+4 {
		return nil, errBadMsgLen
	}
	content = content[16:]
	msgLen := binary.BigEndian.Uint32(content[:4])
	rest := content[4:]
	if uint64(msgLen) > uint64(len(rest)) {
		return nil, errBadMsgLen
	}
	msg, receiver := rest[:msgLen], rest[msgLen:]
	if subtle.ConstantTimeCompare(receiver, []byte(m.receiveID)) != 1 {
		return nil, errBadReceiver
	}
	return msg, nil
}
