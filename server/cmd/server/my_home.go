package main

import (
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type ManagedStageCardView struct {
	Card        StageCardView
	Startable   bool
	StartAction string
}

type HomeWorkflowPickerView struct {
	page.Base
	DiscoveryCatalog           *StreamTaxonomyCatalogView
	PendingJoinRequests        []page.JoinRequestRow
	PendingStreamActions       []StreamAttentionItem
	UpcomingStreams            []StreamUpcomingItem
	YourTurnBand               MyHomeYourTurnBandView
	UpcomingBand               MyHomeUpcomingBandView
	JoinRequestsBand           MyHomeJoinRequestsBandView
	OrgCreationBand            MyHomeOrgCreationBandView
	PendingOrgCreationRequests []page.OrganizationRequestRow
	Error                      string
	Confirmation               string
}
