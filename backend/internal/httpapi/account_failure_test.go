package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/accountadmin"
	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/httplocale"
)

func answer(t *testing.T, err error, flow accountFlow) (*httptest.ResponseRecorder, map[string]any, string) {
	t.Helper()
	return answerIn(t, "", err, flow)
}

// answerIn 请求协商好的语言是 locale 时的回答；空 = 没说。
func answerIn(t *testing.T, locale string, err error, flow accountFlow) (*httptest.ResponseRecorder, map[string]any, string) {
	t.Helper()
	var logs bytes.Buffer
	w := httptest.NewRecorder()
	if werr := accountFailure(httplocale.WithLocale(context.Background(), locale), slog.New(slog.NewTextHandler(&logs, nil)), "op", err, flow).write(w); werr != nil {
		t.Fatal(werr)
	}
	var body map[string]any
	if uerr := json.Unmarshal(w.Body.Bytes(), &body); uerr != nil {
		t.Fatal(uerr)
	}
	return w, body, logs.String()
}

// allCodes 会给的全部原因码：内核的，与本应用自己的两种。
func allCodes() []localaccount.Code {
	return append(localaccount.AllCodes(), credentials.CodeEmailUnchangeable, accountadmin.CodeEmailUnverified)
}

// 每一个错误码，在每一种流程里都有自己的状态码、说法与原因码；已登录的接口不回 401；内部的错误文字不出去、只进日志。
func TestEveryKernelCodeHasAnAnswer(t *testing.T) {
	for _, code := range allCodes() {
		rule, ok := failureRules[code]
		if !ok {
			t.Errorf("%s 没有写怎么回答", code)
			continue
		}
		for _, flow := range allAccountFlows {
			w, body, logs := answer(t, localaccount.NewError(code, "内部细节 secret-table"), flow)
			want := rule.message.zh
			if specific, ok := flowPhrases[flow][code]; ok {
				want = specific.zh
			}
			if w.Code < 400 || body["reason"] != string(code) || body["message"] != want || want == "" {
				t.Errorf("%s（流程 %d）：%d %v", code, flow, w.Code, body)
			}
			if strings.Contains(w.Body.String(), "secret-table") {
				t.Errorf("%s：内部的错误文字给了客户端", code)
			}
			if flow.signedIn() && w.Code == http.StatusUnauthorized {
				t.Errorf("%s：已登录的接口回 401，客户端会当成登录失效、把人登出", code)
			}
			if rule.broken != strings.Contains(logs, "secret-table") {
				t.Errorf("%s：不该出现的才记日志，得到 %q", code, logs)
			}
		}
	}
	if len(failureRules) != len(allCodes()) {
		t.Errorf("写了 %d 种，会给的有 %d 种", len(failureRules), len(allCodes()))
	}
	if w, _, _ := answer(t, localaccount.NewError(localaccount.CodeInvalidCredentials, ""), flowSignIn); w.Code != http.StatusUnauthorized {
		t.Errorf("对照：没登录的接口，口令不对是 401，得到 %d", w.Code)
	}
}

