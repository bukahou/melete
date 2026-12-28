package httpapi

// 用户名 + 密码账号这一族的地址（相对 API 根路径）。
const (
	// PasswordLoginPath 密码登录
	PasswordLoginPath = "/auth/password"

	accountOptionsPath     = "/auth/options"
	registrationCodePath   = "/auth/register/code"
	registerPath           = "/auth/register"
	recoveryCodePath       = "/auth/recovery/code"
	recoveryCompletePath   = "/auth/recovery/complete"
	setupPasswordPath      = "/auth/setup-password"
	accountPath            = "/auth/account"
	reauthPath             = "/auth/reauth"
	passwordChangeCodePath = "/auth/password/code"
	passwordChangePath     = "/auth/password/change"
	emailChangeCodePath    = "/auth/email/code"
	emailConfirmPath       = "/auth/email/confirm"
)

// PasswordRoutes 是「用户名 + 密码账号」这个功能的全部端点（相对 API 根路径）——
// MELETE_API_PASSWORD_LOGIN 没打开时它们一律 404（见 cmd/melete-api）。
//
// ⚠️ 清单的老毛病是「新端点忘了登记 ⇒ 开关关不住它」。password_routes_test.go 因此要求契约里 /auth/ 下的【每一个】端点
// 都被归类：要么在这里，要么在测试里的「与密码无关」清单。新端点不归类，测试就红。
func PasswordRoutes() []string {
	return append(PublicPasswordRoutes(), accountPath, reauthPath, passwordChangeCodePath, passwordChangePath, emailChangeCodePath, emailConfirmPath)
}

// PublicPasswordRoutes 其中不用登录就能调的那几个：这时还没有令牌。
//
// ⛔ 逐条列出：没列的一律要登录。契约里写着 `security: []` 的与这里要一致（password_routes_test.go）。
func PublicPasswordRoutes() []string {
	return []string{
		PasswordLoginPath, accountOptionsPath, registrationCodePath, registerPath, recoveryCodePath, recoveryCompletePath, setupPasswordPath,
	}
}

// AccountAdminRoutes 管理员管用户名 + 密码账号的端点，也归同一个开关。写法见 httpauth.HideRoutes。
//
// 列表（GET /admin/users）与档位（PUT …/tier）不在内：第三方账号也用得着，开关关着时照常。
// ⚠️ 契约里 /admin/ 下新加的端点不归类，password_routes_test.go 会变红。
func AccountAdminRoutes() []string {
	return []string{
		"POST /admin/users", "/admin/users/{userId}", "/admin/users/{userId}/setup-code", "/admin/users/{userId}/unlock",
		"/admin/lockouts", "/admin/lockouts/addresses/unlock", "/admin/mail",
	}
}
