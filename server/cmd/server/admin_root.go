package main

import "net/http"

func (s adminPages) Landing(w http.ResponseWriter, r *http.Request, _ PlatformAdmin) {
	http.Redirect(w, r, adminPath("organizations"), http.StatusSeeOther)
}
