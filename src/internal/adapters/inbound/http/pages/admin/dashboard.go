package pages

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"aman/internal/adapters/inbound/http/pages"
	"aman/internal/ports/inbound"

	"github.com/a-h/templ"
)

// AppOption is one item of the app filter select.
type AppOption struct {
	ID   string
	Name string
}

// AppUsage is one bar of the sessions-per-app chart.
type AppUsage struct {
	Name  string
	Count int64
}

// OTPFailureRow is one identifier that entered wrong OTP codes.
type OTPFailureRow struct {
	Identifier string
	AppName    string
	IP         string
	Count      int64
	LastAt     string
}

// DashboardData is everything the admin dashboard renders.
type DashboardData struct {
	Apps             []AppOption
	AppID            string
	Status           string
	Days             int
	ChartDays        int
	AllTime          bool
	From             string
	To               string
	FilterError      string
	Stats            inbound.SessionStats
	Daily            []inbound.DailyCount
	Hourly           []inbound.HourlyCount
	AppUsage         []AppUsage
	OTPFailureRows   []OTPFailureRow
	OTPFailureTotal  int64
	OTPFailureUnique int64
	Error            string
}

func Dashboard(data DashboardData) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if err := flash(data.Error, "").Render(ctx, w); err != nil {
			return err
		}

		var maxCount int64
		var peak inbound.DailyCount
		var sum int64
		for _, point := range data.Daily {
			sum += point.Count
			if point.Count > maxCount {
				maxCount = point.Count
				peak = point
			}
		}

		rangeLabel := rangeText(data)
		chartDays := data.ChartDays
		if chartDays <= 0 {
			chartDays = data.Days
		}
		if chartDays <= 0 {
			chartDays = len(data.Daily)
		}

		average := 0.0
		if chartDays > 0 {
			average = float64(sum) / float64(chartDays)
		}
		activeRate := percentage(data.Stats.Active, data.Stats.Total)
		todayTrend := int64(0)
		if len(data.Daily) >= 2 {
			todayTrend = data.Daily[len(data.Daily)-1].Count - data.Daily[len(data.Daily)-2].Count
		}

		peakLabel := "—"
		peakValue := int64(0)
		if maxCount > 0 {
			peakLabel = FormatJalaliDate(peak.Day)
			peakValue = peak.Count
		}

		w.Write([]byte(`<section class="page-head dashboard-head">
	<div>
		<h2>داشبورد</h2>
	</div>
</section>

<section class="card dashboard-filter">
	<form method="GET" action="/admin" class="filter-form filters-form" data-auto-filter>
		<div class="field">
			<label for="app_id">
				برنامه
				<span class="help-tip" tabindex="0" aria-label="راهنمای فیلتر برنامه">?
					<span class="help-bubble">همه آمار را برای یک برنامه خاص ببینید. با «همه برنامه‌ها» داده‌های همه برنامه‌ها با هم جمع می‌شوند.</span>
				</span>
			</label>
			<select id="app_id" name="app_id">
				<option value="">همه برنامه‌ها</option>`))
		for _, option := range data.Apps {
			w.Write([]byte(`<option value="`))
			pages.WriteEscaped(w, option.ID)
			w.Write([]byte(`"`))
			if option.ID == data.AppID {
				w.Write([]byte(` selected`))
			}
			w.Write([]byte(`>`))
			pages.WriteEscaped(w, option.Name)
			w.Write([]byte(`</option>`))
		}
		w.Write([]byte(`</select>
		</div>
		<div class="field">
			<label for="dashboard-status">وضعیت</label>
			<select id="dashboard-status" name="status">
				<option value="">همه وضعیت‌ها</option>`))
		writeStatusOption(w, "active", "فعال", data.Status)
		writeStatusOption(w, "pending", "معلق", data.Status)
		writeStatusOption(w, "expired", "منقضی", data.Status)
		writeStatusOption(w, "revoked", "باطل‌شده", data.Status)
		w.Write([]byte(`</select>
		</div>
		<div class="field">
			<label for="days">
				بازه زمانی
				<span class="help-tip" tabindex="0" aria-label="راهنمای بازه زمانی">?
					<span class="help-bubble">همه آمار و نمودارها فقط نشست‌های ساخته‌شده در این بازه را نشان می‌دهند. «همه زمان‌ها» از اولین نشست ثبت‌شده حساب می‌کند.</span>
				</span>
			</label>
			<select id="days" name="days">`))
		writeRangeOption(w, "7", "۷ روز اخیر", data)
		writeRangeOption(w, "14", "۱۴ روز اخیر", data)
		writeRangeOption(w, "30", "۳۰ روز اخیر", data)
		writeRangeOption(w, "90", "۹۰ روز اخیر", data)
		writeRangeOption(w, "all", "همه زمان‌ها", data)
		w.Write([]byte(`</select>
		</div>`))
		dateRangeFields(w, "dashboard-date", data.From, data.To)
		w.Write([]byte(`<button type="button" class="btn btn-ghost filter-reset" data-clear-date-range>پاک کردن بازه</button>
	</form>`))
		if data.FilterError != "" {
			w.Write([]byte(`<p class="date-filter-error" role="alert">`))
			pages.WriteEscaped(w, data.FilterError)
			w.Write([]byte(`</p>`))
		}
		w.Write([]byte(`
</section>

<div class="stats-grid stats-grid-4 dashboard-stats">
	` + statCard("کل نشست‌ها", data.Stats.Total, "نشست‌های "+rangeLabel, "blue", iconTotal) + `
	` + statCard("فعال", data.Stats.Active, "قابل استفاده هم‌اکنون", "success", iconActive) + `
	` + statCard("معلق", data.Stats.Pending, "منتظر تبادل تیکت", "warning", iconPending) + `
	` + statCard("منقضی", data.Stats.Expired, "پایان‌یافته بدون ابطال", "danger", iconExpired) + `
	` + statCard("باطل‌شده", data.Stats.Revoked, "خروج یا ابطال دستی", "neutral", iconRevoked) + `
	` + statCard("امروز", data.Stats.Today, "در بازه انتخاب‌شده", "violet", iconToday) + `
	` + statCard("کاربران یکتا", data.Stats.Unique, "شناسه‌های متمایز در بازه", "teal", iconUsers) + `
	` + statCard("نشست همیشگی", data.Stats.Infinite, "بدون انقضای عملی", "indigo", iconInfinite) + `
</div>

<div class="dashboard-grid dashboard-grid-wide">
	<section class="card chart-card">
		<div class="card-head">
			<div>
				<h3>روند ورود روزانه</h3>
				<span class="muted">` + rangeLabel + ` · ` + faNum(strconv.Itoa(chartDays)) + ` روز</span>
			</div>
			<div class="chart-badges">
				<span class="chart-badge">میانگین روزانه <strong>` + faNumFloat(average) + `</strong></span>
				<span class="chart-badge">اوج <strong>` + faNum(strconv.FormatInt(peakValue, 10)) + `</strong><small>` + peakLabel + `</small></span>
				<span class="chart-badge">تغییر روز آخر <strong>` + trendLabel(todayTrend) + `</strong></span>
			</div>
		</div>`))

		if len(data.Daily) == 0 {
			w.Write([]byte(`<div class="filter-empty">در این بازه نشستی ثبت نشده است.</div>`))
		} else {
			if err := areaChart(w, data.Daily, maxCount); err != nil {
				return err
			}
			weekdayChart(w, data.Daily)
		}

		w.Write([]byte(`</section>

	<section class="card breakdown-card">
		<div class="card-head">
			<div>
				<h3>ترکیب وضعیت نشست‌ها</h3>
				<span class="muted">` + rangeLabel + ` · مجموع ` + faNum(strconv.FormatInt(data.Stats.Total, 10)) + ` نشست</span>
			</div>
			<span class="chart-badge">نرخ فعال <strong>` + faNumFloat(activeRate) + `٪</strong></span>
		</div>
		<div class="breakdown-layout">
			` + donut(data.Stats) + `
			<div class="breakdown">`))

		breakdownRow(w, "فعال", data.Stats.Active, data.Stats.Total, "success")
		breakdownRow(w, "معلق", data.Stats.Pending, data.Stats.Total, "info")
		breakdownRow(w, "منقضی", data.Stats.Expired, data.Stats.Total, "warning")
		breakdownRow(w, "باطل‌شده", data.Stats.Revoked, data.Stats.Total, "neutral")

		w.Write([]byte(`</div>
		</div>
	</section>
</div>`))

		otpAverage := int64(0)
		if data.OTPFailureUnique > 0 {
			otpAverage = int64(math.Round(float64(data.OTPFailureTotal) / float64(data.OTPFailureUnique)))
		}

		w.Write([]byte(`
<div class="stats-grid stats-grid-4 dashboard-stats dashboard-alert-stats">
	` + statCard("کدهای نادرست", data.OTPFailureTotal, "تلاش‌های ناموفق در بازه", "danger", iconAlert) + `
	` + statCard("کاربران هدف", data.OTPFailureUnique, "شناسه‌های متمایز با کد نادرست", "warning", iconUsers) + `
	` + statCard("میانگین تلاش", otpAverage, "کد نادرست به ازای هر کاربر", "neutral", iconRepeat) + `
</div>

<div class="dashboard-grid dashboard-grid-wide">
	<section class="card chart-card">
		<div class="card-head">
			<div>
				<h3>ورود به تفکیک ساعت</h3>
				<span class="muted">` + rangeLabel + ` · ۲۴ ساعت شبانه‌روز</span>
			</div>`))

		peakHour, peakHourCount := hourPeak(data.Hourly)
		if peakHourCount > 0 {
			w.Write([]byte(`<span class="chart-badge">اوج <strong>` + faNum(strconv.FormatInt(peakHourCount, 10)) + `</strong><small>ساعت ` + faNum(strconv.Itoa(peakHour)) + `</small></span>`))
		}
		w.Write([]byte(`</div>`))
		hourlyChart(w, data.Hourly)
		w.Write([]byte(`</section>

	<section class="card breakdown-card">
		<div class="card-head">
			<div>
				<h3>نشست‌ها به تفکیک برنامه</h3>
				<span class="muted">` + rangeLabel + ` · مجموع ` + faNum(strconv.FormatInt(data.Stats.Total, 10)) + ` نشست</span>
			</div>
		</div>`))
		appUsageChart(w, data.AppUsage)
		w.Write([]byte(`</section>
</div>

<section class="card">
	<div class="card-head">
		<div>
			<h3>کاربران با کد نادرست</h3>
			<span class="muted">شناسه‌هایی که بیشترین کد نادرست را وارد کرده‌اند · ` + rangeLabel + `</span>
		</div>
		<span class="chart-badge">مجموع <strong>` + faNum(strconv.FormatInt(data.OTPFailureTotal, 10)) + `</strong></span>
	</div>`))
		otpFailureTable(w, data.OTPFailureRows)
		w.Write([]byte(`</section>`))
		return nil
	})
}

