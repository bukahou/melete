package letters

import "github.com/bukahou/akasha/pkg/idp/localaccount/messages"

const ignoreZh = "不是你？不用管这封信。"

var chinese = language{
	tag:     "zh-CN",
	font:    "-apple-system,BlinkMacSystemFont,'PingFang SC','Noto Sans CJK SC','Microsoft YaHei',Arial,sans-serif",
	minutes: "%d 分钟", hours: "%d 小时", onlyWithin: "%s内有效",

	letters: map[Kind]wording{
		codeFor(messages.PurposeRegister): {
			subject: "注册验证码", heading: "还差一步，验证一下邮箱",
			lead:     "在注册页面填上这个验证码，再设一个密码，账号就建好了。",
			showCode: true, foot: ignoreZh,
		},
		codeFor(messages.PurposeRecoverPassword): {
			subject: "重设密码", heading: "设一个新密码",
			lead:            "点按钮，直接去设新密码。{valid}。",
			leadWithoutLink: "在申请找回的页面填上这个验证码，就能设新密码。",
			button:          "设新密码",
			codeHint:        "按钮打不开的话，在申请找回的页面填这个验证码：",
			showCode:        true, foot: ignoreZh,
		},
		codeFor(PurposePasswordChange): {
			subject: "改密码的验证码", heading: "确认是你在改密码",
			lead:     "在「我的」里填上这个验证码，就能设新密码。",
			showCode: true, foot: ignoreZh,
		},
		codeFor(messages.PurposeChangeEmail): {
			subject: "验证新邮箱", heading: "确认一下这个新邮箱",
			lead:     "在「我的」里填上这个验证码，以后就用这个地址登录和收信。",
			showCode: true, foot: ignoreZh,
		},
		codeFor(messages.PurposeSetupPassword): {
			subject: "给你的账号设密码", heading: "给你的账号设一个密码",
			lead:   "管理员给你发了设定码，{valid}。打开设定页面，填上登录名 {identifier} 和设定码。设定码：{code}",
			button: "打开设定页面", buttonPath: setupPath,
			foot: "没想到会收到这封信？请联系管理员。",
		},
		noticeOf(messages.NoticeExistingAccount): {
			subject: "有人用你的邮箱注册", heading: "这个邮箱已经有账号了",
			lead:   "有人想用这个地址注册。没有建新账号，你原来的账号也没有变。",
			button: "去登录", buttonPath: signInPath,
			foot: ignoreZh,
		},
		noticeOf(messages.NoticePasswordChanged): {
			subject: "密码已更改", heading: "你的密码改过了",
			lead: "所有设备都已退出，请用新密码登录。",
			foot: "不是你改的？请马上用「忘了密码」重设密码。",
		},
		noticeOf(messages.NoticeRecoveryCompleted): {
			subject: "密码已重设", heading: "新密码已经生效",
			lead: "刚刚通过「忘了密码」重设了密码，之前登录的设备都已退出。",
			foot: "不是你做的？请马上用「忘了密码」重设密码。",
		},
		noticeOf(messages.NoticePasswordSet): {
			subject: "密码已设好", heading: "可以用密码登录了",
			lead: "以后用登录名和这个密码登录。",
			foot: "不是你设的？请马上联系管理员。",
		},
		noticeOf(messages.NoticeSetupIssued): {
			subject: "管理员发起了密码重置", heading: "你会另外收到一个设定码",
			lead: "凭它设新密码。",
			foot: "没有请人重置过？请马上联系管理员。",
		},
		noticeOf(messages.NoticeEmailChanged): {
			subject: "账号的邮箱已更改", heading: "账号的邮箱已经换了",
			lead: "以后的信会发到新地址，这个地址不能再用来登录。",
			foot: "不是你改的？请马上联系管理员。",
		},
	},
}
