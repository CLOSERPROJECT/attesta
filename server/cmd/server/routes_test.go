package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// routes says who gets what at every address. Each row is one address, for the methods
// in its first column:
//
//	any      GET, HEAD, POST, PUT and DELETE
//	rest     those that no other row of the address names
//	hx GET   GET sent by HTMX; without such a row, HTMX gets what everybody gets
//
// What each kind of visitor gets:
//
//	in       200 with what the last column says; its text must be in the body
//	nothing  the same, but without that text
//	login    303 to /login, and back here afterwards
//	verify   303 to /verify: confirm your email first
//	/my      303 to that address; 301 and 302 are written out
//	404      that status and a line of plain text
//	400*     that status with what the last column says
//
// [ ] in an address is a part that makes no difference, { } is short for something in
// shorthand. Forms are sent empty, so 400 to a POST means that the visitor was let in.
//
// Acme has the Stage acme-stage with the instance item-1, and Other has other-stage with
// item-2. The person who is not verified is an Organization admin of Acme, and so is the
// Org admin, who has no role that may start an instance. The member has one. Newcomer
// asks to join Acme, and founder asks for a new Organization.
var routes = []struct{ area, table string }{
	{"open to all", `
ask  | address                         | signed out | not verified | no Org | member | Org admin | other Org | Platform Admin | what they get
any  | /                               | everybody: in                                                                        | page "supply chains"
GET  | /streams/public                 | everybody: in                                                                        | html part ">Glass<"
rest | /streams/public                 | everybody: 405                                                                       |
GET  | /streams/glass[/]               | everybody: in                                                                        | page "<h1>Glass</h1>"
rest | /streams/glass[/]               | everybody: 405                                                                       |
GET  | /streams/other-stage            | everybody: 404                                                                       |
rest | /streams/other-stage            | everybody: 405                                                                       |
GET  | /streams/glass/x                | everybody: 404                                                                       |
rest | /streams/glass/x                | everybody: 405                                                                       |
GET  | /streams/public/                | everybody: 404                                                                       |
rest | /streams/public/                | everybody: 405                                                                       |
GET  | /streams/                       | everybody: 404                                                                       |
rest | /streams/                       | everybody: 405                                                                       |
any  | /streams                        | everybody: 301 /streams/                                                             |
GET  | /organization/logo/acme[/]      | everybody: in                                                                        | image/png "acme-logo"
rest | /organization/logo/acme[/]      | everybody: 405                                                                       |
GET  | /organization/logo/nope         | everybody: 404                                                                       |
rest | /organization/logo/nope         | everybody: 405                                                                       |
GET  | /organization/logo/             | everybody: 404                                                                       |
rest | /organization/logo/             | everybody: 405                                                                       |
any  | /organization/logo              | everybody: 301 /organization/logo/                                                   |
any  | {passport}[/]                   | everybody: in                                                                        | passport page "Acme widget"
any  | {passport}/chain[/]             | everybody: in                                                                        | passport chain "Acme widget"
any  | {passport}/chain?direction=down | 403        | 403          | 403    | in     | in        | 403       | in             | passport chain "Acme widget"
GET HEAD | {passport}/file/{open}      | everybody: in                                                                        | image/png "photo of item-1"
rest | {passport}/file/{open}          | everybody: 405                                                                       |
any  | {passport}/file/{open}/         | everybody: 404                                                                       |
GET HEAD | {passport}/file/{kept}      | everybody: 404                                                                       |
rest | {passport}/file/{kept}          | everybody: 405                                                                       |
GET HEAD | {passport}/file/{file}      | everybody: 404                                                                       |
rest | {passport}/file/{file}          | everybody: 405                                                                       |
any  | {passport}/x                    | everybody: 404                                                                       |
any  | {passport}2                     | everybody: 404                                                                       |
any  | /01/x                           | everybody: 404                                                                       |
any  | /01/                            | everybody: 404                                                                       |
any  | /01                             | everybody: 301 /01/                                                                  |
GET HEAD | /.well-known/did.json       | everybody: in                                                                        | application/json "did:web:attesta.example"
rest | /.well-known/did.json           | everybody: 405                                                                       |
any  | /.well-known/did.json/          | everybody: 404                                                                       |
any  | /.well-known/                   | everybody: 404                                                                       |
GET  | /locale                         | everybody: /                                                                         |
rest | /locale                         | everybody: 405                                                                       |
GET  | /locale?lang=it&next=/login     | everybody: /login                                                                    |
rest | /locale?lang=it&next=/login     | everybody: 405                                                                       |
any  | /docs/                          | everybody: in                                                                        | text/html; charset=utf-8 "SwaggerUIBundle"
any  | /docs/openapi3.json             | everybody: in                                                                        | application/json; charset=utf-8 "3.0.3"
any  | /docs/openapi3.yaml             | everybody: in                                                                        | application/yaml; charset=utf-8 "3.0.3"
any  | /docs/x                         | everybody: 404                                                                       |
any  | /docs                           | everybody: 301 /docs/                                                                |
any  | /static/site.css                | everybody: in                                                                        | text/css; charset=utf-8 "body {}"
any  | /static/                        | everybody: in                                                                        | text/html; charset=utf-8 "site.css"
any  | /static/nope.css                | everybody: 404                                                                       |
`},
	{"no such page", `
ask | address               | signed out | not verified | no Org | member | Org admin | other Org | Platform Admin | what they get
any | /nope                 | everybody: 404                                                                       |
any | /about[/]             | everybody: 404                                                                       |
any | /MY                   | everybody: 404                                                                       |
any | /onboarding           | everybody: 404                                                                       |
any | /organization         | everybody: 404                                                                       |
any | /organization/profile | everybody: 404                                                                       |
any | /admin/nope           | everybody: 404                                                                       |
any | /admin/stages/        | everybody: 404                                                                       |
any | /login/               | everybody: 404                                                                       |
any | /signup/              | everybody: 404                                                                       |
any | /logout/              | everybody: 404                                                                       |
any | /verify/              | everybody: 404                                                                       |
any | /verify/confirm/      | everybody: 404                                                                       |
any | /locale/              | everybody: 404                                                                       |
any | /health               | everybody: 404                                                                       |
any | /healthz              | everybody: 404                                                                       |
any | /robots.txt           | everybody: 404                                                                       |
any | /favicon.ico          | everybody: 404                                                                       |
`},
	{"signing in", `
ask  | address  | signed out | not verified                      | no Org         | member | Org admin | other Org | Platform Admin | what they get
GET  | /login   | in         | verify                            | /my            | /my    | /my       | /my       | /my            | page "<h1>Login</h1>"
POST | /login   | everybody: 401*                                                                                                   | page "<h1>Login</h1>"
rest | /login   | everybody: 405                                                                                                    |
GET  | /signup  | in         | verify                            | /my            | /my    | /my       | /my       | /my            | page "<h1>Sign Up</h1>"
POST | /signup  | everybody: 400*                                                                                                   | page "<h1>Sign Up</h1>"
rest | /signup  | everybody: 405                                                                                                    |
POST | /logout  | everybody: /login                                                                                                 |
rest | /logout  | everybody: 405                                                                                                    |
GET  | /verify  | login      | in                                | /my/onboarding | /my    | /my       | /my       | /my/onboarding | page "<h1>Verify your email</h1>"
POST | /verify  | login      | /verify?notice=verify_notice_sent | /my/onboarding | /my    | /my       | /my       | /my/onboarding |
rest | /verify  | login      | 405                               | /my/onboarding | /my    | /my       | /my       | /my/onboarding |
GET  | /reset   | everybody: in                                                                                                     | page "<h1>Reset Password</h1>"
POST | /reset   | everybody: /reset?notice=reset_notice_request_sent                                                                |
rest | /reset   | everybody: 405                                                                                                    |
any  | /reset/  | everybody: 404                                                                                                    |
any  | /reset/x | everybody: 404                                                                                                    |
`},
	{"links sent by email", `
ask  | address                                | signed out     | not verified    | no Org          | member          | Org admin       | other Org       | Platform Admin  | what they get
GET  | /verify/confirm?{link}                 | everybody: /my/onboarding{verified}                                                                                        |
rest | /verify/confirm?{link}                 | everybody: 405                                                                                                             |
GET  | /verify/confirm[?{bad link}]           | /login{failed} | /verify{failed} | /verify{failed} | /verify{failed} | /verify{failed} | /verify{failed} | /verify{failed} |
rest | /verify/confirm[?{bad link}]           | everybody: 405                                                                                                             |
any  | /reset/confirm                         | everybody: 400                                                                                                             |
GET  | /reset/confirm?{link}                  | everybody: in                                                                                                              | page "<h1>Set New Password</h1>"
POST | /reset/confirm?{link}                  | everybody: 400*                                                                                                            | page "<h1>Set New Password</h1>"
rest | /reset/confirm?{link}                  | everybody: 405                                                                                                             |
any  | /reset/confirm/?{link}                 | everybody: 404                                                                                                             |
any  | /invite/accept                         | everybody: 400                                                                                                             |
GET  | /invite/accept?{invitation}&{bad link} | everybody: 400                                                                                                             |
rest | /invite/accept?{invitation}&{bad link} | everybody: 405                                                                                                             |
GET  | /invite/accept?{invitation}&{link}     | everybody: /invite/password                                                                                                |
rest | /invite/accept?{invitation}&{link}     | everybody: 405                                                                                                             |
GET  | /invite/password                       | login          | in              | in              | in              | in              | in              | in              | page "<h1>Accept Invite</h1>"
POST | /invite/password                       | login          | 400*            | 400*            | 400*            | 400*            | 400*            | 400*            | page "<h1>Accept Invite</h1>"
rest | /invite/password                       | login          | 405             | 405             | 405             | 405             | 405             | 405             |
any  | /invite/                               | everybody: 404                                                                                                             |
any  | /invite/x                              | everybody: 404                                                                                                             |
any  | /invite                                | everybody: 301 /invite/                                                                                                    |
`},
	{"invitation addresses with more at the end", `
ask  | address            | signed out | not verified | no Org | member | Org admin | other Org | Platform Admin | what they get
any  | /invite/accept/    | everybody: 400                                                                       |
any  | /invite/acceptX    | everybody: 404                                                                       |
any  | /invite/accept/x   | everybody: 404                                                                       |
GET  | /invite/password/  | login      | in           | in     | in     | in        | in        | in             | page "<h1>Accept Invite</h1>"
POST | /invite/password/  | login      | 400*         | 400*   | 400*   | 400*      | 400*      | 400*           | page "<h1>Accept Invite</h1>"
rest | /invite/password/  | login      | 405          | 405    | 405    | 405       | 405       | 405            |
any  | /invite/passwordX  | everybody: 404                                                                       |
any  | /invite/password/x | everybody: 404                                                                       |
`},
	{"my home and my Organization's Stages", `
ask         | address                                    | signed out | not verified | no Org         | member                       | Org admin                    | other Org                     | Platform Admin | what they get
any         | /my[/]                                     | login      | verify       | /my/onboarding | in                           | in                           | in                            | in             | page "u-mx-auto my-home"
GET         | /my/home/your-turn[/]                      | login      | verify       | 302 /my        | 302 /my                      | 302 /my                      | 302 /my                       | 302 /my        |
hx GET      | /my/home/your-turn[/]                      | login      | verify       | nothing        | in                           | nothing                      | nothing                       | nothing        | part "item-1"
rest        | /my/home/your-turn[/]                      | login      | verify       | 405            | 405                          | 405                          | 405                           | 405            |
GET         | /my/home/upcoming[/]                       | login      | verify       | 302 /my        | 302 /my                      | 302 /my                      | 302 /my                       | 302 /my        |
hx GET      | /my/home/upcoming[/]                       | login      | verify       | in             | in                           | in                           | in                            | in             | part "Upcoming"
rest        | /my/home/upcoming[/]                       | login      | verify       | 405            | 405                          | 405                          | 405                           | 405            |
GET         | /my/home/join-requests[/]                  | login      | verify       | 302 /my        | 302 /my                      | 302 /my                      | 302 /my                       | 302 /my        |
hx GET      | /my/home/join-requests[/]                  | login      | verify       | nothing        | nothing                      | in                           | nothing                       | nothing        | part "newcomer@example.test"
rest        | /my/home/join-requests[/]                  | login      | verify       | 405            | 405                          | 405                          | 405                           | 405            |
GET         | /my/home/org-creation[/]                   | login      | verify       | 302 /my        | 302 /my                      | 302 /my                      | 302 /my                       | 302 /my        |
hx GET      | /my/home/org-creation[/]                   | login      | verify       | 404            | 404                          | 404                          | 404                           | in             | part "founder@example.test"
rest        | /my/home/org-creation[/]                   | login      | verify       | 405            | 405                          | 405                          | 405                           | 405            |
any         | /my/streams/acme-stage[/]                  | login      | verify       | 404            | in                           | in                           | 404                           | 404            | page ">Acme stage<"
hx GET POST | /my/streams/acme-stage[/]                  | login      | verify       | 404            | in                           | in                           | 404                           | 404            | part "stream-dashboard-results"
any         | /my/streams/other-stage[/]                 | login      | verify       | 404            | 404                          | 404                          | in                            | 404            | page ">Other stage<"
hx GET POST | /my/streams/other-stage[/]                 | login      | verify       | 404            | 404                          | 404                          | in                            | 404            | part "stream-dashboard-results"
POST        | /my/streams/acme-stage/instance/start[/]   | login      | verify       | 404            | /app/acme-stage/new          | 403                          | 404                           | 404            |
rest        | /my/streams/acme-stage/instance/start[/]   | login      | verify       | 404            | 405                          | 405                          | 404                           | 404            |
POST        | /my/streams/other-stage/instance/start[/]  | login      | verify       | 404            | 404                          | 404                          | /app/other-stage/new          | 404            |
rest        | /my/streams/other-stage/instance/start[/]  | login      | verify       | 404            | 404                          | 404                          | 405                           | 404            |
GET         | /my/streams/acme-stage/instance/item-1[/]  | login      | verify       | 404            | 302 /app/acme-stage/i/item-1 | 302 /app/acme-stage/i/item-1 | 404                           | 404            |
rest        | /my/streams/acme-stage/instance/item-1[/]  | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
GET         | /my/streams/other-stage/instance/item-2[/] | login      | verify       | 404            | 404                          | 404                          | 302 /app/other-stage/i/item-2 | 404            |
rest        | /my/streams/other-stage/instance/item-2[/] | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/streams/acme-stage/instance/item-2     | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/streams/acme-stage/instance/item-1/x   | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/streams/acme-stage/instance[/]         | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/streams/acme-stage/x                   | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/streams/nope                           | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/streams[/]                             | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/home[/]                                | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/home/nope                              | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my/nope                                   | login      | verify       | 404            | 404                          | 404                          | 404                           | 404            |
any         | /my//streams                               | everybody: 301 /my/streams                                                                                                                                |
any         | /admin//organizations                      | everybody: 301 /admin/organizations                                                                                                                       |
any         | /my/../login                               | everybody: 301 /login                                                                                                                                     |
any         | /%6Dy                                      | login      | verify       | /my/onboarding | in                           | in                           | in                            | in             | page "u-mx-auto my-home"
`},
	{"my Organization's console", `
ask         | address                             | signed out | not verified | no Org         | member | Org admin                | other Org                | Platform Admin | what they get
GET         | /my/organization[/]                 | login      | verify       | /my/onboarding | /my    | /my/organization/profile | /my/organization/profile | /my/onboarding |
rest        | /my/organization[/]                 | login      | verify       | 405            | 405    | 405                      | 405                      | 405            |
GET         | /my/organization/profile[/]         | login      | verify       | 403            | 403    | in                       | in                       | 403            | page "org-admin-panel-profile"
hx GET      | /my/organization/profile[/]         | login      | verify       | 403            | 403    | in                       | in                       | 403            | part "org-admin-panel-profile"
rest        | /my/organization/profile[/]         | login      | verify       | 405            | 405    | 405                      | 405                      | 405            |
GET         | /my/organization/members[/]         | login      | verify       | 403            | 403    | in                       | in                       | 403            | page "org-admin-panel-members"
hx GET      | /my/organization/members[/]         | login      | verify       | 403            | 403    | in                       | in                       | 403            | part "org-admin-panel-members"
rest        | /my/organization/members[/]         | login      | verify       | 405            | 405    | 405                      | 405                      | 405            |
GET POST    | /my/organization/roles[/]           | login      | verify       | 403            | 403    | in                       | in                       | 403            | page "org-admin-panel-roles"
hx GET POST | /my/organization/roles[/]           | login      | verify       | 403            | 403    | in                       | in                       | 403            | part "org-admin-panel-roles"
rest        | /my/organization/roles[/]           | login      | verify       | 403            | 403    | 405                      | 405                      | 403            |
GET         | /my/organization/users[/]           | login      | verify       | 403            | 403    | /my/organization/profile | /my/organization/profile | 403            |
POST        | /my/organization/users[/]           | login      | verify       | 403            | 403    | in                       | in                       | 403            | page "org-admin-panel-members"
hx POST     | /my/organization/users[/]           | login      | verify       | 403            | 403    | in                       | in                       | 403            | part "org-admin-panel-members"
rest        | /my/organization/users[/]           | login      | verify       | 403            | 403    | 405                      | 405                      | 403            |
GET         | /my/organization/logo/acme-logo[/]  | login      | verify       | 403            | 403    | in                       | 404                      | 403            | image/png "acme-logo"
rest        | /my/organization/logo/acme-logo[/]  | login      | verify       | 403            | 403    | 405                      | 405                      | 403            |
GET         | /my/organization/logo/other-logo[/] | login      | verify       | 403            | 403    | 404                      | in                       | 403            | image/png "other-logo"
rest        | /my/organization/logo/other-logo[/] | login      | verify       | 403            | 403    | 405                      | 405                      | 403            |
GET         | /my/organization/logo/a/b           | login      | verify       | 403            | 403    | 404                      | 404                      | 403            |
rest        | /my/organization/logo/a/b           | login      | verify       | 403            | 403    | 405                      | 405                      | 403            |
any         | /my/organization/logo[/]            | login      | verify       | 404            | 404    | 404                      | 404                      | 404            |
any         | /my/organization/nope               | login      | verify       | 404            | 404    | 404                      | 404                      | 404            |
`},
	{"joining and leaving an Organization", `
ask      | address                                | signed out | not verified | no Org         | member         | Org admin       | other Org       | Platform Admin | what they get
GET      | /my/onboarding[/]                      | login      | verify       | in             | /my            | /my             | /my             | in             | page "<h1>Get started</h1>"
POST     | /my/onboarding[/]                      | login      | verify       | 400            | /my            | /my             | /my             | 400            |
rest     | /my/onboarding[/]                      | login      | verify       | 405            | /my            | /my             | /my             | 405            |
GET POST | /my/onboarding/join[/]                 | login      | verify       | in             | /my            | /my             | /my             | in             | page "<h1>Join an organization</h1>"
rest     | /my/onboarding/join[/]                 | login      | verify       | 405            | /my            | /my             | /my             | 405            |
GET POST | /my/onboarding/request-organization[/] | login      | verify       | in             | /my            | /my             | /my             | in             | page "<h1>Request a new organization</h1>"
rest     | /my/onboarding/request-organization[/] | login      | verify       | 405            | /my            | /my             | /my             | 405            |
any      | /my/onboarding/nope                    | login      | verify       | 404            | 404            | 404             | 404             | 404            |
POST     | /my/leave-organization[/]              | login      | verify       | /my/onboarding | /my/onboarding | /my{sole admin} | /my{sole admin} | /my/onboarding |
rest     | /my/leave-organization[/]              | login      | verify       | 405            | 405            | 405             | 405             | 405            |
`},
	{"Platform Admin's console", `
ask         | address                                         | signed out | not verified | no Org | member | Org admin | other Org | Platform Admin       | what they get
GET         | /admin[/]                                       | login      | verify       | 403    | 403    | 403       | 403       | /admin/organizations |
rest        | /admin[/]                                       | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET POST    | /admin/organizations[/]                         | login      | verify       | 403    | 403    | 403       | 403       | in                   | page "platform-admin-results"
hx GET POST | /admin/organizations[/]                         | login      | verify       | 403    | 403    | 403       | 403       | in                   | part "platform-admin-results"
rest        | /admin/organizations[/]                         | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/organizations/logo/acme-logo[/]          | login      | verify       | 403    | 403    | 403       | 403       | in                   | image/png "acme-logo"
rest        | /admin/organizations/logo/acme-logo[/]          | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/organizations/logo/nope                  | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
rest        | /admin/organizations/logo/nope                  | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/organizations/logo/                      | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
rest        | /admin/organizations/logo/                      | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
any         | /admin/organizations/logo                       | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/organizations/x                          | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
GET         | /admin/stages                                   | login      | verify       | 403    | 403    | 403       | 403       | in                   | page "platform-admin-stage-results"
hx GET      | /admin/stages                                   | login      | verify       | 403    | 403    | 403       | 403       | in                   | part "platform-admin-stage-results"
rest        | /admin/stages                                   | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/streams                                  | login      | verify       | 403    | 403    | 403       | 403       | in                   | page "platform-admin-streams"
hx GET      | /admin/streams                                  | login      | verify       | 403    | 403    | 403       | 403       | in                   | part "platform-admin-streams"
rest        | /admin/streams                                  | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/streams/calculated/other--other-stage[/] | login      | verify       | 403    | 403    | 403       | 403       | in                   | page "Text for the public"
hx GET      | /admin/streams/calculated/other--other-stage[/] | login      | verify       | 403    | 403    | 403       | 403       | in                   | part "Text for the public"
POST        | /admin/streams/calculated/other--other-stage[/] | login      | verify       | 403    | 403    | 403       | 403       | 400                  |
rest        | /admin/streams/calculated/other--other-stage[/] | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET POST    | /admin/streams/calculated/nope                  | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
rest        | /admin/streams/calculated/nope                  | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
any         | /admin/streams/calculated/a/b                   | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/streams/calculated[/]                    | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
GET         | /admin/streams/org/acme/acme-stage[/]           | login      | verify       | 403    | 403    | 403       | 403       | in                   | page ">Acme stage<"
hx GET      | /admin/streams/org/acme/acme-stage[/]           | login      | verify       | 403    | 403    | 403       | 403       | in                   | part "stream-dashboard-results"
rest        | /admin/streams/org/acme/acme-stage[/]           | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/streams/org/acme/acme-stage/item-1[/]    | login      | verify       | 403    | 403    | 403       | 403       | in                   | page "Instance: item-1"
rest        | /admin/streams/org/acme/acme-stage/item-1[/]    | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/streams/org/acme/other-stage             | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
rest        | /admin/streams/org/acme/other-stage             | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
GET         | /admin/streams/org/acme/acme-stage/item-2       | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
rest        | /admin/streams/org/acme/acme-stage/item-2       | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
any         | /admin/streams/org/acme/acme-stage/item-1/x     | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/streams/org/acme                         | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/streams/org                              | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/streams/x                                | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/streams/                                 | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
GET         | /admin/categories                               | login      | verify       | 403    | 403    | 403       | 403       | in                   | page "platform-admin-categories"
hx GET      | /admin/categories                               | login      | verify       | 403    | 403    | 403       | 403       | in                   | part "platform-admin-categories"
POST        | /admin/categories                               | login      | verify       | 403    | 403    | 403       | 403       | 400                  |
rest        | /admin/categories                               | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
POST        | /admin/categories/supply-chain/subcategories[/] | login      | verify       | 403    | 403    | 403       | 403       | 400                  |
rest        | /admin/categories/supply-chain/subcategories[/] | login      | verify       | 403    | 403    | 403       | 403       | 405                  |
any         | /admin/categories/supply-chain/x                | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/categories/x                             | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
any         | /admin/categories/                              | login      | verify       | 403    | 403    | 403       | 403       | 404                  |
`},
	{"the Org app", `
ask      | address                  | signed out | not verified | no Org | member | Org admin | other Org | Platform Admin | what they get
GET HEAD | /app[/]                  | login      | verify       | in     | in     | in        | in        | in             | text/html; charset=utf-8 "org app"
rest     | /app[/]                  | everybody: 405                                                                       |
GET HEAD | /app/acme-stage/i/item-1 | login      | verify       | in     | in     | in        | in        | in             | text/html; charset=utf-8 "org app"
rest     | /app/acme-stage/i/item-1 | everybody: 405                                                                       |
GET HEAD | /app/app.js              | login      | verify       | in     | in     | in        | in        | in             | text/javascript; charset=utf-8 "org app script"
rest     | /app/app.js              | everybody: 405                                                                       |
GET HEAD | /app/nope.js             | login      | verify       | 404    | 404    | 404       | 404       | 404            |
rest     | /app/nope.js             | everybody: 405                                                                       |
`},
	{"the Org app's API", `
ask      | address                                   | signed out | not verified | no Org | member | Org admin | other Org | Platform Admin | what they get
GET HEAD | /api/org/streams[/]                       | 401        | 403          | 403    | in     | in        | nothing   | 403            | application/json "acme-stage"
rest     | /api/org/streams[/]                       | everybody: 405                                                                       |
GET HEAD | /api/org/streams?org=acme                 | 401        | 403          | 403    | in     | in        | nothing   | in             | application/json "acme-stage"
rest     | /api/org/streams?org=acme                 | everybody: 405                                                                       |
GET HEAD | /api/org/domain[/]?{item}                 | 401        | 403          | 403    | in     | in        | 404       | in             | application/json "item-1"
rest     | /api/org/domain[/]?{item}                 | everybody: 405                                                                       |
GET HEAD | /api/org/timeline[/]?{item}               | 401        | 403          | 403    | in     | in        | 404       | in             | application/json "item-1"
rest     | /api/org/timeline[/]?{item}               | everybody: 405                                                                       |
GET HEAD | /api/org/passports[/]?{item}              | 401        | 403          | 403    | in     | in        | 404       | in             | application/json "passports"
rest     | /api/org/passports[/]?{item}              | everybody: 405                                                                       |
GET      | /api/org/events[/]?{item}                 | 401        | 403          | 403    | in     | in        | 404       | in             | text/event-stream "domain-revision"
rest     | /api/org/events[/]?{item}                 | everybody: 405                                                                       |
GET HEAD | /api/org/task-form[/]?{photo}             | 401        | 403          | 403    | in     | in        | 404       | in             | application/json "photo"
rest     | /api/org/task-form[/]?{photo}             | everybody: 405                                                                       |
POST     | /api/org/task-form/numbering[/]?{photo}   | 401        | 403          | 403    | in     | in        | 404       | in             | application/json "{}"
rest     | /api/org/task-form/numbering[/]?{photo}   | everybody: 405                                                                       |
GET HEAD | /api/org/task-recap[/]?{start}            | 401        | 403          | 403    | in     | in        | 404       | in             | application/json "submission"
rest     | /api/org/task-recap[/]?{start}            | everybody: 405                                                                       |
POST     | /api/org/commit[/]?{photo}                | 401        | 403          | 403*   | 400*   | 400*      | 404*      | 400*           | application/json "code"
rest     | /api/org/commit[/]?{photo}                | everybody: 405*                                                                      | application/json "method-not-allowed"
POST     | /api/org/qr-resolve[/]?{photo}            | 401        | 403          | 403    | 422*   | 422*      | 404       | 422*           | application/json "no-rule"
rest     | /api/org/qr-resolve[/]?{photo}            | everybody: 405                                                                       |
GET HEAD | /api/org/input-candidates[/]?{input}      | 401        | 403          | 403    | in     | in        | 404       | in             | application/json "items"
rest     | /api/org/input-candidates[/]?{input}      | everybody: 405                                                                       |
POST     | /api/org/input-resolve[/]                 | 401        | 403          | 403    | 422*   | 422*      | 404       | 403            | application/json "error"
rest     | /api/org/input-resolve[/]                 | everybody: 405                                                                       |
POST     | /api/org/files[/]?{photo}                 | 401        | 403          | 403*   | 400*   | 400*      | 404*      | 400*           | application/json "code"
rest     | /api/org/files[/]?{photo}                 | everybody: 405*                                                                      | application/json "method-not-allowed"
GET HEAD | /api/org/files/{file}[/]?{item}           | 401        | 403          | 404    | in     | in        | 404       | in             | image/png "photo of item-1"
rest     | /api/org/files/{file}[/]?{item}           | everybody: 405                                                                       |
GET HEAD | /api/org/files/nope?{item}                | 401        | 403          | 404    | 404    | 404       | 404       | 404            |
rest     | /api/org/files/nope?{item}                | everybody: 405                                                                       |
GET HEAD | /api/org/artifacts/{artifact}[/]?org=acme | 401        | 403          | 403    | in     | in        | 403       | in             | application/pdf "artifact of acme"
rest     | /api/org/artifacts/{artifact}[/]?org=acme | everybody: 405                                                                       |
GET HEAD | /api/org/artifacts/nope?org=acme          | 401        | 403          | 403    | 404    | 404       | 404       | 404            |
rest     | /api/org/artifacts/nope?org=acme          | everybody: 405                                                                       |
any      | /api/org/artifacts[/]                     | everybody: 404                                                                       |
any      | /api/org/nope                             | everybody: 404                                                                       |
any      | /api/org/                                 | everybody: 404                                                                       |
any      | /api/org                                  | everybody: 301 /api/org/                                                             |
`},
	{"a slash written as %2F", `
ask    | address                                    | signed out | not verified | no Org  | member                       | Org admin                    | other Org | Platform Admin | what they get
any    | /app%2Fx                                   | everybody: 404                                                                                                                 |
any    | /login%2F                                  | everybody: 404                                                                                                                 |
any    | /my%2Fstreams                              | everybody: 404                                                                                                                 |
GET    | /streams/glass%2Fx                         | everybody: 404                                                                                                                 |
rest   | /streams/glass%2Fx                         | everybody: 405                                                                                                                 |
GET    | /organization/logo/acme%2Fx                | everybody: 404                                                                                                                 |
rest   | /organization/logo/acme%2Fx                | everybody: 405                                                                                                                 |
any    | /my/home%2Fupcoming                        | login      | verify       | 404     | 404                          | 404                          | 404       | 404            |
any    | /my/streams/acme-stage%2Fx                 | login      | verify       | 404     | 404                          | 404                          | 404       | 404            |
any    | /my/streams/acme-stage/instance/a%2Fb      | login      | verify       | 404     | 404                          | 404                          | 404       | 404            |
any    | /my/streams/acme-stage%2Finstance%2Fitem-1 | login      | verify       | 404     | 404                          | 404                          | 404       | 404            |
any    | /my/organization%2Fprofile                 | login      | verify       | 404     | 404                          | 404                          | 404       | 404            |
GET    | /my/organization/logo/a%2Fb                | login      | verify       | 403     | 403                          | 404                          | 404       | 403            |
rest   | /my/organization/logo/a%2Fb                | login      | verify       | 403     | 403                          | 405                          | 405       | 403            |
any    | /admin/organizations/logo%2Facme-logo      | login      | verify       | 403     | 403                          | 403                          | 403       | 404            |
GET    | /admin/organizations/logo/a%2Fb            | login      | verify       | 403     | 403                          | 403                          | 403       | 404            |
rest   | /admin/organizations/logo/a%2Fb            | login      | verify       | 403     | 403                          | 403                          | 403       | 405            |
any    | /admin/streams/org/acme%2Facme-stage       | login      | verify       | 403     | 403                          | 403                          | 403       | 404            |
`},
}

