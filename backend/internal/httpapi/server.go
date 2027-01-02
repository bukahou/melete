// Package httpapi 实现 OpenAPI 契约生成的服务端接口。
//
// 它只依赖各领域的 Service **接口**，不依赖 Repository 或具体 SQL ——
// 依赖方向单向：接口适配层 → 领域服务，不反向。
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/access"
	"github.com/bukahou/melete/backend/internal/accountadmin"
	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/glossary"
	"github.com/bukahou/melete/backend/internal/httpauth"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/lesson"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/userid"
)

// Server 实现 api.StrictServerInterface。
type Server struct {
	banks     bank.Service
	questions question.Service
	studies   study.Service
	glossary  glossary.Service
	currency  currency.Service
	lessons   lesson.Service
	// access 决定「谁能看哪个题库、谁能改谁的档位」（P9 #27）。所有题库相关端点第一步都经过它（见 access.go）。
	access access.Service
	// auth 是登录与会话的唯一入口
	auth *auth.Service
	// credentials 邮箱 + 密码账号自己能做的事
	credentials *credentials.Service
	// accountAdmin 管理员管邮箱 + 密码的账号
	accountAdmin *accountadmin.Service
	log          *slog.Logger
}

func NewServer(
	banks bank.Service, questions question.Service, studies study.Service, glossarySvc glossary.Service,
	currencySvc currency.Service, lessonSvc lesson.Service,
	accessSvc access.Service, authSvc *auth.Service, credentialsSvc *credentials.Service,
	adminSvc *accountadmin.Service, log *slog.Logger,
) *Server {
	return &Server{
		banks: banks, questions: questions, studies: studies, glossary: glossarySvc, currency: currencySvc, lessons: lessonSvc, access: accessSvc,
		auth: authSvc, credentials: credentialsSvc, accountAdmin: adminSvc, log: log,
	}
}

var _ api.StrictServerInterface = (*Server)(nil)

func notFound(msg string) api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{Message: msg}
}

// fail 记录内部错误并向上抛。
// 错误细节只进日志，不返回给客户端 —— 避免泄漏 SQL 结构。
func (s *Server) fail(op string, err error) error {
	s.log.Error("请求处理失败", "op", op, "err", err)
	return err
}

func (s *Server) ListBanks(ctx context.Context, _ api.ListBanksRequestObject) (api.ListBanksResponseObject, error) {
	_, scope, err := s.viewer(ctx, "ListBanks")
	if err != nil {
		return nil, err
	}
	banks, err := s.banks.ListBanks(ctx)
	if err != nil {
		return nil, s.fail("ListBanks", err)
	}
	out := make(api.ListBanks200JSONResponse, 0, len(banks))
	for _, b := range banks {
		if scope.Allows(b.Visibility) {
			out = append(out, toAPIBank(b))
		}
	}
	return out, nil
}

func (s *Server) GetBank(ctx context.Context, req api.GetBankRequestObject) (api.GetBankResponseObject, error) {
	_, scope, err := s.viewer(ctx, "GetBank")
	if err != nil {
		return nil, err
	}
	b, stats, err := s.banks.GetBankDetail(ctx, req.Slug)
	if err == nil && !scope.Allows(b.Visibility) {
		err = bank.ErrNotFound
	}
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetBank404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("GetBank", err)
	}
	return api.GetBank200JSONResponse(toAPIBankDetail(b, stats)), nil
}

func (s *Server) ListBankTags(ctx context.Context, req api.ListBankTagsRequestObject) (api.ListBankTagsResponseObject, error) {
	_, scope, err := s.viewer(ctx, "ListBankTags")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.ListBankTags404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	} else if err != nil {
		return nil, s.fail("ListBankTags.bank", err)
	}
	tagType := ""
	if req.Params.Type != nil {
		tagType = string(*req.Params.Type)
	}
	tags, err := s.banks.ListTags(ctx, req.Slug, tagType)
	if errors.Is(err, bank.ErrNotFound) {
		return api.ListBankTags404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("ListBankTags", err)
	}
	out := make(api.ListBankTags200JSONResponse, 0, len(tags))
	for _, t := range tags {
		out = append(out, toAPIBankTag(t, httplocale.RequestLocale(ctx)))
	}
	if err := attachCovers(out, b.Meta); err != nil {
		return nil, s.fail("ListBankTags.covers", err)
	}
	return out, nil
}