// kana 日文的句子里一定有假名；中文的没有。
var kana = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}]`)

// 每个原因码在每种流程里，中日两种都有话说、而且真的是那种语言；没说语言、说的那种没有写的，都给中文。
func TestEveryAnswerSpeaksBothLanguages(t *testing.T) {
	for _, code := range allCodes() {
		for _, flow := range allAccountFlows {
			said := map[string]string{}
			for _, locale := range []string{"", "zh", "en", "ja"} {
				w, body, _ := answerIn(t, locale, localaccount.NewError(code, ""), flow)
				said[locale], _ = body["message"].(string)
				if body["reason"] != string(code) || w.Code < 400 {
					t.Errorf("%s（流程 %d，%q）：%d %v", code, flow, locale, w.Code, body)
				}
			}
			if said["zh"] == "" || kana.MatchString(said["zh"]) || said[""] != said["zh"] || said["en"] != said["zh"] {
				t.Errorf("%s（流程 %d）中文：%q", code, flow, said)
			}
			if !kana.MatchString(said["ja"]) {
				t.Errorf("%s（流程 %d）日文：%q", code, flow, said["ja"])
			}
		}
	}
	for flow, phrases := range flowPhrases { // 写了却用不到的：多半是码或流程写错了
		for code, p := range phrases {
			if p == failureRules[code].message {
				t.Errorf("流程 %d 的 %s 与通用的说法一样，不用另写", flow, code)
			}
		}
	}
	for label, p := range map[string]phrase{"服务出错": temporarilyUnavailable, "登录失效": signInEnded, "不存在": noSuchThing, "没有这个用户": noSuchUser} {
		if p.zh == "" || kana.MatchString(p.zh) || !kana.MatchString(p.ja) {
			t.Errorf("%s：%+v", label, p)
		}
	}
}

// webWording 网页上的说法，path 是 account 下面的键。
func webWording(t *testing.T, locale string) func(path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "messages", locale+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var messages map[string]any
	if err := json.Unmarshal(raw, &messages); err != nil {
		t.Fatal(err)
	}
	return func(path string) string {
		at := messages["account"]
		for part := range strings.SplitSeq(path, ".") {
			section, _ := at.(map[string]any)
			at = section[part]
		}
		text, ok := at.(string)
		if !ok {
			t.Fatalf("%s 里没有 account.%s", locale, path)
		}
		return text
	}
}

// 同一件事，接口的日文与网页上的是同一句。网页没有单独写、或那一句说的是画面上别处的，列在 onlyHere 里。
func TestJapaneseMatchesTheWebPage(t *testing.T) {
	onPage := webWording(t, "ja")
	general := map[localaccount.Code]string{
		localaccount.CodeInvalidCredentials: "failures.credentials", localaccount.CodeAccountDisabled: "failures.disabled",
		localaccount.CodeAdmissionDenied: "failures.registrationClosed", localaccount.CodeInvalidCode: "failures.code",
		localaccount.CodeEmailTaken:       "failures.emailTakenByOther",
		localaccount.CodePasswordRejected: "problems.unknown", localaccount.CodeInvalidEmail: "failures.email",
		localaccount.CodeMethodNotAllowed: "failures.notAllowed", localaccount.CodeActionRequired: "failures.actionRequired",
		localaccount.CodeDeliveryUnavailable: "failures.mail", localaccount.CodeLookupUnavailable: "failures.unavailable",
		localaccount.CodeMisconfigured:    "failures.unavailable",
		credentials.CodeEmailUnchangeable: "failures.emailUnchangeable", accountadmin.CodeEmailUnverified: "failures.emailUnverified",
	}
	onlyHere := []localaccount.Code{
		localaccount.CodeUsernameTaken, localaccount.CodeInvalidUsername, // 不再给
		localaccount.CodeThrottled, localaccount.CodeReauthRequired, // 下面单独对
		localaccount.CodeInvalidRequest, localaccount.CodeFlowExpired, localaccount.CodeSecondFactorRequired, localaccount.CodeChallengeFailed,
		localaccount.CodeUserNotFound, localaccount.CodeDeliveryFailed, // 网页说笼统的一句
	}
	for _, code := range allCodes() {
		path, same := general[code]
		if same == slices.Contains(onlyHere, code) {
			t.Errorf("%s 要么与网页对得上、要么说明为什么没有", code)
		}
		if same && failureRules[code].message.ja != onPage(path) {
			t.Errorf("%s：接口「%s」，网页「%s」", code, failureRules[code].message.ja, onPage(path))
		}
	}
	for _, c := range []struct {
		flow accountFlow
		code localaccount.Code
		path string
	}{
		{flowRegistration, localaccount.CodeEmailTaken, "failures.emailTaken"}, {flowRegistration, localaccount.CodeInvalidRequest, "failures.name"},
		{flowRename, localaccount.CodeInvalidRequest, "failures.name"}, {flowSetup, localaccount.CodeInvalidCode, "failures.setupCode"},
		{flowReauth, localaccount.CodeInvalidCredentials, "failures.password"},
		{flowAccountCreation, localaccount.CodeMethodNotAllowed, "failures.creationClosed"},
	} {
		if got := flowPhrases[c.flow][c.code].ja; got != onPage(c.path) {
			t.Errorf("流程 %d 的 %s：接口「%s」，网页「%s」", c.flow, c.code, got, onPage(c.path))
		}
	}
	// 网页的这一句里嵌着「多少分钟后」，没说要等多久时用最后一支
	unspecified := regexp.MustCompile(`\{unit, select, .* other \{([^}]*)\}\}`).ReplaceAllString(onPage("failures.throttledSignIn"), "$1")
	if got := failureRules[localaccount.CodeThrottled].message.ja; got != unspecified {
		t.Errorf("太频繁：接口「%s」，网页「%s」", got, unspecified)
	}
	for text, path := range map[string]string{
		failureRules[localaccount.CodeReauthRequired].message.ja:       "failures.reauthRequired",
		flowPhrases[flowRecoveryLink][localaccount.CodeInvalidCode].ja: "recovery.deadTitle",
	} {
		if !strings.Contains(text, onPage(path)) {
			t.Errorf("接口「%s」里没有网页的「%s」", text, onPage(path))
		}
	}
	if signInEnded.ja != onPage("signInMessage.signedOut") {
		t.Errorf("登录失效：%s", signInEnded.ja)
	}
	for _, problem := range localaccount.AllProblems() {
		if got, want := strings.ReplaceAll(problemPhrases[problem].ja, "%d", "{limit}"), onPage("problems."+problem); got != want {
			t.Errorf("%s：接口「%s」，网页「%s」", problem, got, want)
		}
	}
}

// contractText 契约原文；enumOf 里面一个只用来穷举的取值清单。
func contractText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi", "melete.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func enumOf(t *testing.T, contract, schema string) []string {
	t.Helper()
	_, rest, found := strings.Cut(contract, "\n    "+schema+":\n")
	if !found {
		t.Fatalf("契约里没有 %s", schema)
	}
	block := regexp.MustCompile(`(?m)^    \w+:$`).Split(rest, 2)[0]
	_, values, _ := strings.Cut(block, "      enum:")
	values, _, _ = strings.Cut(values, "      x-enum-varnames:")
	out := regexp.MustCompile(`[a-z_]+`).FindAllString(values, -1)
	slices.Sort(out)
	return out
}

// 契约里列着的取值与真的会给的是同一份：客户端照着它穷举「各说什么」，漏一个，那一种就只能说「出了点问题」。
func TestContractListsEveryValue(t *testing.T) {
	contract := contractText(t)
	var codes, blocks []string
	for _, code := range allCodes() {
		codes = append(codes, string(code))
	}
	for _, block := range accountadmin.AllSetupCodeBlocks() {
		blocks = append(blocks, string(block))
	}
	for schema, given := range map[string][]string{
		"AuthFailureReason":   codes,
		"PasswordProblemKind": localaccount.AllProblems(),
		"SetupCodeBlock":      blocks,
		"SignInMethod":        {string(api.SignInMethodPassword), string(api.SignInMethodThirdParty)},
		"ReauthMethod":        {string(api.ReauthMethodPassword), string(api.ReauthMethodThirdParty)},
	} {
		slices.Sort(given)
		if got := enumOf(t, contract, schema); !slices.Equal(got, given) || len(got) == 0 {
			t.Errorf("%s：契约 %v\n实际 %v", schema, got, given)
		}
	}
}

// 账号这一族的回答里没有封闭的枚举：客户端由契约生成的类型遇到没见过的值，会让整个回答读不出来。
// 档位（tier）是全站共用的，不在这一族。
func TestAccountAnswersHaveNoClosedEnums(t *testing.T) {
	open := reflect.TypeFor[string]()
	seen := map[reflect.Type]bool{}
	var walk func(path string, of reflect.Type)
	walk = func(path string, of reflect.Type) {
		switch of.Kind() {
		case reflect.Pointer, reflect.Slice:
			walk(path, of.Elem())
		case reflect.String:
			if of != open && of != reflect.TypeFor[api.Tier]() {
				t.Errorf("%s 是封闭的枚举 %s：写成普通字符串，取值写在说明里", path, of.Name())
			}
		case reflect.Struct:
			if seen[of] || of.PkgPath() != reflect.TypeFor[api.Error]().PkgPath() && of.Name() != "" {
				return
			}
			seen[of] = true
			for i := range of.NumField() {
				walk(path+"."+of.Field(i).Name, of.Field(i).Type)
			}
		}
	}
	for _, answer := range []any{
		api.TokenPair{}, api.AuthFailure{}, api.AccountOptions{}, api.AccountOverview{}, api.AccountName{}, api.PasswordSet{}, api.PasswordChanged{},
		api.EmailChanged{}, api.Reauthenticated{}, api.SessionInfo{}, api.Error{},
		api.AdminUserPage{}, api.AdminUserCreated{}, api.AdminUserDetail{}, api.SetupCodeIssued{}, api.Lockouts{}, api.Unlocked{}, api.MailReport{},
	} {
		walk(reflect.TypeOf(answer).Name(), reflect.TypeOf(answer))
	}
	if !seen[reflect.TypeFor[api.DeviceCredential]()] || !seen[reflect.TypeFor[api.AdminUser]()] || !seen[reflect.TypeFor[api.PasswordProblem]()] {
		t.Error("对照：没有走进里面的类型")
	}
}

// 没打开这一族时每一个接口都是 404，契约里也都写着。
func TestContractDeclaresAccountsOff(t *testing.T) {
	paths := strings.Split(contractText(t), "\ncomponents:")[0]
	family := map[string]bool{}
	for _, p := range PasswordRoutes() {
		family[p] = true
	}
	checked := 0
	for _, block := range regexp.MustCompile(`(?m)^  /`).Split(paths, -1)[1:] {
		path, _, _ := strings.Cut(block, ":")
		if !family["/"+path] {
			continue
		}
		operations := strings.Count(block, "operationId:")
		if declared := strings.Count(block, `"404": { $ref: "#/components/responses/AccountsOff" }`); declared != operations {
			t.Errorf("/%s 有 %d 个接口，写了 %d 个 404", path, operations, declared)
		}
		checked++
	}
	if checked != len(family) {
		t.Errorf("对照：这一族有 %d 个地址，契约里看到 %d 个", len(family), checked)
	}
}

func TestThrottledSaysHowLong(t *testing.T) {
	for wait, want := range map[time.Duration]int{7 * time.Minute: 420, 0: 5, 61500 * time.Millisecond: 62} {
		w, body, _ := answer(t, &localaccount.Error{Code: localaccount.CodeThrottled, RetryAfter: wait}, flowSignIn)
		if w.Code != http.StatusTooManyRequests || body["retryAfter"] != float64(want) || w.Header().Get("Retry-After") != fmt.Sprint(want) {
			t.Errorf("还要等 %v：%d %v，头 %q", wait, w.Code, body, w.Header().Get("Retry-After"))
		}
	}
	if _, body, _ := answer(t, localaccount.NewError(localaccount.CodeInvalidCredentials, ""), flowSignIn); body["retryAfter"] != nil {
		t.Errorf("没被限的不带：%v", body)
	}
}

// 新密码不合规则的每一种都说得出是哪一条：给人看的一句，与给程序的列表；内核新加了一种这里会红。
func TestEveryPasswordProblemIsNamed(t *testing.T) {
	seen := map[string]bool{}
	for _, problem := range localaccount.AllProblems() {
		_, body, _ := answer(t, &localaccount.Error{Code: localaccount.CodePasswordRejected, Problems: []localaccount.PasswordProblem{
			{Field: "password", Problem: problem, Params: map[string]int{"min": 8, "max": 128, "count": 3}},
		}}, flowRecovery)
		message, _ := body["message"].(string)
		listed, _ := body["problems"].([]any)
		if len(listed) != 1 || message == "" || seen[message] || strings.Contains(message, "不符合要求") {
			t.Fatalf("%s：%v", problem, body)
		}
		seen[message] = true
		one := listed[0].(map[string]any)
		want := map[string]any{localaccount.ProblemTooShort: 8.0, localaccount.ProblemTooLong: 128.0}[problem]
		if one["problem"] != problem || one["limit"] != want {
			t.Errorf("%s：%v，期望位数 %v", problem, one, want)
		}
	}
	_, body, _ := answer(t, &localaccount.Error{Code: localaccount.CodePasswordRejected, Problems: []localaccount.PasswordProblem{
		{Problem: localaccount.ProblemTooShort, Params: map[string]int{"min": 8}}, {Problem: localaccount.ProblemSameAsIdentifier},
	}}, flowRegistration)
	if body["message"] != "新密码太短，至少 8 位，不能和名字或邮箱相同" {
		t.Errorf("两条都要说：%v", body["message"])
	}
	_, body, _ = answerIn(t, "ja", &localaccount.Error{Code: localaccount.CodePasswordRejected, Problems: []localaccount.PasswordProblem{
		{Problem: localaccount.ProblemTooShort, Params: map[string]int{"min": 8}}, {Problem: localaccount.ProblemSameAsIdentifier},
	}}, flowRegistration)
	if body["message"] != "このパスワードは使えません。短すぎます。8 文字以上にしてください。名前やメールアドレスと同じものは使えません" {
		t.Errorf("日文两条都要说：%v", body["message"])
	}
	if _, body, _ := answer(t, localaccount.NewError(localaccount.CodeInvalidCode, ""), flowRecovery); body["problems"] != nil || body["reauthMethod"] != nil {
		t.Errorf("别的原因不带：%v", body)
	}
}

// 要先确认本人的，说得出怎么确认。
func TestReauthRequiredSaysHow(t *testing.T) {
	if w, body, _ := answer(t, localaccount.NewError(localaccount.CodeReauthRequired, ""), flowEmailChange); w.Code != http.StatusForbidden || body["reauthMethod"] != "password" {
		t.Errorf("%d %v", w.Code, body)
	}
}

// 不是内核报的错（库断了之类）按服务出错回，原文只进日志。
func TestUnknownErrorIsMasked(t *testing.T) {
	w, body, logs := answer(t, errors.New("dial tcp 10.0.0.1"), flowSignIn)
	if w.Code != http.StatusInternalServerError || strings.Contains(fmt.Sprint(body), "10.0.0.1") || !strings.Contains(logs, "10.0.0.1") {
		t.Errorf("%d %v，日志 %q", w.Code, body, logs)
	}
}

// 处理函数返回的错误（500）也不带原文。
type brokenServer struct{ api.StrictServerInterface }

func (brokenServer) Logout(context.Context, api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	return nil, errors.New("Error 1146: Table 'x.user_sessions' doesn't exist")
}

func TestInternalErrorIsMasked(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/auth/logout", strings.NewReader(`{"refreshToken":"x"}`))
	newStrictHandler(brokenServer{}).Logout(w, r)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "user_sessions") || !strings.Contains(w.Body.String(), `"message":"`+temporarilyUnavailable.zh) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/auth/logout", strings.NewReader(`{"refreshToken":"x"}`))
	newStrictHandler(brokenServer{}).Logout(w, r.WithContext(httplocale.WithLocale(r.Context(), "ja")))
	if !strings.Contains(w.Body.String(), `"message":"`+temporarilyUnavailable.ja) {
		t.Errorf("日文：%s", w.Body)
	}
}

// 契约里要登录的接口都不声明 401：对客户端来说 401 只有一个意思 —— 访问令牌失效了，去续期。
func TestSignedInOperationsDoNotDeclare401(t *testing.T) {
	paths := strings.Split(contractText(t), "\ncomponents:")[0]
	operations := regexp.MustCompile(`(?m)^    (get|post|put|delete|patch):$`).Split(paths, -1)
	public, signedIn := 0, 0
	for _, operation := range operations[1:] {
		id := regexp.MustCompile(`operationId: (\w+)`).FindStringSubmatch(operation)
		if id == nil {
			t.Fatalf("有一个接口没有 operationId：%.80s", operation)
		}
		declares := strings.Contains(operation, `"401":`)
		if strings.Contains(operation, "security: []") {
			public++
			continue
		}
		signedIn++
		if declares {
			t.Errorf("%s 要登录，却声明了 401", id[1])
		}
	}
	if public < 3 || signedIn < 10 {
		t.Fatalf("对照：认出 %d 个不用登录的、%d 个要登录的", public, signedIn)
	}
}
