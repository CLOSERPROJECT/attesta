package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// dppSerialFromStrategy returns a deterministic serial using the configured strategy.
func dppSerialFromStrategy(strategy string, processID primitive.ObjectID) (string, error) {
	normalized, err := normalizeDPPSerialStrategy(strategy)
	if err != nil {
		return "", err
	}
	switch normalized {
	case "process_id_hex":
		return processID.Hex(), nil
	default:
		return "", fmt.Errorf("unsupported dpp.serialStrategy %q (allowed: process_id_hex)", strategy)
	}
}

func buildProcessDPP(def WorkflowDef, cfg DPPConfig, process *Process, generatedAt time.Time) (ProcessDPP, error) {
	if process == nil {
		return ProcessDPP{}, errors.New("missing process")
	}
	if !cfg.Enabled {
		return ProcessDPP{}, errors.New("dpp is disabled")
	}
	if strings.TrimSpace(cfg.GTIN) == "" {
		return ProcessDPP{}, errors.New("missing dpp.gtin")
	}

	lot := dppFirstStringValue(def, process, cfg.LotInputKey)
	if lot == "" {
		lot = cfg.LotDefault
	}
	serial := ""
	if cfg.SerialInputKey != "" {
		serial = dppFirstStringValue(def, process, cfg.SerialInputKey)
	}
	if serial == "" {
		derivedSerial, err := dppSerialFromStrategy(cfg.SerialStrategy, process.ID)
		if err != nil {
			return ProcessDPP{}, err
		}
		serial = derivedSerial
	}
	if lot == "" {
		return ProcessDPP{}, errors.New("missing dpp lot value")
	}
	if serial == "" {
		return ProcessDPP{}, errors.New("missing dpp serial value")
	}
	return ProcessDPP{
		GTIN:        cfg.GTIN,
		Lot:         lot,
		Serial:      serial,
		GeneratedAt: generatedAt,
	}, nil
}

func dppFirstStringValue(def WorkflowDef, process *Process, key string) string {
	trimKey := strings.TrimSpace(key)
	if process == nil || trimKey == "" {
		return ""
	}
	for _, substep := range orderedSubsteps(def) {
		entry, ok := process.Progress[substep.SubstepID]
		if !ok || entry.State != "done" || entry.Data == nil {
			continue
		}
		lookupKeys := []string{trimKey}
		if entry.Description == nil {
			lookupKeys = legacyDPPDataLookupKeys(substep, trimKey)
		}
		for _, dataKey := range lookupKeys {
			raw, ok := entry.Data[dataKey]
			if !ok {
				continue
			}
			value := dppStringValue(raw, trimKey)
			if value != "" {
				return value
			}
		}
	}
	return ""
}

func dppStringValue(raw interface{}, key string) string {
	switch typed := raw.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]interface{}:
		if nested, ok := typed[strings.TrimSpace(key)]; ok {
			return dppStringValue(nested, "")
		}
	case primitive.M:
		return dppStringValue(map[string]interface{}(typed), key)
	}
	return ""
}

// legacyDPPDataLookupKeys supports completed steps stored before ProcessStep.Description
// marked the current payload shape.
func legacyDPPDataLookupKeys(sub WorkflowSub, key string) []string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return nil
	}
	keys := []string{trimmed}
	if trimmed == strings.TrimSpace(sub.InputKey) || trimmed == substepDataKey(sub) {
		for _, dataKey := range substepDataKeys(sub) {
			found := false
			for _, existing := range keys {
				if existing == dataKey {
					found = true
					break
				}
			}
			if !found {
				keys = append(keys, dataKey)
			}
		}
	}
	return keys
}

func parseDigitalLinkPath(path string) (string, string, string, error) {
	return untp.ParsePath(path)
}

func parseDigitalLinkAttachmentPath(path string) (string, string, string, string, bool, error) {
	return untp.ParseAttachmentPath(path)
}

func parseDigitalLinkEventsPath(path string) (string, string, string, bool, error) {
	return untp.ParseEventsPath(path)
}

func digitalLinkURL(gtin, lot, serial string) string {
	return untp.URL(gtin, lot, serial)
}

func gs1ElementString(gtin, lot, serial string) string {
	return untp.GS1ElementString(gtin, lot, serial)
}

func buildDPPTraceabilityView(def WorkflowDef, process *Process, workflowKey string, roleIndex map[roleMetaKey]RoleMeta, cfgRoles []WorkflowRole, orgNames map[string]string) []TimelineStep {
	return buildTimelineSteps(def, process, orgNames, workflowKey, roleIndex, cfgRoles, timelineStepsOptions{
		emptyIfNilProcess: true,
		buildSubstep:      buildDPPTraceabilitySubstep,
	})
}

