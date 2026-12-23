package page_test

import (
	"bytes"
	"html"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestLayoutLoadsGoogleFontsWithSwap(t *testing.T) {
	tmpl := english(t)
	var rendered bytes.Buffer
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", page.Base{}); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()

	for _, want := range []string{
		`rel="preconnect" href="https://fonts.googleapis.com"`,
		`rel="preconnect" href="https://fonts.gstatic.com" crossorigin`,
		`fonts.googleapis.com/css2?`,
		`family=Inter:wght@400;500;600;700`,
		`family=Space+Grotesk:wght@600;700`,
		`family=JetBrains+Mono:wght@400;500`,
		`display=swap`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected layout to include %q, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, "Source+Code+Pro") {
		t.Fatalf("expected Source Code Pro to be removed from layout fonts, got:\n%s", body)
	}
}

func TestLayoutShowsAccountMenuWhenLoggedIn(t *testing.T) {
	tmpl := english(t)
	var rendered bytes.Buffer
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", page.Base{AccountMenu: page.AccountMenu{ShowLogout: true}}); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	if !strings.Contains(body, `account-menu`) {
		t.Fatalf("expected account menu when logged in, got:\n%s", body)
	}
	if !strings.Contains(body, `href="/my"`) || !strings.Contains(body, "Dashboard") {
		t.Fatalf("expected Dashboard under account menu when logged in, got:\n%s", body)
	}
	if strings.Contains(body, `class="btn btn-ghost btn-lg nav-action">Dashboard`) {
		t.Fatalf("expected Dashboard inside menu, not topbar button, got:\n%s", body)
	}
	if strings.Contains(body, `href="/login"`) {
		t.Fatalf("expected no topbar Login link when logged in, got:\n%s", body)
	}
}

func TestLayoutRendersFooterContent(t *testing.T) {
	tmpl := english(t)
	var rendered bytes.Buffer
	view := page.Base{BuildVersion: "1.abc1234"}

	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}

	body := rendered.String()
	footerChrome := english(t)
	if !strings.Contains(body, footerChrome.T("site_footer_copyright")) {
		t.Fatalf("expected footer content, got %q", body)
	}
	if !strings.Contains(body, html.EscapeString(footerChrome.T("site_footer_eu_disclaimer"))) {
		t.Fatalf("expected footer legal text, got %q", body)
	}
	if !strings.Contains(body, "site-footer") {
		t.Fatalf("expected footer markup in layout, got %q", body)
	}
	if !strings.Contains(body, footerChrome.T("site_footer_version", "version", "1.abc1234")) {
		t.Fatalf("expected build version in footer, got %q", body)
	}
	if strings.Contains(body, `href="/about"`) {
		t.Fatalf("expected about link to be removed, got %q", body)
	}
}

func TestLayoutLeaveOnlyInsideAccountSettings(t *testing.T) {
	tmpl := english(t)
	var rendered bytes.Buffer
	view := page.Base{AccountMenu: page.AccountMenu{
		ShowLogout:          true,
		ShowAccountSettings: true,
		AccountOrgName:      "Acme Org",
		LeavePath:           "/my/leave-organization",
		CanLeave:            true,
	}}
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	if !strings.Contains(body, `id="account-settings-dialog"`) {
		t.Fatal("expected account settings dialog")
	}
	if !strings.Contains(body, `action="/my/leave-organization"`) {
		t.Fatal("expected leave form inside leave confirm dialog")
	}
	// Leave must not be a direct account-menu form row.
	menuStart := strings.Index(body, `class="account-dropdown"`)
	menuEnd := strings.Index(body, `id="account-settings-dialog"`)
	if menuStart == -1 || menuEnd == -1 || menuEnd <= menuStart {
		t.Fatalf("expected account dropdown before settings dialog, got:\n%s", body)
	}
	menu := body[menuStart:menuEnd]
	if strings.Contains(menu, `action="/my/leave-organization"`) {
		t.Fatalf("leave form must not be in account dropdown, got:\n%s", menu)
	}
}

