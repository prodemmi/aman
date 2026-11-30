package pages

import (
	"context"
	"io"
	"strconv"

	"aman/internal/adapters/inbound/http/pages"

	"github.com/a-h/templ"
)

func itostr(i int) string { return strconv.Itoa(i) }

// AppsList renders the admin apps list with a server-side search form and
// pagination.
func AppsList(apps []AppRow, meta PageMeta, errorMessage, successMessage string) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		w.Write([]byte(`<section class="page-head">
	<div>
		<h2>برنامه‌ها</h2>
	</div>
	<a href="/admin/apps/new" class="btn btn-primary">
		<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>
		افزودن برنامه
	</a>
</section>`))

		if err := flash(errorMessage, successMessage).Render(ctx, w); err != nil {
			return err
		}

		showFilters := meta.Total > 0 || meta.Search != "" || meta.From != "" || meta.To != ""
		if showFilters {
			w.Write([]byte(`<section class="card filters-card">
	<form method="GET" action="/admin/apps" class="filter-form filters-form" data-auto-filter>
		<div class="field filter-search">
			<label for="apps-q">جستجو</label>
			<div class="search-box">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="11" cy="11" r="6.5"/><path d="M16 16l4 4"/></svg>
				<input type="search" id="apps-q" name="q" value="`))
			pages.WriteEscaped(w, meta.Search)
			w.Write([]byte(`" placeholder="جستجو در نام یا آدرس…" aria-label="جستجوی برنامه‌ها" />
			</div>
		</div>`))
			dateRangeFields(w, "apps-date", meta.From, meta.To)
			w.Write([]byte(`<a href="/admin/apps" class="btn btn-ghost filter-reset">
			<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M4 7h16M10 7V5h4v2M7 7l.7 12h8.6L17 7"/></svg>
			حذف فیلترها
		</a>
	</form>`))
			if meta.FilterError != "" {
				w.Write([]byte(`<p class="date-filter-error" role="alert">`))
				pages.WriteEscaped(w, meta.FilterError)
				w.Write([]byte(`</p>`))
			}
			w.Write([]byte(`</section>`))
		}

		w.Write([]byte(`<section class="card">
	<div class="card-head">
		<div>
			<h3>فهرست برنامه‌ها</h3>
			<span class="muted">`))
		pages.WriteEscaped(w, meta.CountLabel("برنامه"))
		w.Write([]byte(`</span>
		</div>
	</div>`))

		if len(apps) == 0 {
			w.Write([]byte(`<div class="empty-state">
		<span class="empty-icon">
			<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M3.5 9.5h17M8 4.5v5" stroke-linecap="round"/></svg>
		</span>
		<h4>`))
			if meta.Search != "" || meta.From != "" || meta.To != "" {
				w.Write([]byte(`نتیجه‌ای برای این جستجو پیدا نشد`))
			} else {
				w.Write([]byte(`هنوز برنامه‌ای ثبت نشده است`))
			}
			w.Write([]byte(`</h4>
		<p>`))
			if meta.Search != "" || meta.From != "" || meta.To != "" {
				w.Write([]byte(`عبارت جستجو را تغییر دهید یا همه برنامه‌ها را ببینید.`))
			} else {
				w.Write([]byte(`اولین برنامه را اضافه کنید تا جریان ورود و تنظیمات آن را مدیریت کنید.`))
			}
			w.Write([]byte(`</p>`))
			if meta.Search != "" || meta.From != "" || meta.To != "" {
				w.Write([]byte(`<a href="/admin/apps" class="btn btn-ghost">نمایش همه برنامه‌ها</a>`))
			} else {
				w.Write([]byte(`<a href="/admin/apps/new" class="btn btn-primary">افزودن اولین برنامه</a>`))
			}
			w.Write([]byte(`</div></section>`))
			return nil
		}

		w.Write([]byte(`<div class="table-wrap">
	<table class="table" id="apps-table">
		<thead>
			<tr>
				<th>برنامه</th>
				<th>روش ارسال کد</th>
				<th>اعتبار کد</th>
				<th>اعتبار تیکت</th>
				<th>مدت نشست</th>
				<th>صفحه ورود</th>
				<th>تاریخ ایجاد</th>
				<th class="th-actions">عملیات</th>
			</tr>
		</thead>
		<tbody>`))

		drawers := make([]AppRow, 0, len(apps))
		for _, a := range apps {
			w.Write([]byte(`<tr>
				<td>
					<div class="entity">
						<div class="entity-copy">
							<strong>`))
			pages.WriteEscaped(w, a.Name)
			w.Write([]byte(`</strong>`))
			if a.Url != "" {
				w.Write([]byte(`<small class="entity-url ltr">`))
				pages.WriteEscaped(w, a.Url)
				w.Write([]byte(`</small>`))
			}
			w.Write([]byte(`
						</div>
					</div>
				</td>
				<td><span class="badge badge-info">`))
			pages.WriteEscaped(w, a.OTPChannel)
			w.Write([]byte(`</span></td>
				<td class="nowrap">`))
			pages.WriteEscaped(w, humanSeconds(a.OTPExpire))
			w.Write([]byte(`</td>
				<td class="nowrap">`))
			pages.WriteEscaped(w, humanSeconds(a.OTTExpire))
			w.Write([]byte(`</td>
				<td class="nowrap">`))
			if a.InfiniteSession {
				w.Write([]byte(`<span class="badge badge-violet">همیشگی</span>`))
			} else {
				pages.WriteEscaped(w, humanSeconds(a.SessionTimeout))
			}
			w.Write([]byte(`</td>
				<td>`))
			switch {
			case a.CustomAuthEnabled:
				w.Write([]byte(`<span class="badge badge-violet">سفارشی (API)</span>`))
			case a.AuthPageEnabled:
				w.Write([]byte(`<span class="badge badge-success">میزبانی‌شده</span>`))
			default:
				w.Write([]byte(`<span class="badge badge-neutral">پیش‌فرض</span>`))
			}
			w.Write([]byte(`</td>
				<td class="nowrap">`))
			pages.WriteEscaped(w, a.CreatedAt)
			w.Write([]byte(`</td>
				<td>
					<div class="row-actions">
						<button type="button" class="icon-action" title="جزئیات برنامه" aria-label="جزئیات برنامه" data-drawer-open="`))
			pages.WriteEscaped(w, "app-detail-"+itostr(len(drawers)))
			w.Write([]byte(`">
							<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8h.01"/></svg>
						</button>`))
			if !a.CustomAuthEnabled {
				w.Write([]byte(`
						<a href="/auth/login?app_id=`))
				pages.WriteEscaped(w, a.ID)
				w.Write([]byte(`" class="icon-action" target="_blank" rel="noopener noreferrer" title="باز کردن صفحه ورود" aria-label="باز کردن صفحه ورود">
							<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M19 14v5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 5 19V8a1.5 1.5 0 0 1 1.5-1.5H11"/></svg>
						</a>`))
			}
			w.Write([]byte(`
						<a href="/admin/apps/`))
			pages.WriteEscaped(w, a.ID)
			w.Write([]byte(`" class="icon-action" title="ویرایش برنامه" aria-label="ویرایش برنامه">
							<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h4.2L19 9.2a2.1 2.1 0 0 0-3-3L5.2 17 4 20z"/><path d="M14.5 7.5l2 2"/></svg>
						</a>
						<form method="POST" action="/admin/apps/`))
			pages.WriteEscaped(w, a.ID)
			w.Write([]byte(`/delete" data-confirm="این برنامه و تنظیمات آن حذف شود؟ این عملیات قابل بازگشت نیست.">
							<button type="submit" class="icon-action icon-action-danger" title="حذف برنامه" aria-label="حذف برنامه">
								<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 7h14M10 7V5h4v2M7 7l.7 12h8.6L17 7"/><path d="M10.5 10.5v5M13.5 10.5v5"/></svg>
							</button>
						</form>
					</div>
				</td>
			</tr>`))
			drawers = append(drawers, a)
		}

		w.Write([]byte(`		</tbody>
	</table>
</div>`))
		for i, a := range drawers {
			if err := appDrawer("app-detail-"+itostr(i), a).Render(ctx, w); err != nil {
				return err
			}
		}
		if err := pagination(meta).Render(ctx, w); err != nil {
			return err
		}
		w.Write([]byte(`</section>`))
		return nil
	})
}

