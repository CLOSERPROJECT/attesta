package main

import (
	"net/url"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// orgHistoryQueryDefaults coerces zoom/from/to for the Org present board.
// Defaults: zoom=range; to=plant today; from=to−6d (seven inclusive plant days).
// Blank or unsupported zoom → range. Unparseable dates → same defaults.
func orgHistoryQueryDefaults(orgCfg org.OrgConfig, now time.Time, q url.Values) (zoom, from, to string) {
	defTo := org.PlantDay(orgCfg, now)
	if defTo == "" {
		defTo = now.UTC().Format(time.DateOnly)
	}
	defFrom := shiftPlantDay(defTo, -6)

	zoom = strings.TrimSpace(q.Get("zoom"))
	from = strings.TrimSpace(q.Get("from"))
	to = strings.TrimSpace(q.Get("to"))

	if !orgHistoryZoomConfigured(orgCfg, zoom) {
		zoom = "range"
	}
	if !validPlantDay(from) || !validPlantDay(to) || from > to {
		from, to = defFrom, defTo
	}
	return zoom, from, to
}

func orgHistoryZoomConfigured(cfg org.OrgConfig, zoom string) bool {
	zoom = strings.TrimSpace(zoom)
	if zoom == "" || cfg.Stream == nil || cfg.Stream.History == nil {
		return false
	}
	for _, z := range cfg.Stream.History.Zoom {
		if strings.TrimSpace(z.Key) == zoom {
			return true
		}
	}
	return false
}

func validPlantDay(day string) bool {
	_, err := time.Parse(time.DateOnly, strings.TrimSpace(day))
	return err == nil
}

func shiftPlantDay(day string, deltaDays int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, deltaDays).Format(time.DateOnly)
}

// orgHistoryQueryURL builds WorkflowPath/?zoom=&from=&to= for History htmx links.
func orgHistoryQueryURL(workflowPath, zoom, from, to string) string {
	base := strings.TrimSuffix(strings.TrimSpace(workflowPath), "/") + "/"
	vals := url.Values{}
	if zoom != "" {
		vals.Set("zoom", zoom)
	}
	if from != "" {
		vals.Set("from", from)
	}
	if to != "" {
		vals.Set("to", to)
	}
	enc := vals.Encode()
	if enc == "" {
		return base
	}
	return base + "?" + enc
}

// orgHistoryCardHref assembles drill-down or outbound href for one History card.
func orgHistoryCardHref(workflowPath, zoom, from, to, streamKey string, card org.HistoryCard) string {
	switch strings.TrimSpace(zoom) {
	case "range":
		day := strings.TrimSpace(card.Day)
		if day == "" {
			return ""
		}
		return orgHistoryQueryURL(workflowPath, "day", day, day)
	case "day":
		day := strings.TrimSpace(card.Day)
		if day == "" {
			day = strings.TrimSpace(card.Key)
		}
		if day == "" {
			return ""
		}
		return orgHistoryQueryURL(workflowPath, "truck", day, day)
	case "truck":
		return orgHistoryQueryURL(workflowPath, "lot", from, to)
	case "lot":
		if link := strings.TrimSpace(card.DigitalLink); link != "" {
			return link
		}
		if id := strings.TrimSpace(card.StreamInstanceID); id != "" && strings.TrimSpace(streamKey) != "" {
			return org.AppOrgInstancePath(streamKey, id)
		}
		return ""
	default:
		return ""
	}
}

func orgHistoryDayBarHref(workflowPath, day string) string {
	day = strings.TrimSpace(day)
	if day == "" {
		return ""
	}
	return orgHistoryQueryURL(workflowPath, "day", day, day)
}

// orgActNowItemHref returns the SPA Task path when actionable; provisional start uses "new".
func orgActNowItemHref(streamKey, instanceID string, item org.ActNowItem) string {
	if !item.Actionable || strings.TrimSpace(streamKey) == "" || strings.TrimSpace(instanceID) == "" {
		return ""
	}
	jobInstanceID := strings.TrimSpace(item.JobInstanceID)
	if jobInstanceID == "" {
		jobInstanceID = "new"
	}
	return org.AppOrgTaskPath(streamKey, instanceID, item.JobID, jobInstanceID, item.TaskID)
}