// areaChart renders a dependency-free SVG area chart. Grid lines are fixed and
// the series is scaled to the largest day in the selected range.
func areaChart(w io.Writer, daily []inbound.DailyCount, maxCount int64) error {
	const width = 1000.0
	const height = 300.0
	const padTop = 18.0
	const padBottom = 34.0
	if len(daily) == 0 {
		return nil
	}
	if maxCount <= 0 {
		maxCount = 1
	}

	plotHeight := height - padTop - padBottom
	points := make([][2]float64, len(daily))
	for i, day := range daily {
		x := 0.0
		if len(daily) > 1 {
			x = float64(i) * width / float64(len(daily)-1)
		}
		y := padTop + plotHeight - (float64(day.Count)/float64(maxCount))*plotHeight
		points[i] = [2]float64{x, y}
	}

	var line strings.Builder
	for i, p := range points {
		if i == 0 {
			fmt.Fprintf(&line, "M %.2f %.2f", p[0], p[1])
		} else {
			fmt.Fprintf(&line, " L %.2f %.2f", p[0], p[1])
		}
	}
	area := fmt.Sprintf("%s L %.2f %.2f L %.2f %.2f Z", line.String(), width, height-padBottom, 0.0, height-padBottom)

	w.Write([]byte(`<div class="area-chart-wrap"><svg class="area-chart" viewBox="0 0 1000 300" preserveAspectRatio="none" role="img" aria-label="نمودار ورود روزانه">`))
	for _, pct := range []int{0, 25, 50, 75, 100} {
		y := padTop + plotHeight - (float64(pct)/100.0)*plotHeight
		w.Write([]byte(`<line class="chart-grid-line" x1="0" y1="` + fmt.Sprintf("%.2f", y) + `" x2="1000" y2="` + fmt.Sprintf("%.2f", y) + `" />`))
	}
	w.Write([]byte(`<defs><linearGradient id="area-fill" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#2563eb" stop-opacity="0.30"/><stop offset="100%" stop-color="#2563eb" stop-opacity="0.02"/></linearGradient></defs>`))
	w.Write([]byte(`<path class="area-fill" d="` + area + `" fill="url(#area-fill)" />`))
	w.Write([]byte(`<path class="area-line" d="` + line.String() + `" vector-effect="non-scaling-stroke" />`))
	w.Write([]byte(`</svg></div>`))

	// Month/day labels stay sparse so long ranges never turn into noise.
	step := 1
	if len(daily) > 14 {
		step = int(math.Ceil(float64(len(daily)) / 10.0))
	}
	w.Write([]byte(`<div class="area-labels">`))
	for i, day := range daily {
		if i%step != 0 && i != len(daily)-1 {
			continue
		}
		year, month, date := day.Day.Date()
		_, jalaliMonth, jalaliDay := toJalali(year, int(month), date)
		w.Write([]byte(`<span>` + faNum(fmt.Sprintf("%02d/%02d", jalaliMonth, jalaliDay)) + `</span>`))
	}
	w.Write([]byte(`</div>`))
	return nil
}

