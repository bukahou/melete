package account

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/userid"
)

// 建账号：能登录、没有口令、名字照给的存；内部的用户名自己生成，名字与谁一样都建得成。邮箱有人用着的说得出来。
func TestCreateLocalUserIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewLocalStore(db), localTag(t, db), context.Background()
	create := func(name, email string, verified bool) (kernel.UserID, error) {
		return store.CreateLocalUser(ctx, localaccount.NewLocalUser{Username: "ignored", Email: email, EmailVerified: verified, Name: name})
	}
	id, err := create(tag+"a", tag+"a@example.test", true)
	if err != nil {
		t.Fatal(err)
	}
	u, err := store.GetLocalUser(ctx, id)
	if err != nil || !u.Usable() || u.Name != tag+"a" || u.Username != tag+"a" || u.Email != tag+"a@example.test" || !u.EmailVerified {
		t.Errorf("%+v %v", u, err)
	}
	if rec, err := store.LoadPassword(ctx, id); err != nil || rec.Hash != "" {
		t.Errorf("建号时不该有口令：%+v %v", rec, err)
	}
	if u, err := create(tag+"b", "", true); err != nil {
		t.Fatal(err)
	} else if u, _ := store.GetLocalUser(ctx, u); u.EmailVerified {
		t.Errorf("没有邮箱的不能算验证过：%+v", u)
	}
	if _, err := create("", tag+"nameless@example.test", true); err == nil {
		t.Error("没有名字的建成了")
	}

	insertUser(t, db, tag+"social", KindThirdParty, StatusActive, false)
	insertUser(t, db, tag+"gone", KindLocal, StatusActive, true)
	for _, name := range []string{"a", "A", "social", "gone"} { // 用户名有人用着：本地的、只差大小写的、第三方的、软删的
		id, err := create(tag+name, "", false)
		if err != nil {
			t.Errorf("与 %s 同名：%v", name, err)
			continue
		}
		if u, _ := store.GetLocalUser(ctx, id); u.Name != tag+name || !strings.HasPrefix(u.Username, tag+name+"_") {
			t.Errorf("与 %s 同名：%+v", name, u)
		}
	}
	if _, err := create(tag+"c", strings.ToUpper(tag+"a@example.test"), true); localaccount.CodeOf(err) != localaccount.CodeEmailTaken {
		t.Errorf("邮箱有人用：%v", err)
	}
	if _, err := create(tag+"c", tag+"a@example.test", false); err != nil {
		t.Errorf("没验证过的不占位子：%v", err)
	}
	for email, want := range map[string]bool{tag + "a@example.test": true, strings.ToUpper(tag + "a@example.test"): true, tag + "free@example.test": false} {
		if on, err := store.EmailOnFile(ctx, email); on != want || err != nil {
			t.Errorf("%s 有没有账号填着：%v %v", email, on, err)
		}
	}
}

// 许多人同时用同一个名字注册：都建得成，内部的用户名各不相同。
func TestCreateLocalUserWithTheSameNameAtOnceIntegration(t *testing.T) {
	db := testDB(t)
	store, tag := NewLocalStore(db), localTag(t, db)
	failures := make(chan error, 24)
	var wg sync.WaitGroup
	for range cap(failures) {
		wg.Go(func() {
			_, err := store.CreateLocalUser(context.Background(), localaccount.NewLocalUser{Name: tag + "same"})
			failures <- err
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Error(err)
		}
	}
	var n int
	if err := db.Get(&n, "SELECT COUNT(*) FROM users WHERE display_name = ?", tag+"same"); err != nil || n != 24 {
		t.Errorf("建出 %d 个，%v", n, err)
	}
}

// 迁移文件里补名字的那一句：空着的本地账号用用户名，起过名字的、第三方账号不动；再跑一遍什么都不变。
func TestDisplayNameMigrationIntegration(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "db", "migrations", "2026-12-30-local-display-names.sql"))
	if err != nil {
		t.Fatal(err)
	}
	statement := regexp.MustCompile(`(?s)\nUPDATE users SET .*?;\n`).FindString(string(raw))
	if statement == "" {
		t.Fatal("迁移文件里没有补名字的那一句")
	}
	db := testDB(t)
	tag := localTag(t, db)
	statement = strings.TrimSuffix(strings.TrimSpace(statement), ";") + " AND username LIKE ?" // 别的包的测试同时在用这张表
	seed := func(label string, kind int, name any) {
		if _, err := db.Exec("UPDATE users SET display_name = ? WHERE id = ?", name, userid.UserID(insertUser(t, db, tag+label, kind, StatusActive, false))); err != nil {
			t.Fatal(err)
		}
	}
	seed("null", KindLocal, nil)
	seed("empty", KindLocal, "")
	seed("named", KindLocal, "小明")
	seed("social", KindThirdParty, nil)
	seed("unknown", KindUnknown, nil)
	for round, changed := range []int64{2, 0} {
		res, err := db.Exec(statement, tag+"%")
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := res.RowsAffected(); n != changed {
			t.Errorf("第 %d 遍改了 %d 行，期望 %d 行", round+1, n, changed)
		}
		for label, want := range map[string]string{"null": tag + "null", "empty": tag + "empty", "named": "小明", "social": "", "unknown": ""} {
			var got string
			if err := db.Get(&got, "SELECT COALESCE(display_name, '') FROM users WHERE username = ?", tag+label); err != nil || got != want {
				t.Errorf("%s：%q，期望 %q，%v", label, got, want, err)
			}
		}
	}
}

