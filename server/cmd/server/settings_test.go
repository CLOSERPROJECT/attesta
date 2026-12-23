package main

import (
	"testing"
	"time"
)

func TestSettingsFromEnv(t *testing.T) {
	for _, name := range []string{"CERBOS_URL", "APP_DEV_SERVER", "VITE_DEV_SERVER", "PUBLIC_BASE_URL", "ORG_HTTP_URL", "ORG_HTTP_TOKEN"} {
		t.Setenv(name, "  ")
	}
	set := settingsFromEnv()
	if set.cerbos != "http://localhost:3592" || set.appDevServer != "" || set.site.ViteDevServer != "" || set.publicOrigin != "" || set.orgHTTP != nil {
		t.Errorf("with nothing set: %+v", set)
	}

	for name, value := range map[string]string{
		"CERBOS_URL": " http://cerbos:3592 ", "APP_DEV_SERVER": " http://app:5173/ ", "VITE_DEV_SERVER": " http://vite:5173/ ",
		"PUBLIC_BASE_URL": " https://attesta.example/ ", "ORG_HTTP_URL": " http://org-http:8090/ ", "ORG_HTTP_TOKEN": " secret ",
	} {
		t.Setenv(name, value)
	}
	set = settingsFromEnv()
	if set.cerbos != "http://cerbos:3592" || set.appDevServer != "http://app:5173" || set.site.ViteDevServer != "http://vite:5173" {
		t.Errorf("services: %q, %q, %q", set.cerbos, set.appDevServer, set.site.ViteDevServer)
	}
	if set.publicOrigin != "https://attesta.example" || set.site.PublicOrigin != set.publicOrigin {
		t.Errorf("public origin: %q, on pages %q", set.publicOrigin, set.site.PublicOrigin)
	}
	if set.orgHTTP == nil || set.orgHTTP.BaseURL != "http://org-http:8090" || set.orgHTTP.Token != "secret" || set.orgHTTP.HTTP.Timeout != 8*time.Second {
		t.Errorf("org-http: %+v", set.orgHTTP)
	}
}