var weekdayNames = [...]string{"شنبه", "یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنجشنبه", "جمعه"}

func weekdayCounts(daily []inbound.DailyCount) [7]int64 {
	var counts [7]int64
	for _, point := range daily {
		// Go starts the week on Sunday; this display starts on Saturday.
		counts[(int(point.Day.Weekday())+1)%len(counts)] += point.Count
	}
	return counts
}

func weekdayChart(w io.Writer, daily []inbound.DailyCount) {
	counts := weekdayCounts(daily)
	var maxCount int64
	for _, count := range counts {
		if count > maxCount {
			maxCount = count
		}
	}
	w.Write([]byte(`<div class="weekday-summary">
	<h4>نشست‌ها به تفکیک روز هفته</h4>
	<div class="weekday-chart" role="img" aria-label="تعداد نشست‌ها در روزهای هفته">`))
	for i, count := range counts {
		height := 0
		if maxCount > 0 {
			height = int(math.Round(float64(count) / float64(maxCount) * 100))
		}
		w.Write([]byte(`<div class="weekday-column">
			<span class="weekday-count">` + faNum(strconv.FormatInt(count, 10)) + `</span>
			<span class="weekday-bar" aria-hidden="true" style="height:` + strconv.Itoa(height) + `%"></span>
			<span class="weekday-label">` + weekdayNames[i] + `</span>
		</div>`))
	}
	w.Write([]byte(`</div></div>`))
}