func TestLayoutIncludesToastHost(t *testing.T) {
	tmpl := english(t)
	var rendered bytes.Buffer
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", page.Base{}); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	if !strings.Contains(body, `id="toast-host"`) {
		t.Fatalf("expected #toast-host in layout, got:\n%s", body)
	}
	if !strings.Contains(body, `class="toast-host"`) {
		t.Fatalf("expected .toast-host class in layout, got:\n%s", body)
	}
	if !strings.Contains(body, `aria-live="polite"`) {
		t.Fatalf("expected aria-live=polite on toast host, got:\n%s", body)
	}
}

func TestLayoutShowsLocaleMenuBeforeThemeToggle(t *testing.T) {
	byLocale := visitors(t)

	for _, tc := range []struct {
		locale, triggerLabel string
	}{
		{"it", "IT"},
		{"en", "EN"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := byLocale[tc.locale].ExecuteTemplate(&rendered, "layout.html", page.Base{LocaleNext: "/my"}); err != nil {
				t.Fatalf("ExecuteTemplate() error = %v", err)
			}
			body := rendered.String()

			if !strings.Contains(body, `id="locale-menu"`) {
				t.Fatalf("expected locale menu in layout, got:\n%s", body)
			}
			if !strings.Contains(body, `id="theme-toggle"`) {
				t.Fatalf("expected theme toggle in layout, got:\n%s", body)
			}
			localeIdx := strings.Index(body, `id="locale-menu"`)
			themeIdx := strings.Index(body, `id="theme-toggle"`)
			if localeIdx < 0 || themeIdx < 0 || localeIdx > themeIdx {
				t.Fatalf("expected locale menu immediately before theme toggle, got:\n%s", body)
			}
			localeEnd := strings.Index(body[localeIdx:], `id="theme-toggle"`)
			if localeEnd < 0 {
				t.Fatalf("expected theme toggle after locale menu, got:\n%s", body)
			}
			localeBlock := body[localeIdx : localeIdx+localeEnd]
			if !strings.Contains(localeBlock, tc.triggerLabel) {
				t.Fatalf("expected trigger label %q in locale menu, got:\n%s", tc.triggerLabel, localeBlock)
			}
			other := "en"
			if tc.locale == "en" {
				other = "it"
			}
			for _, want := range []string{
				`icon-flag-it`,
				`icon-flag-en`,
				`/locale?lang=` + other + `&amp;next=%2Fmy`,
			} {
				if !strings.Contains(localeBlock, want) {
					t.Fatalf("expected locale option %q in menu, got:\n%s", want, localeBlock)
				}
			}
			if strings.Contains(localeBlock, `data-locale`) {
				t.Fatalf("expected no data-locale attributes, got:\n%s", localeBlock)
			}
			currentIdx := strings.Index(localeBlock, `aria-current="true"`)
			if currentIdx < 0 {
				t.Fatalf("expected current locale marked with aria-current, got:\n%s", localeBlock)
			}
			currentStart := strings.LastIndex(localeBlock[:currentIdx], "<button")
			if currentStart < 0 {
				t.Fatalf("expected current locale as disabled button, got:\n%s", localeBlock)
			}
			currentEnd := strings.Index(localeBlock[currentStart:], "</button>")
			if currentEnd < 0 {
				t.Fatalf("expected closing button for current locale, got:\n%s", localeBlock)
			}
			currentOption := localeBlock[currentStart : currentStart+currentEnd]
			if !strings.Contains(currentOption, "disabled") {
				t.Fatalf("expected current locale button disabled, got:\n%s", currentOption)
			}
		})
	}
}

