package main

import (
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type managedStageCardView struct {
	Card        stageCardView
	Startable   bool
	StartAction string
}

type homeView struct {
	page.Base
	DiscoveryCatalog           *StageCatalogView
	PendingJoinRequests        []page.JoinRequestRow
	PendingStreamActions       []yourTurnItem
	UpcomingStreams            []upcomingItem
	YourTurnBand               yourTurnBandView
	UpcomingBand               upcomingBandView
	JoinRequestsBand           joinRequestsBandView
	OrgCreationBand            orgCreationBandView
	PendingOrgCreationRequests []page.OrganizationRequestRow
	Error                      string
	Confirmation               string
}