// hourPeak returns the busiest hour and its session count.
func hourPeak(hourly []inbound.HourlyCount) (int, int64) {
	var counts [24]int64
	for _, row := range hourly {
		if row.Hour >= 0 && row.Hour < len(counts) {
			counts[row.Hour] += row.Count
		}
	}
	peak, peakCount := 0, int64(0)
	for hour, count := range counts {
		if count > peakCount {
			peak, peakCount = hour, count
		}
	}
	return peak, peakCount
}

// hourlyChart renders a compact 24-column bar chart of logins per hour.
func hourlyChart(w io.Writer, hourly []inbound.HourlyCount) {
	var counts [24]int64
	var total int64
	for _, row := range hourly {
		if row.Hour >= 0 && row.Hour < len(counts) {
			counts[row.Hour] += row.Count
			total += row.Count
		}
	}
	if total == 0 {
		w.Write([]byte(`<div class="filter-empty">در این بازه نشستی ثبت نشده است.</div>`))
		return
	}
	var maxCount int64
	for _, count := range counts {
		if count > maxCount {
			maxCount = count
		}
	}
	w.Write([]byte(`<div class="hourly-chart" role="img" aria-label="تعداد ورود در ساعت‌های شبانه‌روز">`))
	for hour, count := range counts {
		height := 0
		if maxCount > 0 {
			height = int(math.Round(float64(count) / float64(maxCount) * 100))
		}
		w.Write([]byte(`<div class="hourly-column" title="ساعت ` + faNum(strconv.Itoa(hour)) + `: ` + faNum(strconv.FormatInt(count, 10)) + ` نشست">
			<span class="hourly-bar-wrap"><span class="hourly-bar" aria-hidden="true" style="height:` + strconv.Itoa(height) + `%"></span></span>`))
		if hour%3 == 0 {
			w.Write([]byte(`<span class="hourly-label">` + faNum(strconv.Itoa(hour)) + `</span>`))
		} else {
			w.Write([]byte(`<span class="hourly-label"></span>`))
		}
		w.Write([]byte(`</div>`))
	}
	w.Write([]byte(`</div>`))
}