func appDrawer(id string, a AppRow) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		w.Write([]byte(`<dialog class="drawer" aria-label="جزئیات برنامه" id="`))
		pages.WriteEscaped(w, id)
		w.Write([]byte(`">
	<div class="drawer-head">
		<div>
			<h3>جزئیات برنامه</h3>
			<span class="muted small">`))
		pages.WriteEscaped(w, a.Name)
		w.Write([]byte(`</span>
		</div>
		<button type="button" class="icon-btn" data-drawer-close aria-label="بستن">
			<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>
		</button>
	</div>
	<div class="drawer-body">
		<div class="detail-status">`))
		switch {
		case a.CustomAuthEnabled:
			w.Write([]byte(`<span class="badge badge-violet">احراز هویت سفارشی (API)</span>`))
		case a.AuthPageEnabled:
			w.Write([]byte(`<span class="badge badge-success">صفحه ورود میزبانی‌شده</span>`))
		default:
			w.Write([]byte(`<span class="badge badge-neutral">صفحه ورود پیش‌فرض</span>`))
		}
		w.Write([]byte(`</div>
		<dl class="detail-list">`))
		drawerCopyRow(w, "شناسه برنامه", a.ID, "شناسه برنامه", true)
		drawerTextRow(w, "نام برنامه", a.Name, false)
		drawerTextRow(w, "آدرس اصلی", orDash(a.Url), true)
		drawerTextRow(w, "آدرس بازگشت", orDash(a.CallbackURL), true)
		drawerTextRow(w, "وب‌هوک", orDash(a.WebhookURL), true)
		drawerTextRow(w, "روش ارسال کد", a.OTPChannel, false)
		drawerTextRow(w, "طول و ترکیب کد", faNum(itostr(a.OTPLength))+" کاراکتر · "+a.OTPCharset, false)
		drawerTextRow(w, "اعتبار کد", humanSeconds(a.OTPExpire), false)
		drawerTextRow(w, "اعتبار تیکت ورود", humanSeconds(a.OTTExpire), false)
		if a.InfiniteSession {
			drawerTextRow(w, "مدت نشست", "همیشگی", false)
		} else {
			drawerTextRow(w, "مدت نشست", humanSeconds(a.SessionTimeout), false)
		}
		drawerTextRow(w, "نام کوکی نشست", orDash(a.SessionCookieName), true)
		drawerTextRow(w, "کشورهای مجاز", orDash(a.AllowedCountries), false)
		if a.AuthPageURL != "" {
			drawerTextRow(w, "آدرس صفحه ورود", a.AuthPageURL, true)
		}
		drawerTextRow(w, "تاریخ ایجاد", a.CreatedAt, false)
		w.Write([]byte(`</dl>
		<div class="drawer-actions drawer-actions-split">
			<a href="/admin/apps/`))
		pages.WriteEscaped(w, a.ID)
		w.Write([]byte(`" class="btn btn-primary btn-block">ویرایش برنامه</a>`))
		if a.CustomAuthEnabled {
			w.Write([]byte(`
			<a href="/admin/developers#json-api" class="btn btn-ghost btn-block" target="_blank" rel="noopener noreferrer">مستندات API سفارشی</a>`))
		} else {
			w.Write([]byte(`
			<a href="/auth/login?app_id=`))
			pages.WriteEscaped(w, a.ID)
			w.Write([]byte(`" class="btn btn-ghost btn-block" target="_blank" rel="noopener noreferrer">باز کردن صفحه ورود</a>`))
		}
		w.Write([]byte(`
		</div>
	</div>
</dialog>`))
		return nil
	})
}

