package design

import . "goa.design/goa/v3/dsl"

var _ = API("attesta", func() {
	Title("Attesta")
	Description("Contract for Attesta stage, admin, account and Digital Product Passport addresses.")
	Server("attesta", func() {
		Host("development", func() {
			URI("http://localhost:3000")
		})
	})
})

var _ = Service("stages", func() {
	Description("Public homepage, signed-in home and the stages of an Organization.")

	Method("home", func() {
		Description("Public homepage (unauthenticated landing page).")
		Result(Empty)
		HTTP(func() {
			GET("/")
			Response(StatusOK)
		})
	})

	Method("appHome", func() {
		Description("Signed-in home.")
		Result(Empty)
		HTTP(func() {
			GET("/my")
			Response(StatusOK)
			Response(StatusSeeOther)
		})
	})

	Method("stage", func() {
		Description("Page of one stage of the viewer's Organization.")
		Payload(func() {
			Field(1, "key", String)
			Required("key")
		})
		Result(Empty)
		HTTP(func() {
			GET("/my/streams/{key}")
			Response(StatusOK)
			Response(StatusSeeOther)
			Response(StatusNotFound)
		})
	})

	Method("startStreamInstance", func() {
		Description("Redirects to the form in /app that starts a stream instance.")
		Payload(func() {
			Field(1, "key", String)
			Required("key")
		})
		Result(Empty)
		HTTP(func() {
			POST("/my/streams/{key}/instance/start")
			Response(StatusSeeOther)
			Response(StatusForbidden)
			Response(StatusNotFound)
		})
	})

	Method("openStreamInstance", func() {
		Description("Redirects to the stream instance in /app.")
		Payload(func() {
			Field(1, "key", String)
			Field(2, "instance_id", String)
			Required("key", "instance_id")
		})
		Result(Empty)
		HTTP(func() {
			GET("/my/streams/{key}/instance/{instance_id}")
			Response(StatusFound)
			Response(StatusSeeOther)
			Response(StatusNotFound)
		})
	})
})

