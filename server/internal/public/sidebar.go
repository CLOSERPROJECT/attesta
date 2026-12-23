package public

import (
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type sidebarView struct {
	TitleKey      string
	CloseTargetID string // popover id for mobile drawer close; empty = no close control
	All           *sidebarLeafView
	Categories    []sidebarCategoryView
}

type sidebarCategoryView struct {
	Slug          string
	Name          page.Message
	IconURL       string
	Expanded      bool
	Count         *sidebarCountView
	SubCategories []sidebarLeafView
}

// sidebarLeafView is one link of category_sidebar. With PartialURL, HTMX swaps
// the streams of the home in place; without JavaScript the link still works.
type sidebarLeafView struct {
	// ID brings the keyboard focus back to the link after a swap.
	ID         string
	Slug       string
	Name       page.Message
	IconURL    string
	Active     bool
	Href       string
	PartialURL string
	PushURL    string
	Count      *sidebarCountView
}

// sidebarCountView shows no number for zero, which only a screen reader hears.
type sidebarCountView struct {
	Number int
	Spoken page.Message
}

func homeSidebar(published []streams.PublicStream, tree []taxonomy.CategoryNode, selected streams.SubCategory) sidebarView {
	count := map[streams.SubCategory]int{}
	for _, p := range published {
		count[p.SubCategory]++
	}
	leaf := func(at streams.SubCategory, name page.Message, iconURL string, n int) sidebarLeafView {
		home := homePath(at.Category, at.Slug)
		return sidebarLeafView{
			ID:         "streams-in-" + at.Category + "--" + at.Slug,
			Slug:       at.Slug,
			Name:       name,
			IconURL:    iconURL,
			Active:     at == selected,
			Href:       homeStreamsHref(at),
			PartialURL: "/streams/public" + strings.TrimPrefix(home, "/"),
			PushURL:    home,
			Count:      streamCount(n),
		}
	}
	all := leaf(streams.SubCategory{}, page.Say("public_streams_all"), "", len(published))
	view := sidebarView{
		TitleKey:      "my_home_categories_title",
		CloseTargetID: "public-home-categories",
		All:           &all,
	}
	for _, category := range tree {
		node := sidebarCategoryView{
			Slug:     category.Slug,
			Name:     page.Literal(category.Name),
			IconURL:  category.IconURL,
			Expanded: category.Slug == selected.Category,
		}
		total := 0
		for _, sub := range category.SubCategories {
			at := streams.SubCategory{Category: category.Slug, Slug: sub.Slug}
			total += count[at]
			node.SubCategories = append(node.SubCategories, leaf(at, page.Literal(sub.Name), sub.IconURL, count[at]))
		}
		node.Count = streamCount(total)
		view.Categories = append(view.Categories, node)
	}
	return view
}

func streamCount(n int) *sidebarCountView {
	return &sidebarCountView{Number: n, Spoken: page.Count("public_streams_count", n)}
}