var shorthand = map[string]string{
	"{passport}":   "/01/09506000134352/10/LOT/21/1",
	"{open}":       sha256Of("photo of item-1"),
	"{kept}":       sha256Of("kept photo of item-1"),
	"{link}":       "userId=new@example.test&secret=right",
	"{bad link}":   "userId=new@example.test&secret=wrong",
	"{invitation}": "teamId=acme&membershipId=1",
	"{verified}":   "?notice=home_notice_email_verified",
	"{failed}":     "?notice=verify_notice_failed",
	"{sole admin}": "?home_error=home_leave_sole_admin",
	"{item}":       "org=acme&stream=acme-stage&instance=item-1",
	"{start}":      "org=acme&stream=acme-stage&instance=item-1&jobId=work&jobInstanceId=item-1&taskId=start",
	"{photo}":      "org=acme&stream=acme-stage&instance=item-1&jobId=work&jobInstanceId=item-1&taskId=photo&field=photo",
	"{input}":      "org=acme&stream=acme-stage&kind=item&field=source",
	"{artifact}":   strings.Repeat("a", 32),
}

func sha256Of(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }

const apiBody = `{"stream": "acme-stage", "kind": "item", "field": "source", "raw": "item-1"}`

type answerKind struct {
	// contentType is empty when the server leaves it to net/http, which guesses it from the body.
	contentType string
	vary        string
	wholePage   bool
	// refusalVary is the Vary of a plain refusal in the same row.
	refusalVary string
}

