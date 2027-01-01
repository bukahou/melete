package account

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/localaccounttest"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

// localTag 本用例独有的用户名前缀；结束时只删带它的行。
func localTag(t *testing.T, db *sqlx.DB) string {
	t.Helper()
	tag := fmt.Sprintf("loc%d-", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM upstream_identities WHERE subject LIKE ?", tag+"%")
		_, _ = db.Exec("DELETE FROM users WHERE username LIKE ?", tag+"%")
	})
	return tag
}

// insertLocal 建一个还没有口令的本地账号。
func insertLocal(ctx context.Context, db *sqlx.DB, username, email string, verified bool) (kernel.UserID, error) {
	id, err := userid.New()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	_, err = db.ExecContext(ctx, `INSERT INTO users (id, username, kind, status, created_at, updated_at, email, email_verified) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		userid.UserID(id), username, KindLocal, StatusActive, now, now, nullIfEmpty(email), verified)
	return kernel.UserID(id), err
}

// 内核的契约用固定的用户名与邮箱（alice、bob……），而测试库是几个包共用的，⛔ 不能清表：
// 给每个子测试的名字都加上它独有的前缀，进去时加、出来时去掉。
type prefixedIdentifiers struct {
	*LocalStore
	prefix string
}

func (p prefixedIdentifiers) FindByIdentifier(ctx context.Context, id localaccount.Identifier) (localaccount.IdentifierOwner, bool, error) {
	id.Value = p.prefix + id.Value
	return p.LocalStore.FindByIdentifier(ctx, id)
}

func (p prefixedIdentifiers) FindUsersByUnverifiedEmail(ctx context.Context, email string) ([]kernel.UserID, error) {
	return p.LocalStore.FindUsersByUnverifiedEmail(ctx, p.prefix+email)
}

func (p prefixedIdentifiers) SaveIdentifier(ctx context.Context, id kernel.UserID, info localaccount.IdentifierInfo) error {
	info.Value = p.prefix + info.Value
	return p.LocalStore.SaveIdentifier(ctx, id, info)
}

func (p prefixedIdentifiers) ListIdentifiers(ctx context.Context, id kernel.UserID) ([]localaccount.IdentifierInfo, error) {
	list, err := p.LocalStore.ListIdentifiers(ctx, id)
	for i := range list {
		list[i].Value = strings.TrimPrefix(list[i].Value, p.prefix)
	}
	return list, err
}

func TestLocalStoreMeetsKernelContractIntegration(t *testing.T) {
	db := testDB(t)
	fixture := func(t *testing.T) (prefixedIdentifiers, func(context.Context, string, string, bool) (kernel.UserID, error)) {
		store := prefixedIdentifiers{NewLocalStore(db), localTag(t, db)}
		return store, func(ctx context.Context, username, email string, verified bool) (kernel.UserID, error) {
			if email != "" {
				email = store.prefix + email
			}
			return insertLocal(ctx, db, store.prefix+username, email, verified)
		}
	}
	t.Run("只看得见本地账号", func(t *testing.T) {
		localaccounttest.RunLocalView(t, func(t *testing.T) localaccounttest.LocalViewFixture {
			store, seed := fixture(t)
			return localaccounttest.LocalViewFixture{Users: store, Identifiers: store, SeedLocal: seed,
				// 走第三方登录建号的那条路
				SeedThirdParty: func(ctx context.Context, username, email string, verified bool) (kernel.UserID, error) {
					u := &kernel.User{Username: store.prefix + username, Email: store.prefix + email, EmailVerified: verified, Enabled: true}
					err := NewSocialStore(db).CreateUserWithIdentity(ctx, u, &kernel.FederatedIdentity{Provider: "google", Subject: store.prefix + username})
					return u.ID, err
				}}
		})
	})
	t.Run("登录名", func(t *testing.T) {
		localaccounttest.RunIdentifierStore(t, func(t *testing.T) localaccounttest.IdentifierFixture {
			store, seed := fixture(t)
			return localaccounttest.IdentifierFixture{Store: store, Seed: seed}
		})
	})
	t.Run("口令", func(t *testing.T) {
		tag, n := localTag(t, db), 0
		localaccounttest.RunPasswordStore(t, func(t *testing.T) localaccounttest.PasswordFixture {
			return localaccounttest.PasswordFixture{Store: NewLocalStore(db), Seed: func(ctx context.Context) (kernel.UserID, error) {
				n++
				return insertLocal(ctx, db, fmt.Sprintf("%s%d", tag, n), "", false)
			}}
		})
	})
}

// 编号是空串、或不像自己发的：当「没有这个人」，不报错 —— 报错的话，输错用户名会变成「服务出错」。
// 库查不了时则一定要报错，而且空编号也真的查一次：不能把「查不了」说成「没有这个人」。
func TestLocalStoreUnrecognizedIDIntegration(t *testing.T) {
	store := NewLocalStore(testDB(t))
	ctx := context.Background()
	broken, cancel := context.WithCancel(ctx)
	cancel()
	for _, id := range []kernel.UserID{"", " ", "0", "not-a-uuid", "00000000-0000-0000-0000-000000000000", kernel.UserID(newAccountID(t))} {
		if u, err := store.GetLocalUser(ctx, id); u != nil || err != nil {
			t.Errorf("编号 %q 读账号：%v %v", id, u, err)
		}
		if ids, err := store.ListIdentifiers(ctx, id); len(ids) != 0 || err != nil {
			t.Errorf("编号 %q 列登录名：%v %v", id, ids, err)
		}
		if ok, err := store.SavePassword(ctx, id, "", localaccount.PasswordRecord{Hash: "x"}); ok || err != nil {
			t.Errorf("编号 %q 写口令：%v %v", id, ok, err)
		}
		if _, err := store.GetLocalUser(broken, id); err == nil {
			t.Errorf("编号 %q：库查不了却没有报错", id)
		}
		if _, err := store.LoadPassword(broken, id); err == nil {
			t.Errorf("编号 %q 读口令：库查不了却没有报错", id)
		}
	}
	if _, _, err := store.FindByIdentifier(broken, localaccount.Identifier{Kind: localaccount.IdentifierUsername, Value: "nobody"}); err == nil {
		t.Error("按登录名找人：库查不了却没有报错")
	}
}

// 停用、软删的不能用；种类未知的（漏写 kind）看不见。
func TestLocalStoreEnabledIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewLocalStore(db), localTag(t, db), context.Background()
	for label, tc := range map[string]struct {
		kind, status  int
		deleted       bool
		seen, enabled bool
	}{
		"正常": {KindLocal, StatusActive, false, true, true}, "停用": {KindLocal, StatusBanned, false, true, false},
		"状态没写": {KindLocal, StatusUnknown, false, true, false}, "软删": {KindLocal, StatusActive, true, true, false},
		"第三方": {KindThirdParty, StatusActive, false, false, false}, "种类未知": {KindUnknown, StatusActive, false, false, false},
	} {
		id := insertUser(t, db, tag+label, tc.kind, tc.status, tc.deleted)
		u, err := store.GetLocalUser(ctx, kernel.UserID(id))
		if err != nil || (u != nil) != tc.seen || u.Usable() != tc.enabled {
			t.Errorf("%s：%+v %v", label, u, err)
		}
	}
}

// 口令按字节比较，⛔ 不能随列的排序规则不分大小写；没改口令的升级不动修改时刻；修改时刻往下取整。
func TestLocalStorePasswordDetailsIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewLocalStore(db), localTag(t, db), context.Background()
	id, err := insertLocal(ctx, db, tag+"a", "", false)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second).Add(900 * time.Millisecond)
	if ok, err := store.SavePassword(ctx, id, "", localaccount.PasswordRecord{Hash: "$2a$10$AbC", ChangedAt: at}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := store.UpgradePasswordHash(ctx, id, "$2A$10$aBc", "stolen"); ok || err != nil {
		t.Errorf("只差大小写的当成了同一份：%v %v", ok, err)
	}
	if ok, err := store.SavePassword(ctx, id, "$2a$10$ABC", localaccount.PasswordRecord{Hash: "stolen"}); ok || err != nil {
		t.Errorf("只差大小写的当成了同一份：%v %v", ok, err)
	}
	if rec, err := store.LoadPassword(ctx, id); err != nil || rec.Hash != "$2a$10$AbC" || !rec.ChangedAt.Equal(at.Truncate(time.Second)) {
		t.Errorf("%+v %v，修改时刻期望 %v", rec, err, at.Truncate(time.Second))
	}
}

// 登录核对的是哪一份口令：记的是最后一次交出去的那一份；换过、去掉、别人的、没读过，都不是现在这一份。
func TestCheckedPasswordIntegration(t *testing.T) {
	db := testDB(t)
	store, tag := NewLocalStore(db), localTag(t, db)
	id, err := insertLocal(context.Background(), db, tag+"a", "", false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, checked := WatchPassword(context.Background())
	now := func(hash string) *Account { return &Account{ID: string(id), PasswordHash: &hash} }
	if checked.IsCurrent(now("")) || checked.IsCurrent(now("one")) {
		t.Error("没读过口令时，哪一份都不算")
	}
	for _, step := range [][2]string{{"", "one"}, {"one", "two"}} {
		if ok, err := store.SavePassword(ctx, id, step[0], localaccount.PasswordRecord{Hash: step[1]}); !ok || err != nil {
			t.Fatal(ok, err)
		}
		if _, err := store.LoadPassword(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if !checked.IsCurrent(now("two")) {
		t.Error("对照：最后交出去的那一份应当算")
	}
	if checked.IsCurrent(now("one")) || checked.IsCurrent(now("three")) || checked.IsCurrent(&Account{ID: string(id)}) {
		t.Error("换过或去掉之后还算")
	}
	if two := "two"; checked.IsCurrent(&Account{ID: "someone-else", PasswordHash: &two}) {
		t.Error("别人的也算")
	}
}
