package letters

import "github.com/bukahou/akasha/pkg/idp/localaccount/messages"

const ignoreJa = "お心当たりがなければ、このメールは無視してください。"

var japanese = language{
	tag:     Japanese,
	font:    "-apple-system,BlinkMacSystemFont,'Hiragino Sans','Noto Sans CJK JP','Yu Gothic',Meiryo,Arial,sans-serif",
	minutes: "%d 分間", hours: "%d 時間", onlyWithin: "%s有効",

	letters: map[Kind]wording{
		codeFor(messages.PurposeRegister): {
			subject: "登録の確認コード", heading: "あと一歩です。メールの確認を",
			lead:     "登録画面でこの確認コードを入力し、パスワードを決めると、アカウントができます。",
			showCode: true, foot: ignoreJa,
		},
		codeFor(messages.PurposeRecoverPassword): {
			subject: "パスワードの再設定", heading: "新しいパスワードを決めましょう",
			lead:            "ボタンから、そのまま新しいパスワードを設定できます。{valid}です。",
			leadWithoutLink: "申し込んだ画面でこの確認コードを入力すると、新しいパスワードを設定できます。",
			button:          "新しいパスワードを設定",
			codeHint:        "ボタンが開けないときは、申し込んだ画面でこの確認コードを入力してください。",
			showCode:        true, foot: ignoreJa,
		},
		codeFor(PurposePasswordChange): {
			subject: "パスワード変更の確認コード", heading: "パスワード変更の確認です",
			lead:     "「マイページ」でこの確認コードを入力すると、新しいパスワードを設定できます。",
			showCode: true, foot: ignoreJa,
		},
		codeFor(messages.PurposeChangeEmail): {
			subject: "メールアドレスの確認", heading: "メールアドレスの確認です",
			lead:     "「マイページ」でこの確認コードを入力すると、これからはこのアドレスでログインします。",
			showCode: true, foot: ignoreJa,
		},
		codeFor(messages.PurposeSetupPassword): {
			subject: "パスワードを設定してください", heading: "アカウントのパスワードを設定",
			lead:   "管理者から設定コードが届いています（{valid}）。設定画面でメールアドレス {identifier} と設定コードを入力してください。設定コード：{code}",
			button: "設定画面を開く", buttonPath: setupPath,
			foot: "心当たりがなければ、管理者にご連絡ください。",
		},
		noticeOf(messages.NoticeExistingAccount): {
			subject: "このアドレスで登録がありました", heading: "もうアカウントがあります",
			lead:   "このアドレスで登録しようとした人がいます。新しいアカウントは作られず、今のアカウントもそのままです。",
			button: "ログイン", buttonPath: signInPath,
			foot: ignoreJa,
		},
		noticeOf(messages.NoticePasswordChanged): {
			subject: "パスワードが変更されました", heading: "パスワードを変更しました",
			lead: "すべての端末からログアウトしました。新しいパスワードでログインしてください。",
			foot: "お心当たりがなければ、すぐに「パスワードを忘れた」から再設定してください。",
		},
		noticeOf(messages.NoticeRecoveryCompleted): {
			subject: "パスワードを再設定しました", heading: "新しいパスワードが有効になりました",
			lead: "「パスワードを忘れた」から再設定され、これまでの端末はログアウトしました。",
			foot: "お心当たりがなければ、すぐに「パスワードを忘れた」から再設定してください。",
		},
		noticeOf(messages.NoticePasswordSet): {
			subject: "パスワードを設定しました", heading: "パスワードでログインできます",
			lead: "これからはこのメールアドレスとパスワードでログインします。",
			foot: "お心当たりがなければ、すぐに管理者にご連絡ください。",
		},
		noticeOf(messages.NoticeSetupIssued): {
			subject: "管理者がパスワードの再設定を始めました", heading: "設定コードが別に届きます",
			lead: "そのコードで新しいパスワードを設定してください。",
			foot: "お心当たりがなければ、すぐに管理者にご連絡ください。",
		},
		noticeOf(messages.NoticeEmailChanged): {
			subject: "メールアドレスが変更されました", heading: "メールアドレスを変更しました",
			lead: "これからは新しいアドレスに届きます。このアドレスではログインできません。",
			foot: "お心当たりがなければ、すぐに管理者にご連絡ください。",
		},
	},
}
