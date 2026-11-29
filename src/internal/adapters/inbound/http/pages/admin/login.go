package pages

import (
	"context"
	"io"

	"aman/internal/adapters/inbound/http/pages"

	"github.com/a-h/templ"
)

// AdminLogin is the standalone sign-in screen for the admin console.
func AdminLogin(errorMessage string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		w.Write([]byte(`<!DOCTYPE html>
<html lang="fa" dir="rtl">
<head>
	<meta charset="UTF-8" />
	<meta name="viewport" content="width=device-width, initial-scale=1.0" />
	<meta name="theme-color" content="#0b1220" />
	<title>ورود مدیر · Aman CAS</title>
	<link rel="stylesheet" href="/static/css/admin.css?v=14" />
</head>
<body class="admin-login-page">
	<main class="admin-login-shell">
		<section class="admin-login-card">
			<div class="admin-login-brand">
				<span class="admin-login-mark" aria-hidden="true">
					<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3.5l7 2.8v5.2c0 4.1-2.9 7.7-7 9.5-4.1-1.8-7-5.4-7-9.5V6.3l7-2.8z"/><path d="M9.2 12.1l2 2 3.8-4"/></svg>
				</span>
				<div>
					<strong>امان</strong>
					<small>کنسول مدیریت</small>
				</div>
			</div>
			<h1>ورود مدیر</h1>
			<p class="admin-login-copy">برای مدیریت برنامه‌ها، نشست‌ها و آمار امنیتی وارد شوید.</p>`))
		if errorMessage != "" {
			w.Write([]byte(`<div class="admin-login-error" role="alert">`))
			pages.WriteEscaped(w, errorMessage)
			w.Write([]byte(`</div>`))
		}
		w.Write([]byte(`
			<form method="POST" action="/admin/login" class="admin-login-form">
				<div class="field">
					<label for="username">نام کاربری</label>
					<input type="text" id="username" name="username" autocomplete="username" required autofocus />
				</div>
				<div class="field">
					<label for="password">رمز عبور</label>
					<input type="password" id="password" name="password" autocomplete="current-password" required />
				</div>
				<button type="submit" class="btn btn-primary btn-block">ورود به کنسول</button>
			</form>
			<p class="admin-login-note">دسترسی فقط برای مدیر ارشد سامانه است.</p>
		</section>
	</main>
</body>
</html>`))
		return nil
	})
}
