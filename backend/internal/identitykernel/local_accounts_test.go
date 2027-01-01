package identitykernel

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/sqlstore"
	_ "github.com/go-sql-driver/mysql"

	"github.com/bukahou/melete/backend/internal/account"
)

// 仓里建表的两份 SQL（新建用的、已有的库迁移用的）里，内核的语句与它给的逐字相同：
// 内核升级改了表、或有人手改了其中一份，这里变红。
func TestKernelTablesMatchKernelMigrations(t *testing.T) {
	for _, file := range []string{"schema.sql", filepath.Join("migrations", "2026-12-28-local-accounts.sql")} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "db", file))
		if err != nil {
			t.Fatal(err)
		}
		statements := 0
		for _, step := range sqlstore.MySQL.Migrations() {
			for _, statement := range step.Statements {
				statements++
				if !strings.Contains(string(raw), "\n"+statement+";\n") {
					t.Errorf("%s 里没有内核第 %d 步的这一句：\n%s", file, step.Version, statement)
				}
			}
		}
		if statements != 8 {
			t.Errorf("内核给了 %d 条语句，写这份测试时是 8 条", statements)
		}
	}
}

func localConfig() LocalConfig {
	db, _ := sql.Open("mysql", "u:p@tcp(127.0.0.1:1)/x") // 不会真的连
	return LocalConfig{
		Store: account.NewLocalStore(nil), DB: db, Revoker: noSessions{}, CodeKey: []byte(strings.Repeat("c", 16)),
		RootSecret: strings.Repeat("r", 32), Breach: PwnedPasswords(), Registration: localaccount.RegistrationOpen,
		MailHourlyLimit: 60, SiteURL: "https://web.example.test", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

type noSessions struct{ localaccount.SessionRevoker }

// 缺一样、或密钥太短就起不来。
func TestNewLocalAccountsRejectsBadConfig(t *testing.T) {
	if _, err := NewLocalAccounts(localConfig()); err != nil {
		t.Fatalf("对照：配齐了应当装配得起来：%v", err)
	}
	for label, spoil := range map[string]func(*LocalConfig){
		"没有用户表": func(c *LocalConfig) { c.Store = nil }, "没有库": func(c *LocalConfig) { c.DB = nil },
		"没有踢会话的": func(c *LocalConfig) { c.Revoker = nil }, "没有日志": func(c *LocalConfig) { c.Log = nil },
		"没有泄露检查": func(c *LocalConfig) { c.Breach = nil }, "没有网站的地址": func(c *LocalConfig) { c.SiteURL = "" },
		"发信上限是 0": func(c *LocalConfig) { c.MailHourlyLimit = 0 }, "发信上限是负的": func(c *LocalConfig) { c.MailHourlyLimit = -1 },
		"注册方式写错": func(c *LocalConfig) { c.Registration = "opne" },
		"根密钥太短":  func(c *LocalConfig) { c.RootSecret = strings.Repeat("r", 31) }, "验证码密钥太短": func(c *LocalConfig) { c.CodeKey = []byte("short") },
	} {
		cfg := localConfig()
		spoil(&cfg)
		if _, err := NewLocalAccounts(cfg); err == nil {
			t.Errorf("%s：居然装配成功了", label)
		}
	}
}

// 生效的策略：锁定的门槛、同时核对几个口令、泄露检查只提醒、注册关着。
func TestLocalPolicy(t *testing.T) {
	local, err := NewLocalAccounts(localConfig())
	if err != nil {
		t.Fatal(err)
	}
	p := local.Policy()
	if p.Login.Threshold != 10 || p.Login.SourceThreshold != 50 || p.Login.CorrectPasswordBypassesLockout || p.Login.SourceDimension != localaccount.SourceDimensionOn {
		t.Errorf("锁定：%+v", p.Login)
	}
	if p.Password.HashConcurrency != 2 || p.Password.Breach == nil || p.Password.RejectBreached || p.Password.MinLength != 8 {
		t.Errorf("口令：%+v", p.Password)
	}
	if p.Registration != localaccount.RegistrationOpen || p.RequireVerifiedEmail || p.ReauthWindow != 10*time.Minute {
		t.Errorf("注册 %q、必须验邮箱 %v、近期认证 %v", p.Registration, p.RequireVerifiedEmail, p.ReauthWindow)
	}
	if !slices.Equal(p.Identifiers, []localaccount.IdentifierKind{localaccount.IdentifierEmail}) || p.UsernameRequired || p.Codes.TTL != 10*time.Minute {
		t.Errorf("登录只认邮箱、没有用户名这一项：%v %v；验证码 %v", p.Identifiers, p.UsernameRequired, p.Codes.TTL)
	}
}

// memoryEpochs 数得出查了几次的吊销纪元。
type memoryEpochs struct {
	localaccount.EpochStore
	at    map[string]time.Time
	loads int
	err   error
}

func (m *memoryEpochs) LoadEpoch(_ context.Context, key string) (time.Time, bool, error) {
	m.loads++
	at, found := m.at[key]
	return at, found, m.err
}

func (m *memoryEpochs) AdvanceEpoch(_ context.Context, key string, at time.Time) error {
	m.at[key] = at
	return m.err
}

// 核对令牌用的那个口记着几秒；签令牌用的每次都查；推进纪元之后马上看得到，哪怕写的时候报了错。
func TestRevocationEpochs(t *testing.T) {
	inner := &memoryEpochs{at: map[string]time.Time{}}
	epochs := newRevocationEpochs(inner)
	recent, ctx, person := epochs.recent(), context.Background(), string(kernel.UserID("u1"))
	for range 5 {
		if _, found, err := recent.LoadEpoch(ctx, person); found || err != nil {
			t.Fatal(found, err)
		}
	}
	if inner.loads != 1 {
		t.Errorf("连着核对 5 次，查了 %d 次库", inner.loads)
	}
	for range 2 {
		_, _, _ = epochs.LoadEpoch(ctx, person)
	}
	if inner.loads != 3 {
		t.Errorf("签令牌时每次都要查最新的：共 %d 次", inner.loads)
	}
	kicked := time.Now()
	inner.err = errors.New("写了一半断了")
	_ = epochs.AdvanceEpoch(ctx, person, kicked)
	inner.err = nil
	if at, found, _ := recent.LoadEpoch(ctx, person); !found || !at.Equal(kicked) {
		t.Errorf("推进之后还在用记着的：%v %v", at, found)
	}
}