// A name that is not here is the Content-Type of an answer without Vary.
var answerKinds = map[string]answerKind{
	"page":           {vary: "Cookie, Accept-Language", wholePage: true},
	"part":           {vary: "Cookie, Accept-Language"},
	"html part":      {vary: "Cookie, Accept-Language", contentType: "text/html; charset=utf-8"},
	"passport page":  {vary: "Cookie, Cookie, Accept-Language", wholePage: true},
	"passport chain": {vary: "Cookie", contentType: "application/json", refusalVary: "Cookie"},
}

func TestRoutes(t *testing.T) {
	app := appUnderTest(t)
	areaOf := map[string]string{}
	for _, part := range routes {
		t.Run(part.area, func(t *testing.T) {
			visitors, addresses, rows := readRoutes(t, part.table)
			for _, address := range addresses {
				if other, listed := areaOf[address]; listed {
					t.Errorf("%s is also listed under %q", address, other)
				}
				areaOf[address] = part.area
				for _, method := range []string{"GET", "HEAD", "POST", "PUT", "DELETE", "hx GET", "hx POST"} {
					row, err := rowFor(rows[address], method)
					if err != nil {
						t.Errorf("%s %s: %v", method, address, err)
						continue
					}
					for i, visitor := range visitors {
						got := app.ask(t, visitor, method, address)
						if wrong := got.differsFrom(row, i, method, long(address)); wrong != "" {
							t.Errorf("%s %s, %s: want %s, but %s", method, address, visitor, row.gets[i], wrong)
						}
					}
				}
			}
		})
	}
}

