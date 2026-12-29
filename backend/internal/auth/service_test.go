package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/golang-jwt/jwt/v5"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/session"
)

const testAccountID = "01936d4e-0000-7000-8000-000000000001"

// world 一套内存里的依赖，按发生的次序记下每一步。
type world struct {
	now     time.Time
	steps   []string
	account *account.Account
	readErr error
	// onCreate 写会话的那一刻发生的事
	onCreate func()

	epochs     map[string]time.Time
	epochErr   error
	usable     bool
	usableErr  error
	checks     int
	outcome    session.RenewOutcome
	createdAt  time.Time
	evictFails int
	evictions  int
	step       *localaccount.Step
	signInErr  error
	events     []audit.Event
	// ended 会话已经结束；rekeyedAt 换令牌时记下的认证时刻
	ended     bool
	rekeyedAt time.Time
}

func newWorld() *world {
	hash := "$argon2id$current"
	return &world{
		now: time.Unix(1_700_000_000, 400_000_000), usable: true, outcome: session.Renewed, epochs: map[string]time.Time{},
		account:   &account.Account{ID: testAccountID, Status: account.StatusActive, PasswordHash: &hash},
		createdAt: time.Unix(1_699_000_000, 0),
	}
}

func (w *world) service(t *testing.T) *Service {
	t.Helper()
	s, err := NewService(Config{
		Accounts: fakeAccounts{w: w}, Sessions: fakeSessions{w}, Passwords: w, Evictor: w, Epochs: w,
		Revocations: localaccount.NewRevocationChecker(fakeEpochStore{w: w}),
		Events:      func(_ context.Context, e audit.Event) { w.events = append(w.events, e) },
		JWTSecret:   strings.Repeat("s", 32), Clock: func() time.Time { return w.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (w *world) did(step string) { w.steps = append(w.steps, step) }

func (w *world) LoadEpoch(_ context.Context, key string) (time.Time, bool, error) {
	w.did("读纪元")
	at, found := w.epochs[key]
	return at, found, w.epochErr
}

func (w *world) WithPassword(context.Context, localaccount.PasswordSignIn) (*localaccount.Step, error) {
	return w.step, w.signInErr
}

func (w *world) RevokeSessions(context.Context, kernel.UserID, string) (int, error) {
	w.evictions++
	if w.evictions <= w.evictFails {
		return 0, errors.New("死锁")
	}
	return 1, nil
}

type fakeEpochStore struct {
	localaccount.EpochStore
	w *world
}

func (f fakeEpochStore) LoadEpoch(_ context.Context, key string) (time.Time, bool, error) {
	at, found := f.w.epochs[key]
	return at, found, nil
}

type fakeAccounts struct {
	account.Repository
	w *world
}

func (f fakeAccounts) FindByID(context.Context, string) (*account.Account, error) {
	f.w.did("读账号")
	if f.w.readErr != nil {
		return nil, f.w.readErr
	}
	if f.w.account == nil {
		return nil, account.ErrNotFound
	}
	return f.w.account, nil
}

func (f fakeAccounts) TouchLogin(context.Context, string) error {
	f.w.did("记登录时间")
	return nil
}

type fakeSessions struct{ w *world }

func (f fakeSessions) Create(_ context.Context, opening session.Opening) (string, session.Session, error) {
	f.w.did("写会话")
	if f.w.onCreate != nil {
		f.w.onCreate()
	}
	return "refresh-1", session.Session{ID: "session-1", UserID: opening.UserID, Origin: opening.Origin}, nil
}

func (f fakeSessions) Renew(context.Context, string) (string, session.Session, session.RenewOutcome, error) {
	f.w.did("换令牌")
	return "refresh-2", session.Session{ID: "session-1", UserID: testAccountID, CreatedAt: f.w.createdAt}, f.w.outcome, nil
}

func (f fakeSessions) IsUsable(context.Context, string, string) (bool, error) {
	f.w.checks++
	return f.w.usable, f.w.usableErr
}
func (f fakeSessions) Find(context.Context, string, string) (session.Session, bool, error) {
	return session.Session{}, false, nil
}
func (f fakeSessions) Rekey(_ context.Context, _, _ string, at time.Time) (string, bool, error) {
	f.w.did("换令牌")
	f.w.rekeyedAt = at
	return "refresh-3", !f.w.ended, nil
}
func (f fakeSessions) List(context.Context, string) ([]session.Session, error) { return nil, nil }
func (f fakeSessions) EndByToken(context.Context, string) error                { f.w.usable = false; return nil }
func (f fakeSessions) End(context.Context, string, string) error               { f.w.did("收回会话"); return nil }
func (f fakeSessions) RevokeOtherSessions(context.Context, kernel.UserID, string) (int, error) {
	return 1, nil
}

func (w *world) kinds() (out []audit.Kind) {
	for _, e := range w.events {
		out = append(out, e.Kind)
	}
	return out
}

// claimsOf 令牌里写着的东西（不验签）。
func claimsOf(t *testing.T, access string) (sub, sid string, iat, exp int64) {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(access, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Sub, Sid string
		Iat, Exp int64
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c.Sub, c.Sid, c.Iat, c.Exp
}

// 签发时刻取「现在减 5 秒、这个人的纪元、全站纪元」里最晚的；有效期从现在起算。
// 签出来的当场就能用，哪怕刚被踢过、纪元在下一秒。
func TestAccessTokenIssuedAt(t *testing.T) {
	now := newWorld().now
	usual, nextSecond := now.Add(-5*time.Second).Unix(), time.Unix(now.Unix()+1, 0)
	for label, tc := range map[string]struct {
		epochs map[string]time.Time
		err    error
		want   int64
	}{
		"没有纪元":       {nil, nil, usual},
		"很久以前踢过":     {map[string]time.Time{testAccountID: now.Add(-time.Hour)}, nil, usual},
		"刚踢过":        {map[string]time.Time{testAccountID: nextSecond}, nil, nextSecond.Unix()},
		"刚登出所有人":     {map[string]time.Time{"": nextSecond}, nil, nextSecond.Unix()},
		"两个都有取晚的":    {map[string]time.Time{testAccountID: nextSecond, "": nextSecond.Add(time.Second)}, nil, nextSecond.Unix() + 1},
		"读不到纪元也照常登录": {nil, errors.New("库慢"), usual},
	} {
		w := newWorld()
		w.epochErr = tc.err
		for key, at := range tc.epochs {
			w.epochs[key] = at
		}
		s := w.service(t)
		pair, err := s.StartSession(context.Background(), testAccountID, SignInFrom{})
		if err != nil {
			t.Fatalf("%s：%v", label, err)
		}
		sub, sid, iat, exp := claimsOf(t, pair.AccessToken)
		if sub != testAccountID || sid != "session-1" || iat != tc.want || exp != now.Add(AccessTTL).Unix() || pair.ExpiresIn != 900 {
			t.Errorf("%s：iat %d（期望 %d），exp %d，expiresIn %d", label, iat, tc.want, exp, pair.ExpiresIn)
		}
		if claims, err := s.Authenticate(context.Background(), pair.AccessToken); err != nil || claims.UserID != testAccountID || claims.SessionID != "session-1" {
			t.Errorf("%s：刚签出来的就不能用：%v", label, err)
		}
		if tc.err != nil && !slices.Contains(w.kinds(), audit.SessionRevocationCheckUnavailable) {
			t.Errorf("%s：没有留痕", label)
		}
	}
}

// 不是本服务用 HS256 签的、过期的、没有编号的，一律不认。
func TestAuthenticateRejectsForgedTokens(t *testing.T) {
	w := newWorld()
	s := w.service(t)
	good := jwt.MapClaims{"iss": issuer, "sub": testAccountID, "sid": "s", "iat": w.now.Unix(), "exp": w.now.Add(time.Minute).Unix()}
	sign := func(method jwt.SigningMethod, key any, change func(jwt.MapClaims)) string {
		claims := jwt.MapClaims{}
		for k, v := range good {
			claims[k] = v
		}
		if change != nil {
			change(claims)
		}
		raw, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	secret := []byte(strings.Repeat("s", 32))
	if _, err := s.Authenticate(context.Background(), sign(jwt.SigningMethodHS256, secret, nil)); err != nil {
		t.Fatalf("对照：%v", err)
	}
	for label, raw := range map[string]string{
		"不是令牌": "garbage", "别的密钥": sign(jwt.SigningMethodHS256, []byte("other"), nil),
		"alg=none": sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, nil), "别的算法": sign(jwt.SigningMethodHS512, secret, nil),
		"过期":     sign(jwt.SigningMethodHS256, secret, func(c jwt.MapClaims) { c["exp"] = w.now.Add(-time.Second).Unix() }),
		"没有有效期":  sign(jwt.SigningMethodHS256, secret, func(c jwt.MapClaims) { delete(c, "exp") }),
		"没有签发时刻": sign(jwt.SigningMethodHS256, secret, func(c jwt.MapClaims) { delete(c, "iat") }),
		"别人签的":   sign(jwt.SigningMethodHS256, secret, func(c jwt.MapClaims) { c["iss"] = "x" }),
		"编号是空的":  sign(jwt.SigningMethodHS256, secret, func(c jwt.MapClaims) { c["sub"] = "" }),
		"编号不合法":  sign(jwt.SigningMethodHS256, secret, func(c jwt.MapClaims) { c["sub"] = "42" }),
	} {
		if _, err := s.Authenticate(context.Background(), raw); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s：得到 %v", label, err)
		}
	}
}

// 登录的次序不能换；没登录成的，刚写的会话要收回，也不记登录时间。
func TestStartSession(t *testing.T) {
	broken := errors.New("库坏了")
	for label, tc := range map[string]struct {
		change func(*world)
		want   error
	}{
		"正常":        {func(*world) {}, nil},
		"停用":        {func(w *world) { w.account.Status = account.StatusBanned }, ErrAccountUnavailable},
		"没有这个人":     {func(w *world) { w.account = nil }, ErrAccountUnavailable},
		"恰好在写会话时停用": {func(w *world) { w.onCreate = func() { w.account.Status = account.StatusBanned } }, ErrAccountUnavailable},
		"账号读不出来":    {func(w *world) { w.readErr = broken }, broken},
	} {
		w := newWorld()
		tc.change(w)
		pair, err := w.service(t).StartSession(context.Background(), testAccountID, SignInFrom{})
		if !errors.Is(err, tc.want) || (pair != nil) != (tc.want == nil) {
			t.Fatalf("%s：%v %v", label, pair, err)
		}
		want := []string{"读纪元", "读纪元", "写会话", "读账号", "收回会话"}
		if tc.want == nil {
			want[4] = "记登录时间"
		}
		if !slices.Equal(w.steps, want) {
			t.Errorf("%s：次序是 %v，期望 %v", label, w.steps, want)
		}
	}
}

// 核对口令之后、会话写进去之前口令换掉的，不算登录，回答与口令不对相同。
func TestLoginWithPasswordChangedMeanwhile(t *testing.T) {
	w := newWorld()
	w.step = &localaccount.Step{State: localaccount.StepDone, Done: &localaccount.Authentication{UserID: testAccountID, At: w.now}, Device: "device-text"}
	// 这里的核对没经过真的存储，没人记下口令 ⇒ 比不上，等于中途换掉了
	_, err := w.service(t).Login(context.Background(), PasswordLogin{Identifier: "a", Password: "b"})
	if localaccount.CodeOf(err) != localaccount.CodeInvalidCredentials || !slices.Contains(w.steps, "收回会话") {
		t.Errorf("得到 %v，步骤 %v", err, w.steps)
	}
	if !slices.Contains(w.kinds(), audit.PasswordStaleCredentialRejected) {
		t.Errorf("没有留痕：%v", w.kinds())
	}

	// 还有待办的不算登录成功
	w = newWorld()
	w.step = &localaccount.Step{State: localaccount.StepNeedAction, Actions: []localaccount.RequiredAction{localaccount.ActionChangePassword}}
	if pair, err := w.service(t).Login(context.Background(), PasswordLogin{}); pair != nil || localaccount.CodeOf(err) != localaccount.CodeActionRequired || len(w.steps) != 0 {
		t.Errorf("有待办却 %v %v，步骤 %v", pair, err, w.steps)
	}
}

// 续期的次序；没续成的几种都是同一个回答。
func TestRefresh(t *testing.T) {
	for label, tc := range map[string]struct {
		change    func(*world)
		revoked   bool
		steps     []string
		kind      audit.Kind
		evictions int
	}{
		"正常": {func(*world) {}, false, []string{"换令牌", "读纪元", "读纪元", "读账号"}, "", 0},
		"停用": {func(w *world) { w.account.Status = account.StatusInactive }, true, []string{"换令牌", "读纪元", "读纪元", "读账号", "收回会话"}, audit.SessionAccountInactive, 0},
		"之后改过口令": {func(w *world) { w.account.PasswordChangedAt = w.createdAt.Add(time.Second) }, true,
			[]string{"换令牌", "读纪元", "读纪元", "读账号", "收回会话"}, audit.SessionRefreshRejected, 0},
		"同一秒改的口令，会话是改完之后建的": {func(w *world) { w.account.PasswordChangedAt = w.createdAt }, false, []string{"换令牌", "读纪元", "读纪元", "读账号"}, "", 0},
		"回答丢了再来": {func(w *world) { w.outcome = session.RenewedAgain }, false, []string{"换令牌", "读纪元", "读纪元", "读账号"}, audit.SessionReuseGrace, 0},
		"回答丢了再来，而已经停用": {func(w *world) { w.outcome, w.account.Status = session.RenewedAgain, account.StatusInactive }, true,
			[]string{"换令牌", "读纪元", "读纪元", "读账号", "收回会话"}, audit.SessionAccountInactive, 0},
		"交不回":        {func(w *world) { w.outcome = session.RenewSuperseded }, true, []string{"换令牌"}, audit.SessionRefreshRejected, 0},
		"已经登出":       {func(w *world) { w.outcome = session.RenewEnded }, true, []string{"换令牌"}, audit.SessionRefreshRejected, 0},
		"不认识":        {func(w *world) { w.outcome = session.RenewUnknown }, true, []string{"换令牌"}, audit.SessionRefreshRejected, 0},
		"重放":         {func(w *world) { w.outcome = session.RenewReplayed }, true, []string{"换令牌"}, audit.SessionReplayDetected, 1},
		"重放，踢了两次才踢掉": {func(w *world) { w.outcome, w.evictFails = session.RenewReplayed, 2 }, true, []string{"换令牌"}, audit.SessionReplayDetected, 3},
	} {
		w := newWorld()
		tc.change(w)
		pair, err := w.service(t).Refresh(context.Background(), "refresh-1")
		if errors.Is(err, ErrRevoked) != tc.revoked || (pair != nil) == tc.revoked {
			t.Errorf("%s：%v %v", label, pair, err)
		}
		if !slices.Equal(w.steps, tc.steps) || w.evictions != tc.evictions || (tc.kind != "" && !slices.Contains(w.kinds(), tc.kind)) {
			t.Errorf("%s：步骤 %v，踢了 %d 次，事件 %v", label, w.steps, w.evictions, w.kinds())
		}
	}
}

// 当前设备换一套新的令牌：会话还是那一条，旧的不能再用。
func TestReissue(t *testing.T) {
	w := newWorld()
	confirmed, pushed := w.now.Add(-time.Second), time.Unix(w.now.Unix()+1, 0)
	pair, err := w.service(t).Reissue(context.Background(), testAccountID, "session-1", confirmed, pushed)
	if err != nil {
		t.Fatal(err)
	}
	// 次序同建会话：纪元 → 会话 → 账号；新令牌不早于刚推的纪元，哪怕纪元这次没读到
	if got := strings.Join(w.steps, " "); got != "读纪元 读纪元 换令牌 读账号" {
		t.Errorf("次序：%s", got)
	}
	_, sid, issuedAt, _ := claimsOf(t, pair.AccessToken)
	if sid != "session-1" || pair.RefreshToken != "refresh-3" || issuedAt != pushed.Unix() || !w.rekeyedAt.Equal(confirmed) {
		t.Errorf("会话 %s、签发 %d（期望 %d）、认证时刻 %v", sid, issuedAt, pushed.Unix(), w.rekeyedAt)
	}
	for label, spoil := range map[string]func(*world){
		"会话已经结束": func(w *world) { w.ended = true }, "账号停用了": func(w *world) { w.account.Status = account.StatusBanned }, "账号没了": func(w *world) { w.account = nil },
	} {
		w := newWorld()
		spoil(w)
		if pair, err := w.service(t).Reissue(context.Background(), testAccountID, "session-1", confirmed, time.Time{}); pair != nil || !errors.Is(err, ErrRevoked) {
			t.Errorf("%s：%v %v", label, pair, err)
		}
	}
}

// 设备名太长时截断，按字算，⛔ 不让登录失败。
func TestDeviceInfoIsClipped(t *testing.T) {
	if got := clipDeviceInfo(strings.Repeat("機", 300)); got != strings.Repeat("機", 255) {
		t.Errorf("得到 %d 个字", len([]rune(got)))
	}
	if clipDeviceInfo("iPhone") != "iPhone" {
		t.Error("没超的不动")
	}
}

// 每个请求的核对：查过的记几秒；本进程里登出的立刻生效；库查不了时放行并留痕。
func TestAuthenticateChecksRevocation(t *testing.T) {
	w := newWorld()
	s, ctx := w.service(t), context.Background()
	pair, err := s.StartSession(ctx, testAccountID, SignInFrom{})
	if err != nil {
		t.Fatal(err)
	}
	valid := func() bool { _, err := s.Authenticate(ctx, pair.AccessToken); return err == nil }
	for range 5 {
		if !valid() {
			t.Fatal("对照：没被踢时应当能用")
		}
	}
	if w.checks != 1 {
		t.Errorf("连着 5 个请求查了 %d 次库", w.checks)
	}
	w.usable = false // 别的副本踢掉的，或直接改的库
	w.now = w.now.Add(RevocationLag)
	if valid() {
		t.Errorf("过了 %v 还能用", RevocationLag)
	}

	w.usable = true
	w.now = w.now.Add(RevocationLag)
	if !valid() {
		t.Fatal("对照：恢复了应当能用")
	}
	if err := s.Logout(ctx, "refresh-1"); err != nil {
		t.Fatal(err)
	}
	if valid() {
		t.Error("在本进程里登出，已签出的令牌应当立刻失效")
	}

	w.usableErr = errors.New("库断了")
	w.now = w.now.Add(RevocationLag)
	if !valid() || !slices.Contains(w.kinds(), audit.SessionRevocationCheckUnavailable) {
		t.Errorf("库查不了时应放行并留痕：%v", w.kinds())
	}

	w.epochs[testAccountID] = w.now // 纪元：哪怕会话那一样查不了
	if valid() {
		t.Error("吊销纪元之前签的还能用")
	}
}

func TestNewServiceNeedsEverything(t *testing.T) {
	if _, err := NewService(Config{}); err == nil {
		t.Error("什么都没给也构造出来了")
	}
}
