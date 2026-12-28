package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/golang-jwt/jwt/v5"

	"github.com/bukahou/melete/backend/internal/userid"
)

const (
	// AccessTTL 访问令牌的有效期。吊销之后它还能用多久不看这个，看 RevocationLag。
	AccessTTL = 15 * time.Minute
	issuer    = "melete-api"
)

// siteWideEpochKey 全站吊销纪元（登出所有人）在存储里的键：空串，是身份内核公开的约定。
//
// ⛔ 按人读写纪元之前都要先拒绝空编号：漏填一个编号，写进去就等于登出所有人。
const siteWideEpochKey = ""

// EpochReader 吊销纪元的只读口：一个人的纪元是 T，就是「T 之前签发的访问令牌一律失效」。
type EpochReader interface {
	LoadEpoch(ctx context.Context, key string) (epoch time.Time, found bool, err error)
}

// Claims 一张访问令牌里写着的东西。
type Claims struct {
	UserID    string
	SessionID string
	IssuedAt  time.Time
}

// accessTokens 签与验访问令牌 —— 签只有这一处。
//
// ⭐ 难点在签发时刻。吊销按「签发时刻早于纪元」判，而纪元会推到「现在这一秒的下一秒」；刚吊销过之后签的令牌若写现在，
// 一出来就已经失效。所以签发时刻取这几个里最晚的：现在往前放几秒（容许几台机器的时钟差，吊销才挡得住别的机器刚签的）、
// 这个人的纪元、全站纪元。它因此可能比现在晚一两秒，验的时候不拒绝。
type accessTokens struct {
	secret []byte
	epochs EpochReader
	events audit.Observer
	now    func() time.Time
}

// signingEpochs 签令牌之前读到的两个纪元；零值 = 没有（或没读到）。
//
// ⭐ 登录的次序：先读它 → 写会话 → 再读一次账号能不能用 → 签令牌。⛔ 它不能放到读账号之后：读完账号恰好停用的话，
// 令牌就按停用推出来的新纪元签，反而能一直用到过期。
type signingEpochs struct{ user, siteWide time.Time }

// epochReadTimeout 读两个纪元一共最多等多久：库挂住时照常签，不让登录跟着挂住。
const epochReadTimeout = 500 * time.Millisecond

// loadEpochs 读这个人与全站的吊销纪元。读不到时照常往下走（那一项当没有）并留痕：后果只是令牌可能一签出来就失效，
// 要再续期一次；⛔ 不因此让人登录不了。
func (t *accessTokens) loadEpochs(ctx context.Context, userID string) (out signingEpochs) {
	readCtx, cancel := context.WithTimeout(ctx, epochReadTimeout)
	defer cancel()
	load := func(key string) time.Time {
		epoch, found, err := t.epochs.LoadEpoch(readCtx, key)
		if err != nil {
			t.events(ctx, audit.Event{Kind: audit.SessionRevocationCheckUnavailable, UserID: account.UserID(userID), Detail: "签令牌时读不到吊销纪元: " + err.Error()})
			return time.Time{}
		}
		if !found {
			return time.Time{}
		}
		return epoch
	}
	if userID != "" {
		out.user = load(userID)
	}
	out.siteWide = load(siteWideEpochKey)
	return out
}

// sign 给这个人的这条会话签一张。epochs 是写会话之前读的。
//
// 带会话编号（sid）：「登出其它设备」要知道保留哪一条，而那只能来自当前这张令牌，⛔ 不能让客户端说了算。
func (t *accessTokens) sign(userID, sessionID string, epochs signingEpochs) (string, error) {
	now := t.now()
	issuedAt := now.Add(-localaccount.ClockSkewAllowance)
	for _, at := range []time.Time{epochs.user, epochs.siteWide} {
		if at.After(issuedAt) {
			issuedAt = at
		}
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": issuer,
		"sub": userID,
		"sid": sessionID,
		"iat": issuedAt.Unix(),
		"exp": now.Add(AccessTTL).Unix(), // 从现在起算：客户端拿到的有效期就是整整 AccessTTL
	}).SignedString(t.secret)
	if err != nil {
		return "", fmt.Errorf("签访问令牌: %w", err)
	}
	return signed, nil
}

// parse 验签并取出内容。限定 HS256：否则可以用 alg=none 或换成非对称算法绕过验签。
func (t *accessTokens) parse(raw string) (Claims, error) {
	parsed, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now))
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	m, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return Claims{}, ErrInvalidToken
	}
	sub, _ := m["sub"].(string)
	sid, _ := m["sid"].(string)
	issuedAt, err := m.GetIssuedAt()
	// 编号的形态在这一层就校严：畸形的会一路传到 SQL 才炸，那时已经看不出是令牌的问题
	if _, uerr := userid.Encode(sub); uerr != nil || err != nil || issuedAt == nil {
		return Claims{}, ErrInvalidToken
	}
	return Claims{UserID: sub, SessionID: sid, IssuedAt: issuedAt.Time}, nil
}