// appUsageChart renders one horizontal bar per app.
func appUsageChart(w io.Writer, usage []AppUsage) {
	if len(usage) == 0 {
		w.Write([]byte(`<div class="filter-empty">در این بازه نشستی ثبت نشده است.</div>`))
		return
	}
	var maxCount int64
	for _, row := range usage {
		if row.Count > maxCount {
			maxCount = row.Count
		}
	}
	if maxCount <= 0 {
		maxCount = 1
	}
	w.Write([]byte(`<div class="usage-list">`))
	for _, row := range usage {
		percent := int(math.Round(float64(row.Count) / float64(maxCount) * 100))
		w.Write([]byte(`<div class="usage-row">
			<div class="usage-head"><span>`))
		pages.WriteEscaped(w, row.Name)
		w.Write([]byte(`</span><strong>` + faNum(strconv.FormatInt(row.Count, 10)) + `</strong></div>
			<div class="progress"><span class="progress-fill tone-info" style="width:` + strconv.Itoa(percent) + `%"></span></div>
		</div>`))
	}
	w.Write([]byte(`</div>`))
}

// otpFailureTable lists the identifiers with the most wrong OTP attempts.
func otpFailureTable(w io.Writer, rows []OTPFailureRow) {
	if len(rows) == 0 {
		w.Write([]byte(`<div class="filter-empty">در این بازه کد نادرستی ثبت نشده است.</div>`))
		return
	}
	w.Write([]byte(`<div class="table-wrap">
	<table class="table otp-failure-table">
		<thead>
			<tr>
				<th>شناسه کاربر</th>
				<th>برنامه</th>
				<th>IP</th>
				<th>تعداد تلاش</th>
				<th>آخرین تلاش</th>
			</tr>
		</thead>
		<tbody>`))
	for _, row := range rows {
		w.Write([]byte(`<tr>
			<td><strong class="table-strong ltr">`))
		pages.WriteEscaped(w, row.Identifier)
		w.Write([]byte(`</strong></td>
			<td>`))
		pages.WriteEscaped(w, row.AppName)
		w.Write([]byte(`</td>
			<td class="ltr mono nowrap">`))
		pages.WriteEscaped(w, orDash(row.IP))
		w.Write([]byte(`</td>
			<td><span class="badge badge-warning">` + faNum(strconv.FormatInt(row.Count, 10)) + `</span></td>
			<td class="nowrap">`))
		pages.WriteEscaped(w, row.LastAt)
		w.Write([]byte(`</td>
		</tr>`))
	}
	w.Write([]byte(`</tbody></table></div>`))
}

// donut renders the status split as a conic-gradient ring plus a center total.
func donut(stats inbound.SessionStats) string {
	total := stats.Total
	if total <= 0 {
		return `<div class="donut donut-empty"><span class="donut-center"><strong>۰</strong><small>نشست</small></span></div>`
	}
	segments := []struct {
		value int64
		color string
	}{
		{stats.Active, "#12b76a"},
		{stats.Pending, "#2563eb"},
		{stats.Expired, "#f79009"},
		{stats.Revoked, "#98a2b3"},
	}
	var gradient strings.Builder
	cursor := 0.0
	for _, segment := range segments {
		if segment.value <= 0 {
			continue
		}
		next := cursor + (float64(segment.value)/float64(total))*100
		fmt.Fprintf(&gradient, "%s %.2f%% %.2f%%, ", segment.color, cursor, next)
		cursor = next
	}
	if cursor < 100 {
		fmt.Fprintf(&gradient, "#eef2f7 %.2f%% 100%%, ", cursor)
	}
	style := strings.TrimSuffix(gradient.String(), ", ")
	return `<div class="donut" style="background: conic-gradient(` + style + `)"><span class="donut-center"><strong>` +
		faNum(strconv.FormatInt(total, 10)) + `</strong><small>نشست</small></span></div>`
}