func (s *Server) ListQuestions(ctx context.Context, req api.ListQuestionsRequestObject) (api.ListQuestionsResponseObject, error) {
	_, scope, err := s.viewer(ctx, "ListQuestions")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.ListQuestions404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("ListQuestions.bank", err)
	}

	p := req.Params
	// 账号来自已验签的会话 JWT，不是请求参数 —— 无从伪造
	f := drillQuery{
		Tag: deref(p.Tag), AnyTag: deref(p.AnyTag), WithinTag: deref(p.WithinTag), Term: deref(p.Term),
		Contested: deref(p.Contested), Bookmarked: deref(p.Bookmarked),
		Mode: string(deref(p.Mode)), Session: p.Session,
		NoFrom: deref(p.NoFrom), NoTo: deref(p.NoTo), Seed: p.Seed, Take: deref(p.Take), RetiredItem: deref(p.RetiredItem),
		Lesson: deref(p.Lesson), Featured: deref(p.Featured),
	}.filter(accountOf(ctx))
	f.OnlyEnriched = deref(p.Enriched)
	f.Limit, f.Offset = deref(p.Limit), deref(p.Offset)
	// ⭐ 请求的语言就是题库源语言时不查 i18n 表 —— 那张表里本来就没有源语言的行，
	// 查了必然全部 COALESCE 回退。省的不是那一次 join，是「localized 恒为 false」
	// 这个会让界面到处标注「暂无译文」的假信号。
	if l := httplocale.RequestLocale(ctx); l != "" && l != b.Locale {
		f.Locale = l
	}

	page, err := s.questions.ListQuestions(ctx, b.ID, f)
	if errors.Is(err, question.ErrModeNeedsAccount) {
		return api.ListQuestions404JSONResponse{NotFoundJSONResponse: notFound(err.Error())}, nil
	}
	if err != nil {
		return nil, s.fail("ListQuestions", err)
	}
	items := make([]api.QuestionSummary, 0, len(page.Items))
	for _, q := range page.Items {
		items = append(items, toAPISummary(q))
	}
	return api.ListQuestions200JSONResponse{
		Items: items, Total: page.Total, Limit: page.Limit, Offset: page.Offset,
	}, nil
}

// SummarizeQuestions 是一个题目集合的本轮小结（P9 #19）。过滤条件与 ListQuestions 同一套。
func (s *Server) SummarizeQuestions(ctx context.Context, req api.SummarizeQuestionsRequestObject) (api.SummarizeQuestionsResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "SummarizeQuestions")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.SummarizeQuestions404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("SummarizeQuestions.bank", err)
	}
	p := req.Params
	f := drillQuery{
		Tag: deref(p.Tag), AnyTag: deref(p.AnyTag), WithinTag: deref(p.WithinTag), Term: deref(p.Term),
		Contested: deref(p.Contested), Bookmarked: deref(p.Bookmarked),
		Mode: string(deref(p.Mode)), Session: p.Session,
		NoFrom: deref(p.NoFrom), NoTo: deref(p.NoTo), Seed: p.Seed, Take: deref(p.Take), RetiredItem: deref(p.RetiredItem),
		Lesson: deref(p.Lesson), Featured: deref(p.Featured),
	}.filter(accountID)
	sum, err := s.questions.SummarizeSet(ctx, b.ID, f)
	if err != nil {
		return nil, s.fail("SummarizeQuestions", err)
	}
	return api.SummarizeQuestions200JSONResponse{Total: sum.Total, Answered: sum.Answered, Correct: sum.Correct, Wrong: sum.Wrong}, nil
}