func TestLayoutAccountSettingsMarkup(t *testing.T) {
	tmpl := english(t)
	chrome := english(t)
	var rendered bytes.Buffer
	view := page.Base{AccountMenu: page.AccountMenu{
		ShowLogout:          true,
		ShowAccountSettings: true,
		AccountOrgName:      "Acme Org",
		LeavePath:           "/my/leave-organization",
		CanLeave:            true,
	}}
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	for _, want := range []string{
		chrome.T("chrome_account_settings"),
		`id="account-settings-dialog"`,
		`class="dialog-head dialog-head-ruled"`,
		`class="u-flex-center u-justify-between u-gap-4"`,
		`id="leave-organization-dialog"`,
		`action="/my/leave-organization"`,
		`class="dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in layout, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "list-row") || strings.Contains(body, "role-pill") || strings.Contains(body, "data-role-palette") {
		t.Fatalf("account settings must not use list-row or role badges, got:\n%s", body)
	}
	if strings.Contains(body, `href="/my/organization"`) && !strings.Contains(body, `href="/my/organization/profile"`) {
		t.Fatalf("bare /my/organization link must not appear, got:\n%s", body)
	}
}

func TestLayoutAccountSettingsLeaveBlocked(t *testing.T) {
	tmpl := english(t)
	var rendered bytes.Buffer
	view := page.Base{AccountMenu: page.AccountMenu{
		ShowLogout:          true,
		ShowAccountSettings: true,
		AccountOrgName:      "Acme Org",
		CanLeave:            false,
		LeaveReason:         "You're the only Org admin. Add another before leaving.",
	}}
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	if strings.Contains(body, `id="leave-organization-dialog"`) {
		t.Fatal("blocked leave must not render confirm dialog")
	}
	if !strings.Contains(body, `disabled`) || !strings.Contains(body, "only Org admin") {
		t.Fatalf("expected disabled leave + reason, got:\n%s", body)
	}
}

func TestLayoutMyOrgLinkPointsToProfile(t *testing.T) {
	tmpl := english(t)
	var rendered bytes.Buffer
	view := page.Base{AccountMenu: page.AccountMenu{
		ShowLogout:    true,
		ShowMyOrgLink: true,
	}}
	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}
	body := rendered.String()
	if !strings.Contains(body, `href="/my/organization/profile"`) {
		t.Fatalf("expected My organization link to profile, got:\n%s", body)
	}
	if strings.Contains(body, english(t).T("chrome_account_settings")) {
		t.Fatalf("ShowMyOrgLink alone must not imply Account settings, got:\n%s", body)
	}
}

func TestLayoutAccountMenuShowsAttentionDot(t *testing.T) {
	tmpl := english(t)
	dashboardAttention := english(t).T("chrome_dashboard_aria_attention")
	var withDot bytes.Buffer
	if err := tmpl.ExecuteTemplate(&withDot, "layout.html", page.Base{AccountMenu: page.AccountMenu{ShowLogout: true}, Attention: page.Attention{HasAttention: true}}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	body := withDot.String()
	if !strings.Contains(body, `attention-dot`) {
		t.Fatalf("expected attention-dot when HasAttention, got:\n%s", body)
	}
	if !strings.Contains(body, `has-attention`) {
		t.Fatalf("expected has-attention class on trigger, got:\n%s", body)
	}
	if !strings.Contains(body, `href="/my"`) || !strings.Contains(body, dashboardAttention) {
		t.Fatalf("expected Dashboard menu item Attention chrome, got:\n%s", body)
	}
	if strings.Count(body, `attention-dot`) < 2 {
		t.Fatalf("expected attention-dot on account trigger and Dashboard item, got %d:\n%s", strings.Count(body, `attention-dot`), body)
	}

	var withoutDot bytes.Buffer
	if err := tmpl.ExecuteTemplate(&withoutDot, "layout.html", page.Base{AccountMenu: page.AccountMenu{ShowLogout: true}}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	if strings.Contains(withoutDot.String(), `attention-dot`) {
		t.Fatalf("expected no attention-dot when HasAttention false, got:\n%s", withoutDot.String())
	}
}

func TestLayoutAccountMenuSectionDotsOnlyOnDashboard(t *testing.T) {
	tmpl := english(t)
	dashboardAttention := english(t).T("chrome_dashboard_aria_attention")
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout.html", page.Base{
		AccountMenu: page.AccountMenu{ShowLogout: true, ShowAdminLink: true, ShowMyOrgLink: true},
		Attention:   page.Attention{HasAttention: true, HasJoinRequestAttention: true, HasOrgCreationAttention: true},
	}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	body := buf.String()
	if !strings.Contains(body, dashboardAttention) {
		t.Fatalf("expected Dashboard section Attention chrome, got:\n%s", body)
	}
	if strings.Contains(body, `Admin (needs attention)`) || strings.Contains(body, `My organization (needs attention)`) {
		t.Fatalf("account-menu Admin/My organization must not carry section Attention dots, got:\n%s", body)
	}
	if strings.Count(body, `attention-dot`) != 2 {
		t.Fatalf("expected trigger + Dashboard dots only, got %d:\n%s", strings.Count(body, `attention-dot`), body)
	}
}
