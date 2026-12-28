package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// refreshTokenBytes 续期令牌的随机字节数。⭐ 256 位随机，所以存快哈希就够（见 hashRefreshToken），⛔ 调小它要重新评估那一处。
const refreshTokenBytes = 32

// newRefreshToken 生成一张续期令牌（43 个字符）。
func newRefreshToken() string {
	b := make([]byte, refreshTokenBytes)
	_, _ = rand.Read(b) // crypto/rand.Read 不会返回错误，熵源坏了进程直接崩
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashRefreshToken 存进库里的样子。不用慢哈希：慢哈希防的是低熵的口令被离线猜出来，256 位随机数猜不出来。
//
// ⚠️ 改算法等于让所有人重新登录。
func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