var _ = Service("auth", func() {
	Description("Account, session, invite, and password recovery pages.")

	Method("loginPage", func() {
		Result(Empty)
		HTTP(func() {
			GET("/login")
			Response(StatusOK)
			Response(StatusSeeOther)
		})
	})

	Method("login", func() {
		Result(Empty)
		HTTP(func() {
			POST("/login")
			Response(StatusSeeOther)
			Response(StatusUnauthorized)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("signupPage", func() {
		Result(Empty)
		HTTP(func() {
			GET("/signup")
			Response(StatusOK)
			Response(StatusSeeOther)
			Response(StatusNotFound)
		})
	})

	Method("signup", func() {
		Result(Empty)
		HTTP(func() {
			POST("/signup")
			Response(StatusSeeOther)
			Response(StatusBadRequest)
			Response(StatusNotFound)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("logout", func() {
		Result(Empty)
		HTTP(func() {
			POST("/logout")
			Response(StatusSeeOther)
			Response(StatusMethodNotAllowed)
		})
	})

	Method("acceptInvite", func() {
		Payload(func() {
			Field(1, "teamId", String)
			Field(2, "membershipId", String)
			Field(3, "userId", String)
			Field(4, "secret", String)
			Required("teamId", "membershipId", "userId", "secret")
		})
		Result(Empty)
		HTTP(func() {
			GET("/invite/accept")
			Param("teamId")
			Param("membershipId")
			Param("userId")
			Param("secret")
			Response(StatusSeeOther)
			Response(StatusBadRequest)
			Response(StatusNotFound)
			Response(StatusInternalServerError)
		})
	})

	Method("invitePasswordPage", func() {
		Result(Empty)
		HTTP(func() {
			GET("/invite/password")
			Response(StatusOK)
			Response(StatusNotFound)
			Response(StatusUnauthorized)
		})
	})

	Method("setInvitePassword", func() {
		Result(Empty)
		HTTP(func() {
			POST("/invite/password")
			Response(StatusSeeOther)
			Response(StatusBadRequest)
			Response(StatusNotFound)
			Response(StatusUnauthorized)
			Response(StatusInternalServerError)
		})
	})

	Method("resetPage", func() {
		Result(Empty)
		HTTP(func() {
			GET("/reset")
			Response(StatusOK)
		})
	})

	Method("requestReset", func() {
		Result(Empty)
		HTTP(func() {
			POST("/reset")
			Response(StatusOK)
			Response(StatusBadRequest)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("resetConfirmPage", func() {
		Payload(func() {
			Field(1, "userId", String)
			Field(2, "secret", String)
			Required("userId", "secret")
		})
		Result(Empty)
		HTTP(func() {
			GET("/reset/confirm")
			Param("userId")
			Param("secret")
			Response(StatusOK)
			Response(StatusBadRequest)
		})
	})

	Method("confirmReset", func() {
		Payload(func() {
			Field(1, "userId", String)
			Field(2, "secret", String)
			Required("userId", "secret")
		})
		Result(Empty)
		HTTP(func() {
			POST("/reset/confirm")
			Param("userId")
			Param("secret")
			Response(StatusSeeOther)
			Response(StatusBadRequest)
			Response(StatusInternalServerError)
		})
	})
})

var _ = Service("admin", func() {
	Description("Platform and organization administration endpoints.")

	Method("platformOrgs", func() {
		Payload(func() {
			Field(1, "q", String)
			Field(2, "page", Int)
		})
		Result(Empty)
		HTTP(func() {
			GET("/admin/organizations")
			Param("q")
			Param("page")
			Response(StatusOK)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusInternalServerError)
		})
	})

	Method("platformOrgAction", func() {
		Result(Empty)
		HTTP(func() {
			POST("/admin/organizations")
			Response(StatusOK)
			Response(StatusSeeOther)
			Response(StatusBadRequest)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusInternalServerError)
		})
	})

	Method("platformOrgLogo", func() {
		Payload(func() {
			Field(1, "logo_id", String)
			Required("logo_id")
		})
		Result(Empty)
		HTTP(func() {
			GET("/admin/organizations/logo/{logo_id}")
			Response(StatusOK)
			Response(StatusNotFound)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
		})
	})

	Method("orgAdminProfile", func() {
		Result(Empty)
		HTTP(func() {
			GET("/my/organization/profile")
			Response(StatusOK)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("orgAdminMembers", func() {
		Result(Empty)
		HTTP(func() {
			GET("/my/organization/members")
			Response(StatusOK)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("orgAdminUsers", func() {
		Result(Empty)
		HTTP(func() {
			// Legacy entry: GET redirects to /my/organization/profile.
			GET("/my/organization/users")
			Response(StatusSeeOther)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("orgAdminUserAction", func() {
		Result(Empty)
		HTTP(func() {
			POST("/my/organization/users")
			Response(StatusOK)
			Response(StatusSeeOther)
			Response(StatusBadRequest)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("orgAdminRoles", func() {
		Result(Empty)
		HTTP(func() {
			GET("/my/organization/roles")
			Response(StatusOK)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusInternalServerError)
		})
	})

	Method("orgAdminRoleAction", func() {
		Result(Empty)
		HTTP(func() {
			POST("/my/organization/roles")
			Response(StatusSeeOther)
			Response(StatusBadRequest)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
			Response(StatusServiceUnavailable)
			Response(StatusInternalServerError)
		})
	})

	Method("orgAdminLogo", func() {
		Payload(func() {
			Field(1, "logo_id", String)
			Required("logo_id")
		})
		Result(Empty)
		HTTP(func() {
			GET("/my/organization/logo/{logo_id}")
			Response(StatusOK)
			Response(StatusNotFound)
			Response(StatusUnauthorized)
			Response(StatusForbidden)
		})
	})

	Method("organizationLogo", func() {
		Payload(func() {
			Field(1, "org_slug", String)
			Required("org_slug")
		})
		Result(Empty)
		HTTP(func() {
			GET("/organization/logo/{org_slug}")
			Response(StatusOK)
			Response(StatusNotFound)
		})
	})
})

var _ = Service("dpp", func() {
	Description("GS1 Digital Link endpoints for DPP.")

	Method("digitalLink", func() {
		Payload(func() {
			Field(1, "gtin", String)
			Field(2, "lot", String)
			Field(3, "serial", String)
			Field(4, "format", String)
			Required("gtin", "lot", "serial")
		})
		Result(Empty)
		HTTP(func() {
			GET("/01/{gtin}/10/{lot}/21/{serial}")
			Param("format")
			Response(StatusOK)
			Response(StatusNotFound)
		})
	})
})
