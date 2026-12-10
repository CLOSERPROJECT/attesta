package main

import "strings"

func buildStreamBreadcrumbs(workflowKey, workflowName string) BreadcrumbsView {
	key := strings.TrimSpace(workflowKey)
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("stream_breadcrumb_stream", "name", firstNonEmpty(workflowName, key)), Href: streamPath(key), Current: true},
	}}
}

func buildProcessBreadcrumbs(workflowKey, workflowName, instanceName, processID string) BreadcrumbsView {
	key := strings.TrimSpace(workflowKey)
	id := strings.TrimSpace(processID)
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("stream_breadcrumb_stream", "name", firstNonEmpty(workflowName, key)), Href: streamPath(key)},
		{Label: catalogMessage("stream_breadcrumb_instance", "name", firstNonEmpty(instanceName, id)), Href: streamInstancePath(key, id), Current: true},
	}}
}

func buildOrgAdminBreadcrumbs(activePanel string) BreadcrumbsView {
	section := strings.TrimSpace(activePanel)
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("chrome_breadcrumb_org_admin"), Href: organizationPath("profile")},
		{Label: catalogMessage(orgAdminSectionLabelKey(section)), Href: orgAdminSectionHref(section), Current: true},
	}}
}

func buildPlatformAdminBreadcrumbs(activePanel string) BreadcrumbsView {
	section := strings.TrimSpace(activePanel)
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("chrome_breadcrumb_platform_admin"), Href: adminPath("")},
		{Label: catalogMessage(platformAdminSectionLabelKey(section)), Href: platformAdminSectionHref(section), Current: true},
	}}
}

func buildAdminOrgStreamBreadcrumbs(orgSlug, streamKey, streamName string) BreadcrumbsView {
	streamHref := strings.TrimSuffix(adminOrgStreamPath(orgSlug, streamKey), "/")
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("chrome_breadcrumb_platform_admin"), Href: adminPath("")},
		{Label: catalogMessage("admin_console_nav_streams"), Href: adminPath("streams")},
		{Label: catalogMessage("stream_breadcrumb_stream", "name", firstNonEmpty(streamName, streamKey)), Href: streamHref, Current: true},
	}}
}

func buildAdminOrgInstanceBreadcrumbs(orgSlug, streamKey, streamName, instanceName, instanceID string) BreadcrumbsView {
	streamHref := strings.TrimSuffix(adminOrgStreamPath(orgSlug, streamKey), "/")
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("chrome_breadcrumb_platform_admin"), Href: adminPath("")},
		{Label: catalogMessage("admin_console_nav_streams"), Href: adminPath("streams")},
		{Label: catalogMessage("stream_breadcrumb_stream", "name", firstNonEmpty(streamName, streamKey)), Href: streamHref},
		{Label: catalogMessage("stream_breadcrumb_instance", "name", firstNonEmpty(instanceName, instanceID)), Href: adminOrgStreamInstancePath(orgSlug, streamKey, instanceID), Current: true},
	}}
}

func platformAdminSectionLabelKey(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "streams":
		return "admin_console_nav_streams"
	case "categories":
		return "admin_console_nav_categories"
	default:
		return "admin_console_nav_organizations"
	}
}

func platformAdminSectionHref(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "streams":
		return adminPath("streams")
	case "categories":
		return adminPath("categories")
	default:
		return adminPath("organizations")
	}
}

func orgAdminSectionLabelKey(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "roles":
		return "admin_console_nav_roles"
	case "members":
		return "admin_console_nav_members"
	default:
		return "admin_console_nav_profile"
	}
}

func orgAdminSectionRest(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "roles":
		return "roles"
	case "members":
		return "members"
	default:
		return "profile"
	}
}

func orgAdminSectionHref(activePanel string) string {
	return organizationPath(orgAdminSectionRest(activePanel))
}
