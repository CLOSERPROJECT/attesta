package main

import (
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s adminPages) Stages(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	catalog, ok := s.stagePages().ReadOnlyCatalog(w, r)
	if !ok {
		return
	}
	s.renderAdminConsole(w, r, http.StatusOK, PlatformAdminView{
		Base:          s.site.BaseFor(r, visitor.User.Person(), "platform_admin_body"),
		ActivePanel:   "stages",
		StreamCatalog: catalog,
		Breadcrumbs:   buildPlatformAdminBreadcrumbs("stages"),
	})
}
