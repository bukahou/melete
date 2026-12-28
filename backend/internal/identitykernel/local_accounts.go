package identitykernel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/sqlstore"

	"github.com/bukahou/melete/backend/internal/clientsource"
)

const (
	// hashConcurrency 同时核对几个口令：一次约 19 MiB、占满一个核几十毫秒。Pod 的内存限额要按它留（见部署配置）
	hashConcurrency = 2
	// deviceKeyLabel 从根密钥派生设备凭据的密钥时用的用途标签。⚠️ 改它等于换密钥：登录过的设备都要重新登录一次才又认得
	deviceKeyLabel = "melete/devices"
)

// LocalStore 本地账号的用户表（account.LocalStore）。⛔ 只能看得见用户名 + 密码的账号。
type LocalStore interface {
	localaccount.UserReader
	localaccount.IdentifierStore
	localaccount.PasswordStore
}

// LocalConfig 本地账号入口要的配置。
type LocalConfig struct {
	Store LocalStore
	// DB 放内核自己的表：登录失败与发码的计数、验证码、流程状态、吊销纪元
	DB *sql.DB
	// Revoker 踢会话（会话归本应用管，两种账号同一套）
	Revoker localaccount.SessionRevoker
	// CodeKey 验证码的 HMAC 密钥，至少 16 字节
	CodeKey []byte
	// RootSecret 根密钥，至少 32 字节，与第三方登录同一把；这里只用它派生设备凭据的密钥
	RootSecret string
	// Breach 查新口令有没有出现在泄露库里（PwnedPasswords）；命中只提醒，不拒绝
	Breach localaccount.BreachChecker
	Log    *slog.Logger
}

// PwnedPasswords 查 Have I Been Pwned：只把口令 SHA-1 的前 5 位发出去。查不了时放行并留痕。
func PwnedPasswords() localaccount.BreachChecker { return localaccount.NewPwnedBreachChecker() }

// LocalAccounts 装配好的本地账号入口。
type LocalAccounts struct {
	*localaccount.Accounts
	// Epochs 吊销纪元，直接读库：签令牌时要最新的
	Epochs localaccount.EpochStore
	// Revocations 每个请求核对令牌用，记着几秒内查过的
	Revocations *localaccount.RevocationChecker
}

// NewLocalAccounts 校验配置并装配，不访问网络、不读写数据库（表建没建由 CheckLocalSchema 核对）。
//
// ⛔ 不给内核会话那一块（Sessions）：它只认本地账号，而本应用两种账号共用一套会话。
// 没开注册、没给发信与找回链接：现在没有用到它们的接口。
func NewLocalAccounts(cfg LocalConfig) (*LocalAccounts, error) {
	if cfg.Store == nil || cfg.Revoker == nil || cfg.Breach == nil || cfg.Log == nil {
		return nil, errors.New("本地账号缺少用户表、踢会话的、泄露检查或日志")
	}
	store, err := sqlstore.NewStore(cfg.DB, sqlstore.MySQL)
	if err != nil {
		return nil, fmt.Errorf("装配本地账号的短期状态: %w", err)
	}
	deviceKey, err := localaccount.DeriveKey([]byte(cfg.RootSecret), deviceKeyLabel)
	if err != nil {
		return nil, fmt.Errorf("派生设备凭据的密钥: %w", err)
	}
	epochs := newRevocationEpochs(store)
	events := EventLogger(cfg.Log)
	accounts, err := localaccount.NewAccounts(localaccount.Config{
		Users: cfg.Store, Identifiers: cfg.Store, Passwords: cfg.Store,
		// 都放数据库：没有别的共享存储，而放进程里的话重启就全部作废
		Flows: store, LoginCounters: store, SendCounters: store, Codes: store, LongCodes: store, Epochs: epochs,
		Revoker: cfg.Revoker,
		Policy: localaccount.Policy{
			// 没写的都用内核的缺省：账号连错 10 次、一个来源合计错 50 次之后锁住，锁着时口令对了也不放行
			Identifiers:      []localaccount.IdentifierKind{localaccount.IdentifierUsername, localaccount.IdentifierEmail},
			UsernameRequired: true,
			Password:         localaccount.PasswordPolicy{Breach: cfg.Breach, HashConcurrency: hashConcurrency},
		},
		Keys: localaccount.KeyRing{
			Codes:   localaccount.KeySet{Current: cfg.CodeKey},
			Devices: localaccount.KeySet{Current: deviceKey},
		},
		SourceKey: func(ctx context.Context) string { return clientsource.KeyOf(clientsource.AddressFrom(ctx)) },
		Events:    events,
		Logger:    cfg.Log,
	})
	if err != nil {
		return nil, fmt.Errorf("装配本地账号: %w", err)
	}
	return &LocalAccounts{
		Accounts: accounts, Epochs: epochs,
		Revocations: localaccount.NewRevocationChecker(epochs.recent(),
			localaccount.WithRevocationEvents(events), localaccount.WithRevocationLogger(cfg.Log)),
	}, nil
}

// CheckLocalSchema 核对内核的表建好了、版本够：不够就不该启动，否则要到有人登录时才报错。
func CheckLocalSchema(ctx context.Context, db *sql.DB) error {
	if err := sqlstore.CheckSchema(ctx, db, sqlstore.MySQL); err != nil {
		return fmt.Errorf("身份内核的表没建好（见 db/schema.sql 与 db/migrations）: %w", err)
	}
	return nil
}