// 没验证过的邮箱不占位子：几个账号可以填着同一个，本人照样能验证它；验证过的只能属于一个人。
func TestOnlyVerifiedEmailIsUniqueIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewLocalStore(db), localTag(t, db), context.Background()
	email := tag + "shared@example.test"
	ids := make([]kernel.UserID, 4)
	for i := range ids {
		var err error
		if ids[i], err = insertLocal(ctx, db, tag+string(rune('a'+i)), email, false); err != nil {
			t.Fatalf("第 %d 个填着同一个没验证的邮箱：%v", i+1, err)
		}
	}
	find := func() (kernel.UserID, bool) {
		owner, found, err := store.FindByIdentifier(ctx, localaccount.Identifier{Kind: localaccount.IdentifierEmail, Value: email})
		if err != nil {
			t.Fatal(err)
		}
		return owner.UserID, found
	}
	if _, found := find(); found {
		t.Error("没验证过的邮箱能用来找人")
	}
	if got, err := store.FindUsersByUnverifiedEmail(ctx, email); err != nil || len(got) != 4 {
		t.Errorf("填着它的有 %d 个，%v", len(got), err)
	}
	verified := localaccount.IdentifierInfo{Kind: localaccount.IdentifierEmail, Value: email, Verified: true}
	if err := store.SaveIdentifier(ctx, ids[1], verified); err != nil {
		t.Fatalf("本人验证它：%v", err)
	}
	if owner, found := find(); !found || owner != ids[1] {
		t.Errorf("找到的是 %v %v", owner, found)
	}
	if err := store.SaveIdentifier(ctx, ids[2], verified); localaccount.CodeOf(err) != localaccount.CodeEmailTaken {
		t.Errorf("第二个人也验证同一个：%v", err)
	}
	if got, _ := store.FindUsersByUnverifiedEmail(ctx, email); len(got) != 3 {
		t.Errorf("验证过的不该还在没验证的里：%d 个", len(got))
	}
	// 直接改库也挡得住
	if _, err := db.Exec("UPDATE users SET email_verified = 1 WHERE id = ?", userid.UserID(ids[3])); err == nil {
		t.Error("同一个验证过的邮箱有了两个账号")
	}
}

// 改名字只动名字，第三方账号改不到。
func TestUpdateLocalProfileIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewLocalStore(db), localTag(t, db), context.Background()
	id, err := insertLocal(ctx, db, tag+"a", "", false)
	if err != nil {
		t.Fatal(err)
	}
	social := insertUser(t, db, tag+"social", KindThirdParty, StatusActive, false)
	name := "新名字"
	for _, target := range []kernel.UserID{id, kernel.UserID(social)} {
		if err := store.UpdateLocalProfile(ctx, target, localaccount.ProfileUpdate{Name: &name}); err != nil {
			t.Fatal(err)
		}
	}
	if u, _ := store.GetLocalUser(ctx, id); u.Name != name || u.Username != tag+"a" {
		t.Errorf("%+v", u)
	}
	if a, err := NewMySQLRepository(db).FindByID(ctx, social); err != nil || a.DisplayName() == name {
		t.Errorf("改到了第三方账号：%+v %v", a, err)
	}
	if err := store.UpdateLocalProfile(ctx, id, localaccount.ProfileUpdate{}); err != nil {
		t.Error(err)
	}
	if u, _ := store.GetLocalUser(ctx, id); u.Name != name {
		t.Error("没给名字的动了它")
	}
}

// 第三方账号经哪个上游登录，两张身份表都看。
func TestUpstreamOfIntegration(t *testing.T) {
	db := testDB(t)
	tag, ctx, repo := localTag(t, db), context.Background(), NewMySQLRepository(db)
	u := &kernel.User{Username: tag + "g", Enabled: true}
	if err := NewSocialStore(db).CreateUserWithIdentity(ctx, u, &kernel.FederatedIdentity{Provider: "google", Subject: tag + "g"}); err != nil {
		t.Fatal(err)
	}
	old, err := repo.EstablishFederated(ctx, "akasha", FederatedProfile{Subject: tag + "k", Display: tag + "k"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DELETE FROM identities WHERE subject LIKE ?", tag+"%") })
	local, err := insertLocal(ctx, db, tag+"a", "", false)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{string(u.ID): "google", old.ID: "akasha", string(local): ""} {
		if got, err := repo.UpstreamOf(ctx, id); got != want || err != nil {
			t.Errorf("%q %v，期望 %q", got, err, want)
		}
	}
}
