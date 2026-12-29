package httpapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/letters"
)

// 用户名 + 密码账号这一族的回答里给人看的说明，中日各一份。用哪种由请求的 Accept-Language 定，与信是同一个规则。
//
// 日文与网页上同一件事的说法一致（web/src/messages/ja.json 的 account.failures 与 account.problems），有测试逐条对。

// phrase 一句说明。
type phrase struct{ zh, ja string }

func (p phrase) in(ctx context.Context) string {
	if speaksJapanese(ctx) {
		return p.ja
	}
	return p.zh
}

func speaksJapanese(ctx context.Context) bool {
	return letters.LanguageFor(httplocale.RequestLocale(ctx)) == letters.Japanese
}

var (
	temporarilyUnavailable = phrase{"服务暂时不可用，请稍后再试", "サービスを一時的に利用できません。しばらくしてからお試しください"}
	signInEnded            = phrase{"登录已经失效，请重新登录", "ログインが無効になりました。もう一度ログインしてください"}
	unfinishedSignIn       = phrase{"登录还差一步没有完成", "ログインがまだ完了していません"}
	invalidName            = phrase{"名字太长，或里面有不能用的字符", "名前が長すぎるか、使えない文字が含まれています"}
	noSuchThing            = phrase{"不存在", "見つかりません"}
	noSuchUser             = phrase{"用户不存在", "ユーザーが見つかりません"}
)

// flowPhrases 同一个原因码，在某种流程里要说得更具体的。
var flowPhrases = map[accountFlow]map[localaccount.Code]phrase{
	flowRegistration: {
		localaccount.CodeInvalidRequest: invalidName,
		localaccount.CodeEmailTaken: {
			"这个邮箱已经有账号了，直接登录或找回密码", "このメールアドレスにはすでにアカウントがあります。ログインするか、パスワードを再設定してください",
		},
	},
	flowRecoveryLink: {localaccount.CodeInvalidCode: {"链接已经失效，请重新申请", "このリンクは使えません。もう一度メールを送ってください"}},
	flowSetup:        {localaccount.CodeInvalidCode: {"登录名或设定码不对，或设定码已过期", "ログイン名か設定コードが違うか、コードの期限が切れています"}},
	flowRename:       {localaccount.CodeInvalidRequest: invalidName},
	flowReauth:       {localaccount.CodeInvalidCredentials: {"密码不对", "パスワードが違います"}},
	flowEmailChange:  {localaccount.CodeInvalidRequest: {"和现在的邮箱一样", "今のメールアドレスと同じです"}},
	flowAccountCreation: {
		localaccount.CodeInvalidRequest:   invalidName,
		localaccount.CodeMethodNotAllowed: {"这个环境不许新建账号", "この環境ではアカウントを作成できません"},
	},
	flowSetupCode: {localaccount.CodeMethodNotAllowed: {"不能给这个账号发设定码", "このアカウントには設定コードを発行できません"}},
}

// messageFor 一个原因码在一种流程里说什么。
func messageFor(ctx context.Context, code localaccount.Code, flow accountFlow) string {
	if specific, ok := flowPhrases[flow][code]; ok {
		return specific.in(ctx)
	}
	return failureRules[code].message.in(ctx)
}

// problemPhrases 新密码的每一种问题；%d 是位数，没有的不用。
var problemPhrases = map[string]phrase{
	localaccount.ProblemTooShort:          {"太短，至少 %d 位", "短すぎます。%d 文字以上にしてください"},
	localaccount.ProblemTooLong:           {"太长，最多 %d 位", "長すぎます。%d 文字以内にしてください"},
	localaccount.ProblemCommon:            {"太常见了，换一个", "よく使われるパスワードです。別のものにしてください"},
	localaccount.ProblemSameAsIdentifier:  {"不能和用户名或邮箱相同", "ユーザー名やメールアドレスと同じものは使えません"},
	localaccount.ProblemInvalidCharacters: {"里有不能用的字符", "使えない文字が含まれています"},
	localaccount.ProblemSameAsCurrent:     {"不能和现在的一样", "今のパスワードと同じです。別のものにしてください"},
	localaccount.ProblemBreached:          {"在别处泄露过，换一个", "他で漏えいしたパスワードです。別のものにしてください"},
}

// passwordProblemsMessage 把每一条说成一句话：中文连成一句，日文各成一句。
func passwordProblemsMessage(ctx context.Context, problems []localaccount.PasswordProblem) string {
	texts := make([]string, len(problems))
	for i, p := range problems {
		said, ok := problemPhrases[p.Problem]
		if !ok { // 内核新加的：测试会变红
			said = phrase{"不符合要求", "条件を満たしていません"}
		}
		texts[i] = said.in(ctx)
		if limit, counted := problemLimit(p); counted {
			texts[i] = fmt.Sprintf(texts[i], limit)
		}
	}
	if speaksJapanese(ctx) {
		return "このパスワードは使えません。" + strings.Join(texts, "。")
	}
	return "新密码" + strings.Join(texts, "，")
}

// problemLimit 太短、太长的那一种：至少或最多几位。
func problemLimit(p localaccount.PasswordProblem) (limit int, counted bool) {
	switch p.Problem {
	case localaccount.ProblemTooShort:
		return p.Params["min"], true
	case localaccount.ProblemTooLong:
		return p.Params["max"], true
	default:
		return 0, false
	}
}