func statCard(label string, value int64, note, tone, icon string) string {
	return `<article class="stat-card stat-card-` + tone + `">
		<div class="stat-card-head">
			<span class="stat-label">` + label + `</span>
			<span class="stat-icon stat-icon-` + tone + `">` + icon + `</span>
		</div>
		<strong class="stat-value">` + faNum(strconv.FormatInt(value, 10)) + `</strong>
		<small class="stat-note">` + note + `</small>
	</article>`
}

func trendLabel(trend int64) string {
	switch {
	case trend > 0:
		return "▲ " + faNum(strconv.FormatInt(trend, 10)) + " نسبت به روز قبل"
	case trend < 0:
		return "▼ " + faNum(strconv.FormatInt(-trend, 10)) + " نسبت به روز قبل"
	default:
		return "بدون تغییر نسبت به روز قبل"
	}
}

func percentage(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

func faNumFloat(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "۰"
	}
	text := fmt.Sprintf("%.1f", value)
	text = strings.TrimSuffix(text, ".0")
	return faNum(text)
}

func rangeText(data DashboardData) string {
	if data.FilterError == "" && (data.From != "" || data.To != "") {
		switch {
		case data.From != "" && data.To != "":
			return data.From + " تا " + data.To
		case data.From != "":
			return "از " + data.From
		default:
			return "تا " + data.To
		}
	}
	if data.AllTime {
		return "همه زمان‌ها"
	}
	switch data.Days {
	case 7:
		return "۷ روز اخیر"
	case 30:
		return "۳۰ روز اخیر"
	case 90:
		return "۹۰ روز اخیر"
	default:
		return "۱۴ روز اخیر"
	}
}

func writeRangeOption(w io.Writer, value, label string, data DashboardData) {
	selected := false
	if value == "all" {
		selected = data.AllTime
	} else if !data.AllTime {
		days, _ := strconv.Atoi(value)
		selected = data.Days == days
	}
	w.Write([]byte(`<option value="` + value + `"`))
	if selected {
		w.Write([]byte(` selected`))
	}
	w.Write([]byte(`>` + label + `</option>`))
}

func breakdownRow(w io.Writer, label string, value, total int64, tone string) {
	percent := 0
	if total > 0 {
		percent = int(math.Round(float64(value) / float64(total) * 100))
	}
	w.Write([]byte(`<div class="breakdown-row">
		<div class="breakdown-head">
			<span>` + label + `</span>
			<strong>` + faNum(strconv.FormatInt(value, 10)) + ` <small>` + faNum(strconv.Itoa(percent)) + `٪</small></strong>
		</div>
		<div class="progress"><span class="progress-fill tone-` + tone + `" style="width:` + fmt.Sprintf("%d", percent) + `%"></span></div>
	</div>`))
}

const (
	iconTotal    = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M3.5 9.5h17M8 14h8"/></svg>`
	iconActive   = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3.5l7 2.8v5.2c0 4.1-2.9 7.7-7 9.5-4.1-1.8-7-5.4-7-9.5V6.3l7-2.8z"/><path d="M9.2 12.1l2 2 3.8-4"/></svg>`
	iconPending  = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/></svg>`
	iconExpired  = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 8v4.5M12 16h.01M5.2 5.2l13.6 13.6"/></svg>`
	iconRevoked  = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M9 9l6 6M15 9l-6 6"/></svg>`
	iconToday    = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="5" width="17" height="15" rx="2.5"/><path d="M3.5 9.5h17M8 3v4M16 3v4"/><path d="M8 13h3v3H8z"/></svg>`
	iconUsers    = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="9" cy="8" r="3"/><path d="M3.5 19c.6-3.2 2.7-5 5.5-5s4.9 1.8 5.5 5"/><path d="M15.5 6.2a3 3 0 0 1 0 5.6M17 14.4c2 .5 3.2 2 3.5 4.1"/></svg>`
	iconInfinite = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M7 15.5c-2 0-3.5-1.6-3.5-3.5S5 8.5 7 8.5c3.4 0 6.6 7 10 7 2 0 3.5-1.6 3.5-3.5S19 8.5 17 8.5c-3.4 0-6.6 7-10 7z"/></svg>`
	iconAlert    = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4.5L21 20H3L12 4.5z"/><path d="M12 10v4M12 17h.01"/></svg>`
	iconRepeat   = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9V6.5A1.5 1.5 0 0 1 5.5 5H18l-3-3M20 15v2.5a1.5 1.5 0 0 1-1.5 1.5H6l3 3"/></svg>`
)