func (s *Server) GetQuestion(ctx context.Context, req api.GetQuestionRequestObject) (api.GetQuestionResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetQuestion")
	if err != nil {
		return nil, err
	}
	// ⚠️ 路径里没有题库名：先按题目编号查它所属题库能不能看，再取题目（P9 #27）
	if ok, err := s.questionVisible(ctx, scope, req.Id); err != nil {
		return nil, s.fail("GetQuestion.access", err)
	} else if !ok {
		return api.GetQuestion404JSONResponse{NotFoundJSONResponse: notFound("题目不存在")}, nil
	}
	// 这里【不】比对题库源语言：拿到 bank 要多一次查询，而多余的 join 是
	// 主键等值查找，比那次查询更便宜。回退语义两边一致，界面据 localized 判断。
	d, err := s.questions.GetQuestion(ctx, req.Id, httplocale.RequestLocale(ctx))
	if errors.Is(err, question.ErrNotFound) {
		return api.GetQuestion404JSONResponse{NotFoundJSONResponse: notFound("题目不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetQuestion", err)
	}
	out := toAPIDetail(d, httplocale.RequestLocale(ctx))
	if req.Params.Mine == nil || *req.Params.Mine {
		mine, err := s.studies.LoadQuestionState(ctx, accountID, d.ID)
		if err != nil {
			return nil, s.fail("GetQuestion.bookmark", err)
		}
		out.Bookmarked = &mine.Bookmarked
	}
	if out.Currency, err = s.questionCurrency(ctx, d.ID); err != nil {
		return nil, s.fail("GetQuestion.currency", err)
	}
	if out.Lessons, err = s.questionLessons(ctx, d.ID); err != nil {
		return nil, s.fail("GetQuestion.lessons", err)
	}
	b, err := s.banks.FindBank(ctx, d.BankSlug)
	if err != nil {
		return nil, s.fail("GetQuestion.bank", err)
	}
	if err := attachCovers(out.Tags, b.Meta); err != nil {
		return nil, s.fail("GetQuestion.covers", err)
	}
	return api.GetQuestion200JSONResponse(out), nil
}

// GetMyQuestionState 一道题上只属于本人的东西。题目本身可以缓存，这些不行，所以分开取。
func (s *Server) GetMyQuestionState(ctx context.Context, req api.GetMyQuestionStateRequestObject) (api.GetMyQuestionStateResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyQuestionState")
	if err != nil {
		return nil, err
	}
	if ok, err := s.questionVisible(ctx, scope, req.QuestionId); err != nil {
		return nil, s.fail("GetMyQuestionState.access", err)
	} else if !ok {
		return api.GetMyQuestionState404JSONResponse{NotFoundJSONResponse: notFound("题目不存在")}, nil
	}
	mine, err := s.studies.LoadQuestionState(ctx, accountID, req.QuestionId)
	if err != nil {
		return nil, s.fail("GetMyQuestionState", err)
	}
	return api.GetMyQuestionState200JSONResponse{Bookmarked: mine.Bookmarked, LastCorrect: mine.LastCorrect}, nil
}

// AddBookmark / RemoveBookmark：收藏是「答题时不懂、靠猜」的自选标记（P9 #20）。两个方向都幂等。
func (s *Server) AddBookmark(ctx context.Context, req api.AddBookmarkRequestObject) (api.AddBookmarkResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "AddBookmark")
	if err != nil {
		return nil, err
	}
	if ok, err := s.questionVisible(ctx, scope, req.QuestionId); err != nil {
		return nil, s.fail("AddBookmark.access", err)
	} else if !ok {
		return api.AddBookmark404JSONResponse{NotFoundJSONResponse: notFound("题目不存在")}, nil
	}
	err = s.studies.SetBookmark(ctx, accountID, req.QuestionId, true)
	if errors.Is(err, study.ErrQuestionNotFound) {
		return api.AddBookmark404JSONResponse{NotFoundJSONResponse: notFound("题目不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("AddBookmark", err)
	}
	return api.AddBookmark204Response{}, nil
}

func (s *Server) RemoveBookmark(ctx context.Context, req api.RemoveBookmarkRequestObject) (api.RemoveBookmarkResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "RemoveBookmark")
	if err != nil {
		return nil, err
	}
	if ok, err := s.questionVisible(ctx, scope, req.QuestionId); err != nil {
		return nil, s.fail("RemoveBookmark.access", err)
	} else if !ok {
		return api.RemoveBookmark404JSONResponse{NotFoundJSONResponse: notFound("题目不存在")}, nil
	}
	if err := s.studies.SetBookmark(ctx, accountID, req.QuestionId, false); err != nil {
		return nil, s.fail("RemoveBookmark", err)
	}
	return api.RemoveBookmark204Response{}, nil
}

// PasswordLogin 密码登录。没成功的各种回答见 account_failure.go。
func (s *Server) PasswordLogin(ctx context.Context, req api.PasswordLoginRequestObject) (api.PasswordLoginResponseObject, error) {
	pair, err := s.auth.Login(ctx, auth.PasswordLogin{
		Email: firstGiven(req.Body.Email, req.Body.Username), Password: req.Body.Password,
		Device:     localaccount.DeviceCredentials(deref(req.Body.DeviceCredential)),
		DeviceInfo: deref(req.Body.DeviceInfo), ClientIP: clientsource.AddressFrom(ctx),
	})
	if err != nil {
		return s.notDone(ctx, "PasswordLogin", err, flowSignIn), nil
	}
	return api.PasswordLogin200JSONResponse(toTokenPair(pair)), nil
}

func (s *Server) RefreshToken(ctx context.Context, req api.RefreshTokenRequestObject) (api.RefreshTokenResponseObject, error) {
	pair, err := s.auth.Refresh(ctx, req.Body.RefreshToken)
	// 重放、已登出、账号停用、改过口令，只有一种回应。⛔ 区分它们等于把内部状态透给偷令牌的人。
	if errors.Is(err, auth.ErrRevoked) {
		return api.RefreshToken401JSONResponse{Message: "会话已失效，请重新登录"}, nil
	}
	if err != nil {
		return nil, s.fail("RefreshToken", err)
	}
	return api.RefreshToken200JSONResponse(toTokenPair(pair)), nil
}

func (s *Server) Logout(ctx context.Context, req api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	if err := s.auth.Logout(ctx, req.Body.RefreshToken); err != nil {
		return nil, s.fail("Logout", err)
	}
	return api.Logout204Response{}, nil
}

func toTokenPair(p *auth.Pair) api.TokenPair {
	return api.TokenPair{
		AccessToken:  p.AccessToken,
		RefreshToken: p.RefreshToken,
		ExpiresIn:    p.ExpiresIn,
		AccountId:    p.AccountID,
		Display:      p.Display,
		Device:       toDeviceCredential(p.Device),
	}
}

func (s *Server) RecordAttempt(ctx context.Context, req api.RecordAttemptRequestObject) (api.RecordAttemptResponseObject, error) {
	// ⭐ 与其它端点一样走 requireAccount —— 它是 HTTP 层到业务层
	// 唯一的账号 id 转换点。⛔ 这里曾经自己取一次 AccountID，
	// 于是它是唯一一处绕过那个转换点的地方。
	accountID, scope, err := s.viewer(ctx, "RecordAttempt")
	if err != nil {
		return nil, err
	}
	// ⚠️ 先查再写：看不到的题库 ⛔ 不得落一条作答（P9 #27）
	if ok, err := s.questionVisible(ctx, scope, req.Body.QuestionId); err != nil {
		return nil, s.fail("RecordAttempt.access", err)
	} else if !ok {
		return api.RecordAttempt404JSONResponse{NotFoundJSONResponse: notFound("题目不存在")}, nil
	}
	var contextJSON *string
	if req.Body.Context != nil {
		b, err := json.Marshal(req.Body.Context)
		if err != nil {
			return nil, s.fail("RecordAttempt.context", err)
		}
		str := string(b)
		contextJSON = &str
	}
	res, err := s.studies.RecordAttempt(ctx, study.Attempt{
		AccountID:  accountID,
		QuestionID: req.Body.QuestionId,
		Chosen:     req.Body.Chosen,
		Rating:     req.Body.Rating,
		DurationMs: req.Body.DurationMs,
		Context:    contextJSON,
	})
	if err != nil {
		return nil, s.fail("RecordAttempt", err)
	}
	out := api.RecordAttempt200JSONResponse{Correct: res.Correct, AttemptId: &res.AttemptID}
	if res.Reference != nil {
		out.Reference = toAPIReference(res.Reference)
	}
	out.Schedule = toAPISchedule(res)
	return out, nil
}

// RateAttempt 给一条已记录的作答补上自评。
//
// ⭐ 这是「揭晓即记录」拆出来的第二步：作答已经在 RecordAttempt 落库了，
// 这里只补 rating 并据此排 FSRS 卡片。⛔ 不再有「不评分就什么都不存」。
func (s *Server) RateAttempt(ctx context.Context, req api.RateAttemptRequestObject) (api.RateAttemptResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "RateAttempt")
	if err != nil {
		return nil, err
	}
	if ok, err := s.attemptVisible(ctx, scope, req.Id); err != nil {
		return nil, s.fail("RateAttempt.access", err)
	} else if !ok {
		return api.RateAttempt404JSONResponse{NotFoundJSONResponse: notFound("作答记录不存在")}, nil
	}
	res, err := s.studies.RateAttempt(ctx, accountID, req.Id, req.Body.Rating)
	if err != nil {
		// ⚠️ 不存在与不属于本账号合并成同一个 404（见 study.ErrAttemptNotFound）——
		// 区分开就等于确认「这个 id 存在，只是不是你的」。
		if errors.Is(err, study.ErrAttemptNotFound) {
			return api.RateAttempt404JSONResponse{NotFoundJSONResponse: notFound("作答记录不存在")}, nil
		}
		return nil, s.fail("RateAttempt", err)
	}
	out := api.RateAttempt200JSONResponse{Correct: res.Correct, AttemptId: &res.AttemptID}
	if res.Reference != nil {
		out.Reference = toAPIReference(res.Reference)
	}
	out.Schedule = toAPISchedule(res)
	return out, nil
}

