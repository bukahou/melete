package account

import (
	"context"
	"strings"
	"testing"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/userid"
)

// 建账号：能登录、没有口令、名字缺省是用户名；撞上唯一约束时说得出是用户名还是邮箱，两种账号与软删的名字都算。
func TestCreateLocalUserIntegration(t *testing.T) {
	db := testDB(t)
	store, tag, ctx := NewLocalStore(db), localTag(t, db), context.Background()
	create := func(name, email string, verified bool, display string) (kernel.UserID, error) {
		return store.CreateLocalUser(ctx, localaccount.NewLocalUser{Username: tag + name, Email: email, EmailVerified: verified, Name: display})
	}
	id, err := create("a", tag+"a@example.test", true, "")
	if err != nil {
		t.Fatal(err)
	}
	u, err := store.GetLocalUser(ctx, id)
	if err != nil || !u.Usable() || u.Name != tag+"a" || u.Email != tag+"a@example.test" || !u.EmailVerified {
		t.Errorf("%+v %v", u, err)
	}
	if rec, err := store.LoadPassword(ctx, id); err != nil || rec.Hash != "" {
		t.Errorf("建号时不该有口令：%+v %v", rec, err)
	}
	named, err := create("b", "", true, "小明")
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := store.GetLocalUser(ctx, named); u.Name != "小明" || u.EmailVerified {
		t.Errorf("没有邮箱的不能算验证过：%+v", u)
	}

	insertUser(t, db, tag+"social", KindThirdParty, StatusActive, false)
	insertUser(t, db, tag+"gone", KindLocal, StatusActive, true)
	for name, email := range map[string]string{"a": "", "A": "", "social": "", "gone": ""} {
		if _, err := create(name, email, true, ""); localaccount.CodeOf(err) != localaccount.CodeUsernameTaken {
			t.Errorf("用户名 %s 有人用：%v", name, err)
		}
		if taken, err := store.UsernameTaken(ctx, tag+name); !taken || err != nil {
			t.Errorf("查 %s：%v %v", name, taken, err)
		}
	}
	if taken, err := store.UsernameTaken(ctx, tag+"free"); taken || err != nil {
		t.Errorf("没人用的：%v %v", taken, err)
	}
	if _, err := create("c", strings.ToUpper(tag+"a@example.test"), true, ""); localaccount.CodeOf(err) != localaccount.CodeEmailTaken {
		t.Errorf("邮箱有人用：%v", err)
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
