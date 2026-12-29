package session

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// refreshTokenBytes 续期令牌的随机字节数。⭐ 256 位随机，所以存快哈希就够（见 hashRefreshToken），⛔ 调小它要重新评估那一处。
const refreshTokenBytes = 32

// newRefreshToken 生成一张续期令牌（43 个字符）。
func newRefreshToken() string {
	b := make([]byte, refreshTokenBytes)
	_, _ = rand.Read(b) // crypto/rand.Read 不会返回错误，熵源坏了进程直接崩
	return base64.RawURLEncoding.EncodeToString(b)
}

// ticketPrefix 一次性票据的记号。句点不会出现在平常的续期令牌里。
//
// ⭐ 记号是令牌的一部分，存的哈希连它一起算：拿到票据的人去掉记号，就不再是一张有效的令牌。
const ticketPrefix = "ticket."

// newTicket 登录回来要放在网址里交给网页的那一张：只能换一次，没有宽限。网址会留在浏览器记录与沿途的日志里。
func newTicket() string { return ticketPrefix + newRefreshToken() }

func isTicket(token string) bool { return strings.HasPrefix(token, ticketPrefix) }

// successorOf 这张令牌续期换到的下一张：由密钥从它算出来，所以同一张再来时交得回同一张，而库里仍然只有哈希。
// 不知道密钥的人，拿着旧的也算不出新的。样子与随机生成的相同。
func (s *Store) successorOf(token string) string {
	mac := hmac.New(sha256.New, s.successorKey)
	mac.Write([]byte(token))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// hashRefreshToken 存进库里的样子。不用慢哈希：慢哈希防的是低熵的口令被离线猜出来，256 位随机数猜不出来。
//
// ⚠️ 改算法等于让所有人重新登录。
func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