// ---- 个人统计（/me/*）----

// requireAccount 是三个个人统计端点的共同前置。
// 中间件已挡住无 token 的请求，这里拿不到即为路由配置错误。
// ⭐ 返回 userid.UserID 而不是 string —— 这是 HTTP 层与业务层之间
// 【唯一】的账号 id 转换点。
//
// ⚠️ 类型不同不是形式主义：study/question 的函数只收 userid.UserID，
// 所以「把一个普通 string 当账号 id 传进去」是编译错误，
// ⛔ 而不是一次静默的空结果（BINARY(16) 列拿字符串比对，匹配不到任何行，
// 界面上看起来就是「你还没有作答」——完全正常的样子）。
func (s *Server) requireAccount(ctx context.Context, op string) (userid.UserID, error) {
	id, ok := httpauth.AccountID(ctx)
	if !ok {
		return "", s.fail(op, errors.New("上下文缺少已认证账号"))
	}
	return userid.UserID(id), nil
}

func (s *Server) GetMyProgress(ctx context.Context, req api.GetMyProgressRequestObject) (api.GetMyProgressResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyProgress")
	if err != nil {
		return nil, err
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetMyProgress404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyProgress.banks", err)
	}
	p, err := s.studies.LoadProgress(ctx, accountID, slug)
	if err != nil {
		return nil, s.fail("GetMyProgress", err)
	}
	out := api.GetMyProgress200JSONResponse{
		BankSlug: p.BankSlug, QuestionCount: p.QuestionCount, SeenCount: p.SeenCount, UnseenCount: p.UnseenCount(),
		CorrectCount: p.CorrectCount, WrongCount: p.WrongCount,
		UnsureCount: p.UnsureCount, AttemptCount: p.AttemptCount,
		AttemptCorrectCount: p.AttemptCorrectCount,
		DueCount:            p.DueCount,
		Recent:              toAPIRecentAccuracy(p.Recent),
		Estimate:            toAPIScoreEstimate(p.Estimate),
		PassGrade:           toAPIPassGrade(p.PassGrade),
	}
	if p.LastActiveAt.Valid {
		t := p.LastActiveAt.Time
		out.LastActiveAt = &t
	}
	return out, nil
}