func buildDPPTraceabilitySubstep(ctx timelineSubstepBuildContext) TimelineSubstep {
	sub := ctx.sub
	process := ctx.process
	state := ctx.state
	status := ctx.status

	var override *SubstepOverride
	if process != nil {
		if item, ok := process.Overrides[sub.SubstepID]; ok {
			itemCopy := item
			override = &itemCopy
		}
	}
	effective := effectiveSubstep(sub, override)
	allowedRoles := substepRoles(sub)
	primaryRole := strings.TrimSpace(sub.Role)
	if primaryRole == "" && len(allowedRoles) > 0 {
		primaryRole = strings.TrimSpace(allowedRoles[0])
	}
	meta := roleMetaForOrg(state.substepOrgs[sub.SubstepID], primaryRole, ctx.roleIndex, ctx.cfgRoles)
	roleLabel := strings.TrimSpace(meta.Label)
	if roleLabel == "" {
		roleLabel = primaryRole
	}
	roleBadges := make([]SubstepRoleBadge, 0, len(allowedRoles))
	for _, role := range allowedRoles {
		roleStyle := roleMetaForOrg(state.substepOrgs[sub.SubstepID], role, ctx.roleIndex, ctx.cfgRoles)
		roleBadges = append(roleBadges, SubstepRoleBadge{
			ID:      role,
			Label:   roleStyle.Label,
			Palette: roleStyle.Palette,
		})
	}
	detailMessageKey := ""
	detailMessage := ""
	reasonKey := ""
	doneAtHuman := ""
	doneAtISO := ""
	doneBy := ""
	palette := meta.Palette
	var values []SubstepKV
	var attachments []SubstepAttachmentView
	digest := ""

	hasOverride := override != nil && strings.TrimSpace(override.SubstepID) != ""
	overrideReason := ""
	if hasOverride {
		overrideReason = strings.TrimSpace(override.Reason)
	}

	switch status {
	case "done":
		progress := process.Progress[sub.SubstepID]
		if hasOverride {
			reasonKey = "stream_substep_completed_with_adaptation"
		}
		if progress.DoneAt != nil {
			doneAtHuman = humanReadableTraceabilityTime(*progress.DoneAt)
			doneAtISO = rfc3339UTC(*progress.DoneAt)
		}
		if progress.DoneBy != nil {
			doneBy = progress.DoneBy.ID
			doneRole := strings.TrimSpace(progress.DoneBy.Role)
			if doneRole != "" {
				selectedMeta := roleMetaForOrg(state.substepOrgs[sub.SubstepID], doneRole, ctx.roleIndex, ctx.cfgRoles)
				roleLabel = selectedMeta.Label
				roleBadges = []SubstepRoleBadge{{
					ID:      doneRole,
					Label:   selectedMeta.Label,
					Palette: selectedMeta.Palette,
				}}
				palette = selectedMeta.Palette
			}
		}
		digest = digestPayload(progress.Data)
		values = dppTraceValues(sub, progress)
		attachments = buildSubstepAttachments(ctx.workflowKey, process, progress.Data)
	case processStatusTerminated:
		reasonKey = "stream_chrome_ended_early_title"
		detailMessage = state.terminationReason
		if detailMessage == "" {
			detailMessageKey = "stream_chrome_no_reason"
		}
	case "skipped":
		reasonKey = "stream_chrome_ended_early_title"
		detailMessageKey = "stream_substep_skipped_detail"
	}

	processID := ""
	if process != nil {
		processID = process.ID.Hex()
	}
	body := withSubstepBodyMode(SubstepBodyView{
		WorkflowKey:      ctx.workflowKey,
		ProcessID:        processID,
		SubstepID:        sub.SubstepID,
		Title:            sub.Title,
		Role:             roleLabel,
		RoleBadges:       roleBadges,
		Palette:          palette,
		InputKey:         sub.InputKey,
		InputType:        sub.InputType,
		FormSchema:       marshalJSONCompact(effective.Schema),
		FormUISchema:     marshalJSONCompact(effective.UISchema),
		Status:           status,
		DoneAt:           doneAtHuman,
		DoneAtISO:        doneAtISO,
		DoneBy:           doneBy,
		Values:           values,
		Attachments:      attachments,
		ReadOnly:         true,
		Disabled:         true,
		ReasonKey:        reasonKey,
		DetailMessageKey: detailMessageKey,
		DetailMessage:    detailMessage,
		HasOverride:      hasOverride,
		OverrideReason:   overrideReason,
		Digest:           digest,
	})
	return TimelineSubstep{
		SubstepID: sub.SubstepID,
		Title:     sub.Title,
		Selected:  false,
		DoneBy:    doneBy,
		DoneAt:    doneAtHuman,
		DoneAtISO: doneAtISO,
		Body:      &body,
	}
}

func humanReadableTraceabilityTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	// Language-neutral on purpose: this is the text before JavaScript rewrites a
	// <time> into the page locale, and the only text where no <time> wraps it.
	return value.UTC().Format("2006-01-02 15:04 MST")
}

func rfc3339UTC(value time.Time) string {
	return untp.FormatRFC3339UTC(value)
}

func dppTraceValues(sub WorkflowSub, progress ProcessStep) []SubstepKV {
	data := progress.Data
	if len(data) == 0 {
		return nil
	}

	flattened := make([]SubstepKV, 0)
	if raw, ok := processStepDataValue(progress, sub); ok {
		flattened = append(flattened, flattenDisplayValues("", raw)...)
	}
	if len(flattened) == 0 {
		keys := make([]string, 0, len(data))
		for key := range data {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			raw := data[key]
			if isAttachmentMetaValue(raw) {
				continue
			}
			flattened = append(flattened, flattenDisplayValues(key, raw)...)
		}
	}

	values := make([]SubstepKV, 0, len(flattened))
	for _, item := range flattened {
		if strings.TrimSpace(item.Value) == "" {
			continue
		}
		values = append(values, item)
	}
	return values
}
