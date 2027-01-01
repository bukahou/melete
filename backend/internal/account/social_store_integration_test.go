package account

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/account/accounttest"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

// 第三方账号存储的测试。⛔ 只造、只删带自己标记的行。

// socialTag 一个用例独有的标记：用户名与上游编号都以它开头，结束时按它清掉。
func socialTag(t *testing.T, db *sqlx.DB) string {
	t.Helper()
	tag := fmt.Sprintf("soc%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM upstream_identities WHERE subject LIKE ?`, tag+"%")
		_, _ = db.Exec(`DELETE FROM users WHERE username LIKE ?`, tag+"%")
	})
	return tag
}

// 身份内核对账号存储的契约：写回编号、撞身份与撞稳定键分得开、并发只成一个、上游编号按字节比较、查不到返回空。
func TestSocialStoreMeetsKernelContractIntegration(t *testing.T) {
	db := testDB(t)
	accounttest.Run(t, func(t *testing.T) accounttest.Env {
		return accounttest.Env{Store: NewSocialStore(db), Tag: socialTag(t, db)}
	})
}

func newAccountID(t *testing.T) string {
	t.Helper()
	id, err := userid.New()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// 编号是空串、或不像自己的编号：当「没有这个人」，不报错 —— 报错会让「查无此人」变成「服务出错」。
func TestSocialStoreUnrecognizedIDIsNobodyIntegration(t *testing.T) {
	store := NewSocialStore(testDB(t))
	unknown := newAccountID(t)
	for _, id := range []string{"", " ", "0", "not-a-uuid", "00000000-0000-0000-0000-000000000000", strings.ToUpper(unknown), unknown} {
		if u, err := store.GetUserByID(context.Background(), kernel.UserID(id)); u != nil || err != nil {
			t.Errorf("编号 %q：(%v, %v)，期望 (nil, nil)", id, u, err)
		}
	}
}

// 「查失败」不能当成「没有」：当成没有的话，数据库抖一下，老用户就被当成新人。认不出的编号也要真的查一次。
func TestSocialStoreLookupFailureIsAnErrorIntegration(t *testing.T) {
	store := NewSocialStore(testDB(t))
	broken, cancel := context.WithCancel(context.Background())
	cancel()
	for _, id := range []string{"", "not-a-uuid", newAccountID(t)} {
		if _, err := store.GetUserByID(broken, kernel.UserID(id)); err == nil {
			t.Errorf("编号 %q：库查不了却没有报错", id)
		}
	}
	if _, err := store.GetIdentity(broken, "google", "nobody"); err == nil {
		t.Error("按上游身份找人：库查不了却没有报错")
	}
	if _, err := store.ExistsUsername(broken, "nobody"); err == nil {
		t.Error("用户名有没有人用：库查不了却没有报错")
	}
}

// insertUser 直接插一行账号（绕开被测的存储），造本地账号、软删、停用这些情况。
func insertUser(t *testing.T, db *sqlx.DB, username string, kind, status int, deleted bool) string {
	t.Helper()
	id := newAccountID(t)
	var deletedAt any
	if deleted {
		deletedAt = time.Now().UTC()
	}
	if _, err := db.Exec(`INSERT INTO users (id, username, kind, status, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, UTC_TIMESTAMP(), UTC_TIMESTAMP(), ?)`, userid.UserID(id), username, kind, status, deletedAt); err != nil {
		t.Fatalf("建测试账号：%v", err)
	}
	return id
}

// 只看得见第三方账号。起用户名时例外：会撞唯一约束的行都要算上，包括本地账号与软删的 ——
// 漏查的话，起出来的名字每次都撞，那个人永远登不进来。
func TestSocialStoreSeesOnlyThirdPartyAccountsIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewSocialStore(db), socialTag(t, db), context.Background()
	for label, kind := range map[string]int{"local": KindLocal, "unknown": KindUnknown} {
		id := insertUser(t, db, tag+"-"+label, kind, StatusActive, false)
		if u, err := store.GetUserByID(ctx, kernel.UserID(id)); u != nil || err != nil {
			t.Errorf("%s：(%v, %v)，期望 (nil, nil)", label, u, err)
		}
		if err := store.UpdateProfile(ctx, kernel.UserID(id), kernel.Profile{Name: "被改了"}); err != nil {
			t.Fatal(err)
		}
		var named int
		if err := db.Get(&named, `SELECT COUNT(*) FROM users WHERE id = ? AND display_name IS NOT NULL`, userid.UserID(id)); err != nil || named != 0 {
			t.Errorf("%s：第三方登录改了它的资料（%v）", label, err)
		}
	}
	insertUser(t, db, tag+"-deleted", KindThirdParty, StatusActive, true)
	for _, label := range []string{"-local", "-unknown", "-deleted"} {
		if taken, err := store.ExistsUsername(ctx, tag+label); err != nil || !taken {
			t.Errorf("用户名 %s：(%v, %v)，期望已占用", label, taken, err)
		}
	}
}

// 只有「正常」的能登录；停用、软删、状态不明的都不能。
func TestSocialStoreEnabledIntegration(t *testing.T) {
	db := testDB(t)
	store, tag := NewSocialStore(db), socialTag(t, db)
	for label, tc := range map[string]struct {
		status           int
		deleted, enabled bool
	}{
		"active":   {StatusActive, false, true},
		"inactive": {StatusInactive, false, false},
		"banned":   {StatusBanned, false, false},
		"unknown":  {StatusUnknown, false, false},
		"deleted":  {StatusActive, true, false},
	} {
		id := insertUser(t, db, tag+"-"+label, KindThirdParty, tc.status, tc.deleted)
		u, err := store.GetUserByID(context.Background(), kernel.UserID(id))
		if err != nil || u == nil || u.Enabled != tc.enabled {
			t.Errorf("%s：(%v, %v)，期望 Enabled=%v", label, u, err, tc.enabled)
		}
	}
}

