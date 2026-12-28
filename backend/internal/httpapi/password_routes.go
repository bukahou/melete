package httpapi

// PasswordRoutes 是「用户名 + 密码账号」这个功能的全部端点（相对 API 根路径）——
// MELETE_API_PASSWORD_LOGIN 没打开时它们一律 404（见 cmd/melete-api）。
//
// ⚠️ 清单的老毛病是「新端点忘了登记 ⇒ 开关关不住它」。password_routes_test.go 因此要求契约里 /auth/ 下的【每一个】端点
// 都被归类：要么在这里，要么在测试里的「与密码无关」清单。新端点不归类，测试就红。
func PasswordRoutes() []string {
	return []string{
		PasswordLoginPath,
	}
}

// PasswordLoginPath 密码登录。
const PasswordLoginPath = "/auth/password"
