package main

import "net/http"
import "github.com/CLOSERPROJECT/attesta/server/internal/page"

func (s adminPages) Landing(w http.ResponseWriter, r *http.Request, _ PlatformAdmin) {
	http.Redirect(w, r, page.AdminPath("organizations"), http.StatusSeeOther)
}