func (s *Server) GetMyTagStats(ctx context.Context, req api.GetMyTagStatsRequestObject) (api.GetMyTagStatsResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyTagStats")
	if err != nil {
		return nil, err
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetMyTagStats404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyTagStats.banks", err)
	}
	minAttempts := 3
	if req.Params.MinAttempts != nil {
		minAttempts = *req.Params.MinAttempts
	}
	stats, err := s.studies.LoadTagStats(ctx, accountID, slug, string(req.Params.Type), minAttempts)
	if err != nil {
		return nil, s.fail("GetMyTagStats", err)
	}
	covers, err := s.topicCovers(ctx, slug)
	if err != nil {
		return nil, s.fail("GetMyTagStats.covers", err)
	}
	out := make(api.GetMyTagStats200JSONResponse, 0, len(stats))
	for _, st := range stats {
		// 名字与 Tag 同一个构造处，口径一致
		tag := toAPITag(st.TagID, st.Type, st.Value, nullableText(st.I18n), httplocale.RequestLocale(ctx))
		var cover *api.TopicCover
		if c, ok := covers[st.Value]; ok && tag.Type == api.TagTypeTopic {
			cover = toAPICover(&c)
		}
		out = append(out, api.TagStat{
			TagId: st.TagID, Type: api.TagStatType(st.Type), Value: st.Value,
			Name: tag.Name, Localized: tag.Localized, I18n: tag.I18n,
			QuestionCount: st.Questions, Total: st.Total, Correct: st.Correct, Wrong: st.Wrong, Rate: st.Rate(),
			Grade: toAPIGrade(st.Grade), Cover: cover,
		})
	}
	return out, nil
}