func drawerTextRow(w io.Writer, label, value string, ltr bool) {
	w.Write([]byte(`<div class="detail-row"><dt>`))
	pages.WriteEscaped(w, label)
	w.Write([]byte(`</dt><dd`))
	if ltr {
		w.Write([]byte(` class="ltr mono"`))
	}
	w.Write([]byte(`>`))
	pages.WriteEscaped(w, value)
	w.Write([]byte(`</dd></div>`))
}

func drawerCopyRow(w io.Writer, label, value, copyLabel string, ltr bool) {
	w.Write([]byte(`<div class="detail-row"><dt>`))
	pages.WriteEscaped(w, label)
	w.Write([]byte(`</dt><dd class="copy-value`))
	if ltr {
		w.Write([]byte(` ltr mono`))
	}
	w.Write([]byte(`"><span>`))
	pages.WriteEscaped(w, value)
	w.Write([]byte(`</span>`))
	copyButton(w, value, copyLabel)
	w.Write([]byte(`</dd></div>`))
}

func orDash(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

type AppRow struct {
	ID                string
	Name              string
	Url               string
	CallbackURL       string
	WebhookURL        string
	OTPChannel        string
	OTPLength         int
	OTPCharset        string
	OTPExpire         int
	OTTExpire         int
	SessionTimeout    int
	InfiniteSession   bool
	SessionCookieName string
	AuthPageEnabled   bool
	CustomAuthEnabled bool
	AuthPageURL       string
	AllowedCountries  string
	CreatedAt         string
}