type routeRow struct {
	methods       []string // "hx" first when only for HTMX
	gets          []string // one for each visitor
	answer, shows string
}

func readRoutes(t *testing.T, table string) (visitors, addresses []string, rows map[string][]routeRow) {
	t.Helper()
	rows = map[string][]routeRow{}
	for i, line := range strings.Split(strings.TrimSpace(table), "\n") {
		cells := strings.Split(line, "|")
		for i, cell := range cells {
			cells[i] = strings.TrimSpace(cell)
		}
		last := len(cells) - 1
		row := routeRow{methods: strings.Fields(cells[0]), gets: cells[2:last]}
		if i == 0 {
			visitors = row.gets
			continue
		}
		if all, everybody := strings.CutPrefix(row.gets[0], "everybody: "); everybody && len(row.gets) == 1 {
			row.gets = slices.Repeat([]string{all}, len(visitors))
		}
		if len(row.gets) != len(visitors) {
			t.Fatalf("%d cells for %d visitors: %s", len(row.gets), len(visitors), line)
		}
		if answer, shows, found := strings.Cut(cells[last], ` "`); found {
			row.answer, row.shows = answer, strings.TrimSuffix(shows, `"`)
		}
		before, optional, _ := strings.Cut(cells[1], "[")
		optional, after, _ := strings.Cut(optional, "]")
		for _, address := range slices.Compact([]string{before + after, before + optional + after}) {
			if !slices.Contains(addresses, address) {
				addresses = append(addresses, address)
			}
			rows[address] = append(rows[address], row)
		}
	}
	return visitors, addresses, rows
}