func (s *Server) GetMyActivity(ctx context.Context, req api.GetMyActivityRequestObject) (api.GetMyActivityResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyActivity")
	if err != nil {
		return nil, err
	}
	r := study.DefaultActivityRange
	if req.Params.Range != nil {
		r = study.ActivityRange(*req.Params.Range)
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetMyActivity404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyActivity.banks", err)
	}
	act, err := s.studies.LoadActivity(ctx, accountID, slug, r)
	if errors.Is(err, study.ErrUnknownRange) {
		return api.GetMyActivity400JSONResponse{Message: "range 只能是 7d / 30d / 90d / all"}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyActivity", err)
	}
	return api.GetMyActivity200JSONResponse(toAPIActivity(act)), nil
}

// currentBank 解析可选的 bank 参数：显式给了就用（看不到 ⇒ bank.ErrNotFound）；
// 缺省 = 这个账号的当前题库（与 GET /me/bank 同一套 chosen → recent 规则，只考虑看得到的题库）；
// 都没有才退到第一个看得到的题库（P9 #27：被降级后落到公开题库）。
func (s *Server) currentBank(ctx context.Context, accountID userid.UserID, scope access.Scope, explicit *string) (string, error) {
	if explicit != nil && *explicit != "" {
		b, err := s.visibleBank(ctx, scope, *explicit)
		if err != nil {
			return "", err
		}
		return b.Slug, nil
	}
	cur, err := s.studies.LoadCurrentBank(ctx, accountID, scope)
	if err != nil {
		return "", err
	}
	if cur.Source != study.CurrentBankNone {
		return cur.Slug, nil
	}
	banks, err := s.banks.ListBanks(ctx)
	if err != nil {
		return "", err
	}
	for _, b := range banks {
		if scope.Allows(b.Visibility) {
			return b.Slug, nil
		}
	}
	return "", bank.ErrNotFound
}

func (s *Server) GetMyBank(ctx context.Context, _ api.GetMyBankRequestObject) (api.GetMyBankResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyBank")
	if err != nil {
		return nil, err
	}
	cur, err := s.studies.LoadCurrentBank(ctx, accountID, scope)
	if err != nil {
		return nil, s.fail("GetMyBank", err)
	}
	out := api.GetMyBank200JSONResponse{Source: api.CurrentBankSource(cur.Source)}
	if cur.Source != study.CurrentBankNone {
		out.BankSlug = &cur.Slug
	}
	return out, nil
}

func (s *Server) ChooseMyBank(ctx context.Context, req api.ChooseMyBankRequestObject) (api.ChooseMyBankResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "ChooseMyBank")
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return api.ChooseMyBank404JSONResponse{NotFoundJSONResponse: notFound("缺少 bankSlug")}, nil
	}
	err = s.studies.ChooseCurrentBank(ctx, accountID, scope, req.Body.BankSlug)
	if errors.Is(err, study.ErrNotFound) {
		return api.ChooseMyBank404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Body.BankSlug)}, nil
	}
	if err != nil {
		return nil, s.fail("ChooseMyBank", err)
	}
	return api.ChooseMyBank204Response{}, nil
}