// 稳定键没有时存 NULL：存成空串的话，第二个没有稳定键的账号就撞唯一约束。
func TestSocialStoreMissingInternalIDIsNullIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewSocialStore(db), socialTag(t, db), context.Background()
	for _, label := range []string{"a", "b"} {
		u := &kernel.User{Username: tag + label, Enabled: true}
		if err := store.CreateUserWithIdentity(ctx, u, &kernel.FederatedIdentity{Provider: "google", Subject: tag + label}); err != nil {
			t.Fatalf("第 %s 个没有稳定键的账号：%v", label, err)
		}
		var n int
		if err := db.Get(&n, `SELECT COUNT(*) FROM users WHERE username = ? AND internal_id IS NULL`, u.Username); err != nil || n != 1 {
			t.Errorf("internal_id 不是 NULL（%v）", err)
		}
	}
}

// 上游的邮箱只写 upstream_email：email 是用户向本应用证明过的，找回密码认的就是它。
func TestSocialStoreUpstreamEmailStaysUpstreamIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewSocialStore(db), socialTag(t, db), context.Background()
	u := &kernel.User{Username: tag, Email: tag + "@example.test", EmailVerified: true, Enabled: true}
	if err := store.CreateUserWithIdentity(ctx, u, &kernel.FederatedIdentity{Provider: "google", Subject: tag}); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		var row struct {
			Kind     int     `db:"kind"`
			Email    *string `db:"email"`
			Verified bool    `db:"email_verified"`
			Upstream *string `db:"upstream_email"`
		}
		if err := db.Get(&row, `SELECT kind, email, email_verified, upstream_email FROM users WHERE username = ?`, tag); err != nil {
			t.Fatal(err)
		}
		if row.Kind != KindThirdParty || row.Email != nil || row.Verified || row.Upstream == nil || *row.Upstream != want {
			t.Errorf("种类 %d，email=%v verified=%v upstream=%v；期望只有 upstream_email = %s", row.Kind, row.Email, row.Verified, row.Upstream, want)
		}
	}
	check(u.Email)
	if err := store.UpdateProfile(ctx, u.ID, kernel.Profile{Email: tag + "-new@example.test", EmailVerified: true}); err != nil {
		t.Fatal(err)
	}
	check(tag + "-new@example.test")
}

// 撞唯一约束时，数据库的错误原文里带着撞上的那个值（上游编号、稳定键），而内核会把错误写进日志。
func TestSocialStoreConflictErrorsHideValuesIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewSocialStore(db), socialTag(t, db), context.Background()
	first := &kernel.User{InternalID: tag + "-key", Username: tag, Enabled: true}
	if err := store.CreateUserWithIdentity(ctx, first, &kernel.FederatedIdentity{Provider: "google", Subject: tag}); err != nil {
		t.Fatal(err)
	}
	for label, again := range map[string]struct {
		user    kernel.User
		subject string
	}{
		"撞上游身份": {kernel.User{InternalID: tag + "-key2", Username: tag + "-2"}, tag},
		"撞稳定键":  {kernel.User{InternalID: tag + "-key", Username: tag + "-3"}, tag + "-3"},
		"撞用户名":  {kernel.User{InternalID: tag + "-key4", Username: tag}, tag + "-4"},
	} {
		err := store.CreateUserWithIdentity(ctx, &again.user, &kernel.FederatedIdentity{Provider: "google", Subject: again.subject})
		if err == nil {
			t.Errorf("%s：居然建成了", label)
			continue
		}
		if strings.Contains(err.Error(), tag) {
			t.Errorf("%s：错误里带着撞上的值：%v", label, err)
		}
	}
}

// 先经 akasha、后来改成直连的账号，两张身份表都有行：说的是现在用的那一家。
func TestUpstreamOfPrefersTheDirectOneIntegration(t *testing.T) {
	db := testDB(t)
	tag, ctx := socialTag(t, db), context.Background()
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM identities WHERE subject LIKE ?`, tag+"%") })
	link := func(table, provider, id, subject string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO `+table+` (provider, subject, user_id, created_at) VALUES (?, ?, ?, UTC_TIMESTAMP())`, provider, subject, userid.UserID(id)); err != nil {
			t.Fatal(err)
		}
	}
	for label, c := range map[string]struct{ viaAkasha, direct, want string }{
		"both": {"akasha", "google", "google"}, "akasha": {"akasha", "", "akasha"}, "direct": {"", "google", "google"}, "none": {"", "", ""},
	} {
		id := insertUser(t, db, tag+"-"+label, KindThirdParty, StatusActive, false)
		if c.viaAkasha != "" {
			link("identities", c.viaAkasha, id, tag+"-a-"+label)
		}
		if c.direct != "" {
			link("upstream_identities", c.direct, id, tag+"-d-"+label)
		}
		if got, err := NewMySQLRepository(db).UpstreamOf(ctx, id); err != nil || got != c.want {
			t.Errorf("%s：上游是 %q（%v），期望 %q", label, got, err, c.want)
		}
	}
}