func rowFor(rows []routeRow, method string) (routeRow, error) {
	name, htmx := strings.CutPrefix(method, "hx ")
	var found []routeRow
	for _, row := range rows {
		if slices.Contains(row.methods, name) && slices.Contains(row.methods, "hx") == htmx {
			found = append(found, row)
		}
	}
	if len(found) == 0 && htmx {
		return rowFor(rows, name)
	}
	if len(found) == 0 {
		for _, row := range rows {
			if slices.Contains(row.methods, "any") || slices.Contains(row.methods, "rest") {
				found = append(found, row)
			}
		}
	}
	if len(found) != 1 {
		return routeRow{}, fmt.Errorf("%d rows, want one", len(found))
	}
	return found[0], nil
}

type routesApp struct {
	http.Handler
	rows     []router.Route
	sessions map[string]string // by visitor
	file     string            // the id of a file that item-1 shows
}

func long(text string) string {
	for short, long := range shorthand {
		text = strings.ReplaceAll(text, short, long)
	}
	return text
}

func (app routesApp) ask(t *testing.T, visitor, method, address string) *routeAnswer {
	t.Helper()
	method, htmx := strings.CutPrefix(method, "hx ")
	contentType, body := "application/x-www-form-urlencoded", ""
	if method == http.MethodPost && strings.HasPrefix(address, "/api/org/") {
		contentType, body = "application/json", apiBody
	}
	ctx, hangUp := context.WithCancel(t.Context())
	defer hangUp()
	req := httptest.NewRequest(method, strings.ReplaceAll(long(address), "{file}", app.file), strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", contentType)
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	if visitor != "signed out" {
		session, known := app.sessions[visitor]
		if !known {
			t.Fatalf("no session for the visitor %q", visitor)
		}
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	}
	got := &routeAnswer{httptest.NewRecorder(), hangUp}
	app.ServeHTTP(got, req)
	return got
}

type routeAnswer struct {
	*httptest.ResponseRecorder
	hangUp func()
}

func (a *routeAnswer) Write(b []byte) (int, error) {
	// The recorder guesses a missing Content-Type from the first bytes written, unlike
	// net/http, unless the key is there.
	a.Header()["Content-Type"] = a.Header()["Content-Type"]
	return a.ResponseRecorder.Write(b)
}

// Flush leaves an event stream after its first event; nothing else is flushed.
func (a *routeAnswer) Flush() { a.hangUp() }

// differsFrom says what is not as the row promises, or nothing.
func (a *routeAnswer) differsFrom(row routeRow, visitor int, method, address string) string {
	kind, known := answerKinds[row.answer]
	if !known {
		kind = answerKind{contentType: row.answer}
	}
	method = strings.TrimPrefix(method, "hx ")
	gets := row.gets[visitor]
	status, location, shown := http.StatusSeeOther, "", false
	switch code, to, _ := strings.Cut(gets, " "); {
	case gets == "in", gets == "nothing":
		status, shown = http.StatusOK, true
	case gets == "login":
		location = "/login?next=" + url.QueryEscape(address)
	case gets == "verify":
		location = "/verify"
	case strings.HasPrefix(gets, "/"):
		location = gets
	default:
		number, star := strings.CutSuffix(code, "*")
		status, _ = strconv.Atoi(number)
		location, shown = to, star
	}
	location = long(location)

	contentType, vary := "text/plain; charset=utf-8", kind.refusalVary
	switch {
	case shown:
		contentType, vary = kind.contentType, kind.vary
	case location != "" && (method == http.MethodGet || method == http.MethodHead):
		contentType = "text/html; charset=utf-8"
	case location != "":
		contentType = ""
	}
	var wrong []string
	header, body := a.Result().Header, a.Body.String()
	compare := func(what string, got, want any) {
		if got != want {
			wrong = append(wrong, fmt.Sprintf("%s is %q, not %q", what, fmt.Sprint(got), fmt.Sprint(want)))
		}
	}
	compare("the status", a.Code, status)
	compare("Location", header.Get("Location"), location)
	compare("Content-Type", header.Get("Content-Type"), contentType)
	compare("Vary", strings.Join(header.Values("Vary"), ", "), vary)
	compare("Allow", strings.Join(header.Values("Allow"), ", "), "")
	if shown && method != http.MethodHead {
		if row.shows == "" || strings.Contains(body, row.shows) == (gets == "nothing") {
			wrong = append(wrong, fmt.Sprintf("the body is not right about %q: %.200s", row.shows, body))
		}
		if kind.contentType == "" {
			compare("a whole page", strings.Contains(body, "<title>"), kind.wholePage)
		}
	}
	return strings.Join(wrong, "; ")
}

// appUnderTest is the only part of this file that knows how the server is built.
func appUnderTest(t *testing.T) routesApp {
	t.Helper()
	artifacts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Attesta-Org", "acme")
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("artifact of acme"))
	}))
	t.Cleanup(artifacts.Close)
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")

	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	people, sessions := map[string]access.User{}, map[string]string{}
	for visitor, user := range map[string]access.User{
		"not verified": {Email: "unverified@acme.test", OrgSlug: "acme", RoleSlugs: []string{"org-admin", "operator"}},
		"no Org":       {Email: "new@example.test", EmailVerified: true},
		"member":       {Email: "member@acme.test", EmailVerified: true, OrgSlug: "acme", RoleSlugs: []string{"operator"}},
		"Org admin":    {Email: "admin@acme.test", EmailVerified: true, OrgSlug: "acme", RoleSlugs: []string{"org-admin"}},
		"other Org":    {Email: "admin@other.test", EmailVerified: true, OrgSlug: "other", RoleSlugs: []string{"org-admin", "operator"}},
		"invited":      {Email: "new@example.test"},
	} {
		people[visitor], sessions[visitor] = user, visitor
	}
	idp := accesstest.PeopleAsGiven(now, people)
	currentUser := idp.GetCurrentUserFunc
	idp.GetCurrentUserFunc = func(ctx context.Context, secret string) (identity.User, error) {
		user, err := currentUser(ctx, secret)
		user.MembershipID = "membership of " + user.Email
		return user, err
	}
	idp.GetUserByIDFunc = func(ctx context.Context, id string) (identity.User, error) {
		switch id {
		case "new@example.test":
			return currentUser(ctx, "invited")
		case "confirmed@example.test":
			return identity.User{ID: id, Email: id, EmailVerified: true}, nil
		}
		return identity.User{}, identity.ErrNotFound
	}
	idp.CompleteEmailVerificationFunc = func(_ context.Context, _, secret string) error {
		if secret != "right" {
			return identity.ErrUnauthorized
		}
		return nil
	}
	idp.AcceptInviteFunc = func(_ context.Context, _, _, userID, secret string) (identity.Session, error) {
		if secret != "right" {
			return identity.Session{}, identity.ErrUnauthorized
		}
		return identitytest.Session("invited", userID, now.Add(time.Hour)), nil
	}
	organizations := []identity.Org{
		{ID: "acme", Slug: "acme", Name: "Acme", LogoFileID: "acme-logo"},
		{ID: "other", Slug: "other", Name: "Other", LogoFileID: "other-logo"},
	}
	idp.ListOrganizationsFunc = func(context.Context) ([]identity.Org, error) { return organizations, nil }
	idp.GetOrganizationBySlugFunc = func(_ context.Context, slug string) (*identity.Org, error) {
		for _, o := range organizations {
			if o.Slug == slug {
				return &o, nil
			}
		}
		return nil, identity.ErrNotFound
	}
	idp.GetOrganizationLogoFunc = func(_ context.Context, id string) (identity.File, error) {
		if id != "acme-logo" && id != "other-logo" {
			return identity.File{}, identity.ErrNotFound
		}
		return identity.File{ID: id, ContentType: "image/png", Data: []byte(id)}, nil
	}

	server := newTestServer(t, now, idp)
	server.mayDoTask = uploadsByRole{}
	server.settings.orgHTTP = org.NewSidecarHttpPort(artifacts.URL, "", nil)
	server.settings.signing = signingtest.Keys(t, "https://attesta.example")
	server.settings.appFolder = filepath.Join("..", "app", "build")
	seedCategories(t, server.taxonomy)
	_, joinErr := server.requests.InsertJoinRequest(t.Context(), affiliation.JoinRequest{
		RequesterUserID: "newcomer", RequesterEmail: "newcomer@example.test", OrgSlug: "acme", CreatedAt: now,
	})
	_, foundErr := server.requests.InsertOrganizationCreationRequest(t.Context(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "founder", RequesterEmail: "founder@example.test", ProposedName: "New", ProposedSlug: "new", CreatedAt: now,
	})
	if err := errors.Join(joinErr, foundErr); err != nil {
		t.Fatal(err)
	}
	sessions["Platform Admin"] = accesstest.PlatformAdminSession()

	acme, other := org.Scope{Org: "acme", Stream: "acme-stage"}, org.Scope{Org: "other", Stream: "other-stage"}
	putStage(t, server, other, testStage{Title: "Other stage"})
	putItems(t, server, other, "item-2")
	cfg, err := org.ParseOrgConfigYAML([]byte(routesStageYAML))
	if err != nil {
		t.Fatal(err)
	}
	save := func(content string) org.Upload {
		upload, err := server.records.files.Save(t.Context(), org.Upload{
			Org: acme.Org, Stream: acme.Stream, JobID: "work", JobInstanceID: "item-1", TaskID: "photo", Field: "photo",
			UserID: "member@acme.test", Name: "photo.png", Type: "image/png", UploadedAt: now,
		}, strings.NewReader(content), 100, nil)
		if err != nil {
			t.Fatal(err)
		}
		return upload
	}
	upload, kept := save("photo of item-1"), save("kept photo of item-1")
	if err := errors.Join(
		server.records.configs.Put(t.Context(), acme, "1", cfg),
		server.records.configs.SetActiveVersion(t.Context(), acme, "1"),
	); err != nil {
		t.Fatal(err)
	}
	domain := org.EmptyDomain()
	domain.Entities["item"] = org.EntityMap{"item-1": {"label": "item-1"}}
	domain.JobInstances = []org.JobInstance{{JobID: "work", ID: "item-1", Label: "item-1"}}
	domain.Submissions = []org.Submission{{
		JobID: "work", TaskID: "start", JobInstanceID: "item-1", Files: []string{upload.ID},
		Timestamp: now.Format(time.RFC3339), UserID: "member@acme.test",
	}}
	if err := server.records.domains.Put(t.Context(), acme, domain); err != nil {
		t.Fatal(err)
	}
	if err := server.records.passports.Create(t.Context(), org.DPPRecord{
		Org: acme.Org, Stream: acme.Stream, SubjectID: "item-1", GTIN: "09506000134352", Lot: "LOT", Serial: "1",
		ProductName: "Acme widget", ConfigVersion: "1", IssuedAt: now.Format(time.RFC3339), DigitalLink: untp.URL("09506000134352", "LOT", "1"),
		Files: []org.PassportFile{
			{Label: "Photo", Type: upload.Type, Size: upload.Size, SHA256: upload.SHA256, FileID: upload.ID, Public: true},
			{Label: "Kept photo", Type: kept.Type, Size: kept.Size, SHA256: kept.SHA256, FileID: kept.ID},
		},
	}); err != nil {
		t.Fatal(err)
	}
	publish(t, server, "acme--acme-stage", streams.Text{Names: localized.Text{"en": "Glass"}, Descriptions: localized.Text{"en": "About glass"}})

	root := t.TempDir()
	for name, content := range map[string]string{
		"web/dist/site.css":             "body {}",
		"app/build/index.html":          "<html>org app</html>",
		"app/build/app.js":              "org app script",
		"server/gen/http/openapi3.json": `{"openapi": "3.0.3"}`,
		"server/gen/http/openapi3.yaml": "openapi: 3.0.3",
	} {
		path := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(filepath.Join(root, "server"))
	rows := assemble(server.parts)
	return routesApp{Handler: router.New(rows...), rows: rows, sessions: sessions, file: upload.ID}
}

const routesStageYAML = `
id: acme-stage
org: acme
timezone: Europe/Rome
domain:
    entities:
        item:
            fields: [label, photo]
            inputs:
                source: {from: other/other-stage, min: 1, label: {one: Source, other: Sources}}
stream:
    key: acme-stage
    title: Acme stage
    instance: {job: work}
    steps: [{job: work}]
steps:
    work:
        repeatable: true
        title: Work
        startLabel: Start
        instanceId: $.id
        label: $.id
        substeps:
            - id: start
              title: Start
              roles: [operator]
              schema:
                  type: object
                  additionalProperties: false
                  properties:
                      id: {type: string, minLength: 1}
                  required: [id]
              onSubmit:
                  transform:
                      - {op: mint, entity: item, as: item, id: $.id, set: {label: $.id}}
            - id: photo
              title: Photo
              roles: [operator]
              schema:
                  type: object
                  additionalProperties: false
                  properties:
                      photo: {type: string, format: file}
              onSubmit:
                  transform:
                      - {op: patch, entity: item, as: item, id: $instance.id, set: {photo: $.photo}}
`
