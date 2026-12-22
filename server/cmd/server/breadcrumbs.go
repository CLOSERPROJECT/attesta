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

func buildAdminStreamBreadcrumbs(ref, name string) BreadcrumbsView {
	trail := buildPlatformAdminBreadcrumbs("streams")
	trail.Items[len(trail.Items)-1].Current = false
	trail.Items = append(trail.Items, BreadcrumbItem{Label: literalMessage(name), Href: adminStreamPath(ref), Current: true})
	return trail
}

func buildAdminChromeBreadcrumbs(streamHref, streamName, streamKey, instanceHref, instanceName, instanceID string) BreadcrumbsView {
	streamHref = strings.TrimSuffix(streamHref, "/")
	items := []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("chrome_breadcrumb_platform_admin"), Href: adminPath("")},
		{Label: catalogMessage("admin_console_nav_stages"), Href: adminPath("stages")},
		{Label: catalogMessage("stream_breadcrumb_stream", "name", firstNonEmpty(streamName, streamKey)), Href: streamHref},
	}
	if strings.TrimSpace(instanceHref) == "" {
		items[len(items)-1].Current = true
		return BreadcrumbsView{Items: items}
	}
	items = append(items, BreadcrumbItem{
		Label:   catalogMessage("stream_breadcrumb_instance", "name", firstNonEmpty(instanceName, instanceID)),
		Href:    instanceHref,
		Current: true,
	})
	return BreadcrumbsView{Items: items}
}

func platformAdminSectionLabelKey(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "streams":
		return "admin_console_nav_streams"
	case "stages":
		return "admin_console_nav_stages"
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
	case "stages":
		return adminPath("stages")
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
