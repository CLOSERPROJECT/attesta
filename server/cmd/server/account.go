package main

import (
	"net/http"
	"strings"
)

type LoginView struct {
	PageBase
	Next         string
	Email        string
	ErrorKey     string
	Confirmation string
	ShowSignup   bool
}

type SignupView struct {
	PageBase
	Email    string
	Name     string
	ErrorKey string
}

type InviteView struct {
	PageBase
	Token    string
	Email    string
	Org      string
	Roles    []string
	ErrorKey string
}

type ResetRequestView struct {
	PageBase
	Email        string
	Confirmation string
	ErrorKey     string
}

type ResetSetView struct {
	PageBase
	Token    string
	ErrorKey string
}

func requestNotice(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get("notice"))
}
