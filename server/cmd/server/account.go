package main

import (
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type LoginView struct {
	page.Base
	Next         string
	Email        string
	ErrorKey     string
	Confirmation string
	ShowSignup   bool
}

type SignupView struct {
	page.Base
	Email    string
	Name     string
	ErrorKey string
}

type InviteView struct {
	page.Base
	Token    string
	Email    string
	Org      string
	Roles    []string
	ErrorKey string
}

type ResetRequestView struct {
	page.Base
	Email        string
	Confirmation string
	ErrorKey     string
}

type ResetSetView struct {
	page.Base
	Token    string
	ErrorKey string
}

func requestNotice(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get("notice"))
}