func (s *Server) GetMyResume(ctx context.Context, req api.GetMyResumeRequestObject) (api.GetMyResumeResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyResume")
	if err != nil {
		return nil, err
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetMyResume404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyResume.banks", err)
	}
	r, err := s.studies.LoadResume(ctx, accountID, slug)
	if err != nil {
		return nil, s.fail("GetMyResume", err)
	}
	out := toAPIResume(r, httplocale.RequestLocale(ctx))
	if out.Cursor, err = s.loadCursor(ctx, accountID, slug); err != nil {
		return nil, s.fail("GetMyResume.cursor", err)
	}
	return api.GetMyResume200JSONResponse(out), nil
}

func (s *Server) GetMyOverview(ctx context.Context, _ api.GetMyOverviewRequestObject) (api.GetMyOverviewResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyOverview")
	if err != nil {
		return nil, err
	}
	o, err := s.studies.LoadOverview(ctx, accountID, scope)
	if err != nil {
		return nil, s.fail("GetMyOverview", err)
	}
	return api.GetMyOverview200JSONResponse{TodayCount: o.TodayCount, StreakDays: o.StreakDays, SeenTotal: o.SeenTotal}, nil
}

func (s *Server) GetMyRecent(ctx context.Context, req api.GetMyRecentRequestObject) (api.GetMyRecentResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyRecent")
	if err != nil {
		return nil, err
	}
	limit := 5
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	sessions, err := s.studies.LoadRecentSessions(ctx, accountID, scope, limit)
	if err != nil {
		return nil, s.fail("GetMyRecent", err)
	}
	out := api.GetMyRecent200JSONResponse{}
	for _, ss := range sessions {
		out = append(out, toAPISession(ss, httplocale.RequestLocale(ctx)))
	}
	return out, nil
}

// ListSessions 我的登录设备。
//
// ⛔ 返回值里没有任何 token / 哈希字段 —— session.Session 本身就不带。
func (s *Server) ListSessions(ctx context.Context, req api.ListSessionsRequestObject) (api.ListSessionsResponseObject, error) {
	accountID, err := s.requireAccount(ctx, "ListSessions")
	if err != nil {
		return nil, err
	}
	// ⭐ 当前会话取自 token 的 sid，用来给界面标出「这一台就是你现在用的」。
	current, _ := httpauth.SessionID(ctx)
	rows, err := s.auth.ListSessions(ctx, string(accountID))
	if err != nil {
		return nil, s.fail("ListSessions", err)
	}
	out := make(api.ListSessions200JSONResponse, 0, len(rows))
	for _, r := range rows {
		item := api.SessionInfo{
			Id: r.ID, CreatedAt: r.CreatedAt, LastActiveAt: r.LastActiveAt,
			ExpiresAt: r.ExpiresAt, Current: r.ID == current,
		}
		if r.DeviceInfo != "" {
			item.DeviceInfo = &r.DeviceInfo
		}
		if r.ClientIP != "" {
			item.ClientIp = &r.ClientIP
		}
		out = append(out, item)
	}
	return out, nil
}

// RevokeOtherSessions 登出其它设备。
func (s *Server) RevokeOtherSessions(ctx context.Context, req api.RevokeOtherSessionsRequestObject) (api.RevokeOtherSessionsResponseObject, error) {
	accountID, err := s.requireAccount(ctx, "RevokeOtherSessions")
	if err != nil {
		return nil, err
	}
	// ⛔ 保留哪一条【只能】来自当前这张票，不接受客户端指定。
	// ⚠️ 票里没有会话编号时返回 409，⛔ 不退化成「登出全部」：那会把自己也踢掉。
	current, ok := httpauth.SessionID(ctx)
	if !ok {
		return api.RevokeOtherSessions409JSONResponse{
			Message: "当前令牌不含会话标识，请重新登录后再试",
		}, nil
	}
	n, err := s.auth.RevokeOtherSessions(ctx, string(accountID), current)
	if err != nil {
		return nil, s.fail("RevokeOtherSessions", err)
	}
	return api.RevokeOtherSessions200JSONResponse{Revoked: n}, nil
}
