package llmincidentrunbook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MaxInputBytes is the maximum allowed input size in bytes (10 MiB).
const MaxInputBytes = 10 * 1024 * 1024

// Rule identifiers implemented by this package.
const (
	RuleR01 = "SK031-R01"
	RuleR02 = "SK031-R02"
	RuleR03 = "SK031-R03"
	RuleR04 = "SK031-R04"
	RuleR05 = "SK031-R05"
	RuleR06 = "SK031-R06"
)

// Error codes for Error.
const (
	CodeInputTooLarge = "INPUT_TOO_LARGE"
	CodeInvalidInput  = "INVALID_INPUT"
	CodeUsage         = "USAGE_ERROR"
)

// Error is the typed error returned by the library.
type Error struct {
	Code    string
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

// Sentinel errors for errors.Is checks.
var (
	ErrInputTooLarge = &Error{Code: CodeInputTooLarge, Message: "input exceeds maximum allowed size"}
	ErrInvalidInput  = &Error{Code: CodeInvalidInput, Message: "invalid input format"}
	ErrUsage         = &Error{Code: CodeUsage, Message: "invalid command usage"}
)

// Is reports whether target matches the error code.
func (e *Error) Is(target error) bool {
	var t *Error
	if errors.As(target, &t) {
		return e.Code == t.Code
	}
	return false
}

func newError(code, msg string) *Error {
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return &Error{Code: code, Message: msg}
}

// Event represents a single event in an agent or LLM application transcript.
type Event struct {
	Timestamp  string `json:"ts"`
	ParsedTime time.Time
	Type       string `json:"type"`
	Tool       string `json:"tool,omitempty"`
	Action     string `json:"action,omitempty"`
	Strategy   string `json:"strategy,omitempty"`
	Status     string `json:"status,omitempty"`
	Error      string `json:"error,omitempty"`
	Tokens     int    `json:"tokens,omitempty"`
	Verified   *bool  `json:"verified,omitempty"`
	Message    string `json:"message,omitempty"`
	OrigLine   int    `json:"-"`
}

// Anomaly represents a detected rule violation in a timeline or post-mortem.
type Anomaly struct {
	Rule     string `json:"rule"`
	Index    int    `json:"index"`
	TS       string `json:"ts"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// TimelineEvent is a normalized event in the ordered UTC timeline.
type TimelineEvent struct {
	Index    int    `json:"index"`
	TS       string `json:"ts"`
	Type     string `json:"type"`
	Tool     string `json:"tool,omitempty"`
	Strategy string `json:"strategy,omitempty"`
	Status   string `json:"status,omitempty"`
	Error    string `json:"error,omitempty"`
	Tokens   int    `json:"tokens,omitempty"`
	Verified *bool  `json:"verified,omitempty"`
	Message  string `json:"message,omitempty"`
}

// TimelineReport holds the result of analyzing an event log.
type TimelineReport struct {
	Events       int             `json:"events"`
	Anomalies    []Anomaly       `json:"anomalies"`
	FirstAnomaly int             `json:"first_anomaly"`
	Timeline     []TimelineEvent `json:"timeline,omitempty"`
}

// Config configures anomaly detection thresholds.
type Config struct {
	// MaxRepeatedErrors is N in SK031-R01: repeated error > N times triggers R01. Default 3.
	MaxRepeatedErrors int
	// TokenSpikeMultiplier is K in SK031-R02: step tokens > K * median triggers R02. Default 5.0.
	TokenSpikeMultiplier float64
	// MaxPauseSeconds is threshold in SK031-R04: pause > threshold seconds triggers R04. Default 300.
	MaxPauseSeconds float64
}

// DefaultConfig returns the default detection configuration.
func DefaultConfig() Config {
	return Config{
		MaxRepeatedErrors:    3,
		TokenSpikeMultiplier: 5.0,
		MaxPauseSeconds:      300.0,
	}
}

// ActionItem represents a remediation task in a post-mortem.
type ActionItem struct {
	Action string `json:"action"`
	Owner  string `json:"owner"`
	Due    string `json:"due,omitempty"`
}

// IncidentMeta holds optional metadata from incident.yaml or JSON.
type IncidentMeta struct {
	ID              string       `json:"id,omitempty"`
	Title           string       `json:"title,omitempty"`
	Impact          string       `json:"impact,omitempty"`
	RootCause       string       `json:"root_cause,omitempty"`
	Owner           string       `json:"owner,omitempty"`
	Action          string       `json:"action,omitempty"`
	Due             string       `json:"due,omitempty"`
	VerifyFinal     bool         `json:"verify_final,omitempty"`
	RepeatedLimit   int          `json:"repeated_limit,omitempty"`
	SpikeMultiplier float64      `json:"spike_multiplier,omitempty"`
	PauseThresholdS float64      `json:"pause_threshold_s,omitempty"`
	Contributing    []string     `json:"contributing_factors,omitempty"`
	Actions         []ActionItem `json:"actions,omitempty"`
}

// PostmortemReport holds a structured post-mortem document.
type PostmortemReport struct {
	ID                  string          `json:"id"`
	Title               string          `json:"title"`
	Impact              string          `json:"impact"`
	RootCause           string          `json:"root_cause"`
	ContributingFactors []string        `json:"contributing_factors"`
	Events              int             `json:"events"`
	FirstAnomaly        int             `json:"first_anomaly"`
	Anomalies           []Anomaly       `json:"anomalies"`
	Timeline            []TimelineEvent `json:"timeline"`
	Actions             []ActionItem    `json:"actions"`
}

// ParseEvents parses a JSONL transcript into sorted UTC events.
func ParseEvents(data []byte) ([]Event, error) {
	if len(data) > MaxInputBytes {
		return nil, newError(CodeInputTooLarge, "transcript exceeds MaxInputBytes")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, newError(CodeInvalidInput, "transcript is empty")
	}

	lines := bytes.Split(trimmed, []byte("\n"))
	events := make([]Event, 0, len(lines))
	for i, rawLine := range lines {
		line := bytes.TrimSpace(rawLine)
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			return nil, newError(CodeInvalidInput, fmt.Sprintf("line %d: invalid JSON", i+1))
		}
		if strings.TrimSpace(ev.Timestamp) == "" {
			return nil, newError(CodeInvalidInput, fmt.Sprintf("line %d: missing timestamp 'ts'", i+1))
		}
		t, err := parseTimestamp(ev.Timestamp)
		if err != nil {
			return nil, newError(CodeInvalidInput, fmt.Sprintf("line %d: invalid timestamp %q", i+1, ev.Timestamp))
		}
		ev.ParsedTime = t.UTC()
		ev.Timestamp = ev.ParsedTime.Format(time.RFC3339)
		ev.OrigLine = i + 1
		if ev.Strategy == "" && ev.Action != "" {
			ev.Strategy = ev.Action
		}
		events = append(events, ev)
	}
	if len(events) == 0 {
		return nil, newError(CodeInvalidInput, "no valid events in transcript")
	}

	sort.SliceStable(events, func(i, j int) bool {
		if events[i].ParsedTime.Equal(events[j].ParsedTime) {
			return events[i].OrigLine < events[j].OrigLine
		}
		return events[i].ParsedTime.Before(events[j].ParsedTime)
	})
	return events, nil
}

func parseTimestamp(ts string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, ts); err == nil {
			return t, nil
		}
	}
	return time.Time{}, ErrInvalidInput
}

// AnalyzeTimeline orders events and evaluates rules SK031-R01 through SK031-R05.
func AnalyzeTimeline(data []byte, cfg Config) (*TimelineReport, error) {
	if cfg.MaxRepeatedErrors <= 0 {
		cfg.MaxRepeatedErrors = 3
	}
	if cfg.TokenSpikeMultiplier <= 0 {
		cfg.TokenSpikeMultiplier = 5.0
	}
	if cfg.MaxPauseSeconds <= 0 {
		cfg.MaxPauseSeconds = 300.0
	}

	events, err := ParseEvents(data)
	if err != nil {
		return nil, err
	}

	timeline := make([]TimelineEvent, len(events))
	for i, ev := range events {
		timeline[i] = TimelineEvent{
			Index:    i,
			TS:       ev.Timestamp,
			Type:     ev.Type,
			Tool:     ev.Tool,
			Strategy: ev.Strategy,
			Status:   ev.Status,
			Error:    ev.Error,
			Tokens:   ev.Tokens,
			Verified: ev.Verified,
			Message:  ev.Message,
		}
	}

	anomalies := make([]Anomaly, 0)

	// SK031-R01: Repeated error more than N times without strategy change.
	var lastErr string
	var lastStrategy string
	errCount := 0
	r01Fired := false
	for i, ev := range events {
		if ev.Error != "" {
			strat := ev.Strategy
			if strat == "" {
				strat = ev.Tool
			}
			if ev.Error == lastErr && strat == lastStrategy {
				errCount++
				if errCount > cfg.MaxRepeatedErrors && !r01Fired {
					anomalies = append(anomalies, Anomaly{
						Rule:     RuleR01,
						Index:    i,
						TS:       ev.Timestamp,
						Severity: "error",
						Message:  fmt.Sprintf("error %q repeated %d times without strategy change", ev.Error, errCount),
					})
					r01Fired = true
				}
			} else {
				lastErr = ev.Error
				lastStrategy = strat
				errCount = 1
				r01Fired = false
			}
		} else {
			lastErr = ""
			lastStrategy = ""
			errCount = 0
			r01Fired = false
		}
	}

	// SK031-R02: Token spike per step > K * median.
	med := computeTokenMedian(events)
	if med > 0 {
		for i, ev := range events {
			if float64(ev.Tokens) > cfg.TokenSpikeMultiplier*med {
				anomalies = append(anomalies, Anomaly{
					Rule:     RuleR02,
					Index:    i,
					TS:       ev.Timestamp,
					Severity: "error",
					Message:  fmt.Sprintf("step token spike %d exceeds %.1fx median (%.1f)", ev.Tokens, cfg.TokenSpikeMultiplier, med),
				})
			}
		}
	}

	// SK031-R03: Tool error ignored and flow continues without retry, fallback or handling.
	for i := 0; i < len(events)-1; i++ {
		ev := events[i]
		isToolErr := (ev.Type == "tool" || ev.Type == "tool_error" || ev.Tool != "") && (ev.Error != "" || ev.Status == "error")
		if isToolErr {
			next := events[i+1]
			if !isHandledStep(ev, next) {
				anomalies = append(anomalies, Anomaly{
					Rule:     RuleR03,
					Index:    i + 1,
					TS:       next.Timestamp,
					Severity: "error",
					Message:  fmt.Sprintf("tool %q error at index %d ignored as flow continued to %q", ev.Tool, i, next.Type),
				})
			}
		}
	}

	// SK031-R04: Pause between consecutive events exceeds threshold.
	for i := 1; i < len(events); i++ {
		delta := events[i].ParsedTime.Sub(events[i-1].ParsedTime).Seconds()
		if delta > cfg.MaxPauseSeconds {
			anomalies = append(anomalies, Anomaly{
				Rule:     RuleR04,
				Index:    i,
				TS:       events[i].Timestamp,
				Severity: "error",
				Message:  fmt.Sprintf("pause of %.0fs between events %d and %d exceeds threshold %.0fs", delta, i-1, i, cfg.MaxPauseSeconds),
			})
		}
	}

	// SK031-R05: Final response without verification evidence.
	for i, ev := range events {
		if ev.Type == "final" || ev.Type == "final_answer" || ev.Type == "response" {
			if !hasVerification(events, i, ev) {
				anomalies = append(anomalies, Anomaly{
					Rule:     RuleR05,
					Index:    i,
					TS:       ev.Timestamp,
					Severity: "error",
					Message:  "final response emitted without verification evidence",
				})
			}
		}
	}

	sortAnomalies(anomalies)

	firstAnomaly := -1
	if len(anomalies) > 0 {
		firstAnomaly = anomalies[0].Index
	}

	return &TimelineReport{
		Events:       len(events),
		Anomalies:    anomalies,
		FirstAnomaly: firstAnomaly,
		Timeline:     timeline,
	}, nil
}

func isHandledStep(errEv, nextEv Event) bool {
	if nextEv.Type == "retry" || nextEv.Type == "fallback" || nextEv.Type == "error_handler" || nextEv.Type == "abort" || nextEv.Type == "verify" {
		return true
	}
	if nextEv.Strategy == "retry" || nextEv.Strategy == "fallback" || nextEv.Strategy == "handle_error" {
		return true
	}
	if errEv.Tool != "" && nextEv.Tool == errEv.Tool {
		return true
	}
	return false
}

func hasVerification(events []Event, idx int, finalEv Event) bool {
	if finalEv.Verified != nil {
		return *finalEv.Verified
	}
	for j := 0; j < idx; j++ {
		if events[j].Type == "verify" || events[j].Type == "verification" || events[j].Tool == "verifier" {
			if events[j].Error == "" && events[j].Status != "error" {
				return true
			}
		}
		if events[j].Verified != nil && *events[j].Verified {
			return true
		}
	}
	return false
}

func computeTokenMedian(events []Event) float64 {
	vals := make([]int, 0, len(events))
	for _, ev := range events {
		if ev.Tokens > 0 {
			vals = append(vals, ev.Tokens)
		}
	}
	if len(vals) == 0 {
		return 0
	}
	sort.Ints(vals)
	mid := len(vals) / 2
	if len(vals)%2 == 1 {
		return float64(vals[mid])
	}
	return float64(vals[mid-1]+vals[mid]) / 2.0
}

func sortAnomalies(anomalies []Anomaly) {
	sort.SliceStable(anomalies, func(i, j int) bool {
		if anomalies[i].Index != anomalies[j].Index {
			return anomalies[i].Index < anomalies[j].Index
		}
		return anomalies[i].Rule < anomalies[j].Rule
	})
}

// ParseMeta parses an incident metadata file in simple YAML or JSON format.
func ParseMeta(data []byte) (*IncidentMeta, error) {
	if len(data) > MaxInputBytes {
		return nil, newError(CodeInputTooLarge, "metadata exceeds MaxInputBytes")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return &IncidentMeta{}, nil
	}
	if trimmed[0] == '{' {
		var meta IncidentMeta
		if err := json.Unmarshal(trimmed, &meta); err != nil {
			return nil, newError(CodeInvalidInput, "invalid JSON in metadata")
		}
		return &meta, nil
	}

	meta := &IncidentMeta{}
	lines := strings.Split(string(trimmed), "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			return nil, newError(CodeInvalidInput, "invalid key:value in metadata")
		}
		key := strings.TrimSpace(parts[0])
		val := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		switch key {
		case "id":
			meta.ID = val
		case "title":
			meta.Title = val
		case "impact":
			meta.Impact = val
		case "root_cause":
			meta.RootCause = val
		case "owner":
			meta.Owner = val
		case "action":
			meta.Action = val
		case "due":
			meta.Due = val
		case "repeated_limit":
			if n, err := strconv.Atoi(val); err == nil {
				meta.RepeatedLimit = n
			}
		case "spike_multiplier":
			if f, err := strconv.ParseFloat(val, 64); err == nil {
				meta.SpikeMultiplier = f
			}
		case "pause_threshold_s":
			if f, err := strconv.ParseFloat(val, 64); err == nil {
				meta.PauseThresholdS = f
			}
		}
	}
	return meta, nil
}

// BuildPostmortem creates a complete PostmortemReport from a transcript and optional metadata.
func BuildPostmortem(transcriptData, metaData []byte) (*PostmortemReport, error) {
	var meta *IncidentMeta
	var err error
	if len(metaData) > 0 {
		meta, err = ParseMeta(metaData)
		if err != nil {
			return nil, err
		}
	} else {
		meta = &IncidentMeta{}
	}

	cfg := DefaultConfig()
	if meta.RepeatedLimit > 0 {
		cfg.MaxRepeatedErrors = meta.RepeatedLimit
	}
	if meta.SpikeMultiplier > 0 {
		cfg.TokenSpikeMultiplier = meta.SpikeMultiplier
	}
	if meta.PauseThresholdS > 0 {
		cfg.MaxPauseSeconds = meta.PauseThresholdS
	}

	tl, err := AnalyzeTimeline(transcriptData, cfg)
	if err != nil {
		return nil, err
	}

	id := meta.ID
	if id == "" {
		id = "INC-001"
	}
	title := meta.Title
	if title == "" {
		title = "LLM Agent Incident Post-Mortem"
	}
	impact := meta.Impact
	if impact == "" {
		if len(tl.Anomalies) > 0 {
			impact = fmt.Sprintf("Agent execution encountered %d anomaly(ies), starting at event %d.", len(tl.Anomalies), tl.FirstAnomaly)
		} else {
			impact = "No anomalies detected during agent execution."
		}
	}

	rootCause := meta.RootCause
	if rootCause == "" {
		if len(tl.Anomalies) > 0 {
			first := tl.Anomalies[0]
			rootCause = fmt.Sprintf("Primary failure triggered %s at event %d (%s): %s", first.Rule, first.Index, first.TS, first.Message)
		} else {
			rootCause = "No anomalous root cause identified."
		}
	}

	factors := meta.Contributing
	if len(factors) == 0 {
		seen := make(map[string]bool)
		for _, a := range tl.Anomalies {
			if !seen[a.Rule] {
				seen[a.Rule] = true
				factors = append(factors, fmt.Sprintf("%s: %s", a.Rule, a.Message))
			}
		}
		if len(factors) == 0 {
			factors = []string{"None"}
		}
	}

	actions := meta.Actions
	if len(actions) == 0 {
		owner := meta.Owner
		if owner == "" {
			owner = "oncall-llm-team"
		}
		due := meta.Due
		if due == "" {
			due = "2025-12-31"
		}
		actText := meta.Action
		if actText == "" {
			if len(tl.Anomalies) > 0 {
				actText = fmt.Sprintf("Remediate %s with circuit breaker and verification guardrails", tl.Anomalies[0].Rule)
			} else {
				actText = "Maintain current monitoring thresholds"
			}
		}
		actions = []ActionItem{
			{
				Action: actText,
				Owner:  owner,
				Due:    due,
			},
		}
	}

	return &PostmortemReport{
		ID:                  id,
		Title:               title,
		Impact:              impact,
		RootCause:           rootCause,
		ContributingFactors: factors,
		Events:              tl.Events,
		FirstAnomaly:        tl.FirstAnomaly,
		Anomalies:           tl.Anomalies,
		Timeline:            tl.Timeline,
		Actions:             actions,
	}, nil
}

// CheckPostmortem evaluates a post-mortem document (Markdown or JSON) for SK031-R06 completeness:
// must contain non-empty root cause, at least one action, and an assigned owner.
func CheckPostmortem(data []byte) (*TimelineReport, error) {
	if len(data) > MaxInputBytes {
		return nil, newError(CodeInputTooLarge, "postmortem exceeds MaxInputBytes")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, newError(CodeInvalidInput, "postmortem is empty")
	}

	var hasCause, hasAction, hasOwner bool
	var ts string

	if trimmed[0] == '{' {
		var pm PostmortemReport
		if err := json.Unmarshal(trimmed, &pm); err != nil {
			return nil, newError(CodeInvalidInput, "invalid postmortem JSON")
		}
		hasCause = isValidFieldValue(pm.RootCause)
		for _, a := range pm.Actions {
			if isValidFieldValue(a.Action) {
				hasAction = true
			}
			if isValidFieldValue(a.Owner) {
				hasOwner = true
			}
		}
		if len(pm.Timeline) > 0 {
			ts = pm.Timeline[0].TS
		}
	} else {
		hasCause, hasAction, hasOwner = checkMarkdownSections(string(trimmed))
	}

	if ts == "" {
		ts = "1970-01-01T00:00:00Z"
	}

	anomalies := make([]Anomaly, 0)
	missing := make([]string, 0, 3)
	if !hasCause {
		missing = append(missing, "root_cause")
	}
	if !hasAction {
		missing = append(missing, "action")
	}
	if !hasOwner {
		missing = append(missing, "owner")
	}

	if len(missing) > 0 {
		anomalies = append(anomalies, Anomaly{
			Rule:     RuleR06,
			Index:    0,
			TS:       ts,
			Severity: "error",
			Message:  fmt.Sprintf("postmortem incomplete: missing %s", strings.Join(missing, ", ")),
		})
	}

	firstAnomaly := -1
	if len(anomalies) > 0 {
		firstAnomaly = 0
	}

	return &TimelineReport{
		Events:       1,
		Anomalies:    anomalies,
		FirstAnomaly: firstAnomaly,
	}, nil
}

func isValidFieldValue(s string) bool {
	clean := strings.ToLower(strings.TrimSpace(s))
	if clean == "" || clean == "tbd" || clean == "todo" || clean == "none" || clean == "n/a" || clean == "unassigned" || clean == "unknown" {
		return false
	}
	return true
}

func checkMarkdownSections(md string) (hasCause, hasAction, hasOwner bool) {
	lines := strings.Split(md, "\n")
	section := ""
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "#") {
			switch {
			case strings.Contains(lower, "root cause") || strings.Contains(lower, "causa"):
				section = "cause"
			case strings.Contains(lower, "action") || strings.Contains(lower, "acci"):
				section = "action"
			default:
				section = "other"
			}
			continue
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(lower, "root_cause:") || strings.HasPrefix(lower, "root cause:") {
			val := strings.TrimSpace(strings.SplitN(line, ":", 2)[1])
			if isValidFieldValue(val) {
				hasCause = true
			}
		}
		if strings.HasPrefix(lower, "action:") {
			val := strings.TrimSpace(strings.SplitN(line, ":", 2)[1])
			if isValidFieldValue(val) {
				hasAction = true
			}
		}
		if strings.HasPrefix(lower, "owner:") || strings.Contains(lower, "owner:") {
			idx := strings.Index(lower, "owner:")
			val := strings.TrimSpace(line[idx+len("owner:"):])
			val = strings.TrimRight(val, ")|]")
			if isValidFieldValue(val) {
				hasOwner = true
			}
		}
		switch section {
		case "cause":
			if isValidFieldValue(line) {
				hasCause = true
			}
		case "action":
			if strings.HasPrefix(line, "-") || strings.HasPrefix(line, "*") {
				item := strings.TrimSpace(line[1:])
				if isValidFieldValue(item) {
					hasAction = true
				}
			}
		}
	}
	return hasCause, hasAction, hasOwner
}

// FormatTimeline renders a TimelineReport in "json" or "md" format.
func FormatTimeline(rep *TimelineReport, format string) (string, error) {
	switch format {
	case "json", "":
		// Output format required by ficha: {"events":n,"anomalies":[{"rule","index","ts",...}],"first_anomaly":i}
		out := struct {
			Events       int             `json:"events"`
			Anomalies    []Anomaly       `json:"anomalies"`
			FirstAnomaly int             `json:"first_anomaly"`
			Timeline     []TimelineEvent `json:"timeline,omitempty"`
		}{
			Events:       rep.Events,
			Anomalies:    rep.Anomalies,
			FirstAnomaly: rep.FirstAnomaly,
			Timeline:     rep.Timeline,
		}
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return "", err
		}
		return string(b) + "\n", nil
	case "md":
		var sb strings.Builder
		sb.WriteString("# Incident Timeline Report\n\n")
		sb.WriteString(fmt.Sprintf("- **Events**: %d\n", rep.Events))
		sb.WriteString(fmt.Sprintf("- **First Anomaly Index**: %d\n\n", rep.FirstAnomaly))
		sb.WriteString("## Timeline (UTC)\n\n")
		for _, ev := range rep.Timeline {
			sb.WriteString(fmt.Sprintf("- `[%d]` `%s` **%s**", ev.Index, ev.TS, ev.Type))
			if ev.Tool != "" {
				sb.WriteString(fmt.Sprintf(" (tool: `%s`)", ev.Tool))
			}
			if ev.Tokens > 0 {
				sb.WriteString(fmt.Sprintf(" [tokens: %d]", ev.Tokens))
			}
			if ev.Error != "" {
				sb.WriteString(fmt.Sprintf(" - error: `%s`", ev.Error))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n## Anomalies\n\n")
		if len(rep.Anomalies) == 0 {
			sb.WriteString("No anomalies detected.\n")
		} else {
			for _, a := range rep.Anomalies {
				sb.WriteString(fmt.Sprintf("- **%s** (event `%d` at `%s`): %s\n", a.Rule, a.Index, a.TS, a.Message))
			}
		}
		return sb.String(), nil
	default:
		return "", newError(CodeUsage, fmt.Sprintf("unsupported format %q (want json or md)", format))
	}
}

// FormatPostmortem renders a PostmortemReport in "json" or "md" format.
func FormatPostmortem(pm *PostmortemReport, format string) (string, error) {
	switch format {
	case "json":
		b, err := json.MarshalIndent(pm, "", "  ")
		if err != nil {
			return "", err
		}
		return string(b) + "\n", nil
	case "md", "":
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("# Post-Mortem: %s (%s)\n\n", pm.Title, pm.ID))
		sb.WriteString("## Impact\n\n")
		sb.WriteString(pm.Impact + "\n\n")
		sb.WriteString("## Root Cause\n\n")
		sb.WriteString(pm.RootCause + "\n\n")
		sb.WriteString("## Contributing Factors\n\n")
		for _, f := range pm.ContributingFactors {
			sb.WriteString("- " + f + "\n")
		}
		sb.WriteString("\n## Timeline (UTC)\n\n")
		sb.WriteString(fmt.Sprintf("- **Total Events**: %d\n", pm.Events))
		sb.WriteString(fmt.Sprintf("- **First Anomaly Index**: %d\n\n", pm.FirstAnomaly))
		for _, ev := range pm.Timeline {
			sb.WriteString(fmt.Sprintf("- `[%d]` `%s` **%s**", ev.Index, ev.TS, ev.Type))
			if ev.Tool != "" {
				sb.WriteString(fmt.Sprintf(" (tool: `%s`)", ev.Tool))
			}
			if ev.Error != "" {
				sb.WriteString(fmt.Sprintf(" - error: `%s`", ev.Error))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n## Anomalies\n\n")
		if len(pm.Anomalies) == 0 {
			sb.WriteString("None.\n")
		} else {
			for _, a := range pm.Anomalies {
				sb.WriteString(fmt.Sprintf("- **%s** (event `%d` at `%s`): %s\n", a.Rule, a.Index, a.TS, a.Message))
			}
		}
		sb.WriteString("\n## Actions\n\n")
		for _, act := range pm.Actions {
			sb.WriteString(fmt.Sprintf("- %s (Owner: %s, Due: %s)\n", act.Action, act.Owner, act.Due))
		}
		return sb.String(), nil
	default:
		return "", newError(CodeUsage, fmt.Sprintf("unsupported format %q (want json or md)", format))
	}
}

// FileReader abstracts reading files for deterministic testing.
type FileReader func(path string) ([]byte, error)

// RunCLI executes the CLI command with given arguments and writes output to stdout/stderr.
// Returns exit code: 0 (no findings), 1 (findings detected), 2 (usage or invalid input error).
func RunCLI(args []string, readFile FileReader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: llm-incident <timeline|postmortem|check> [flags]")
		return 2
	}
	sub := args[0]
	if sub == "-h" || sub == "--help" || sub == "help" {
		fmt.Fprintln(stdout, "usage: llm-incident <timeline|postmortem|check> [--in FILE] [--meta FILE] [--postmortem FILE] [--format json|md]")
		return 0
	}

	var inPath, metaPath, pmPath, format string
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--in":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --in requires a file path")
				return 2
			}
			inPath = args[i+1]
			i++
		case "--meta":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --meta requires a file path")
				return 2
			}
			metaPath = args[i+1]
			i++
		case "--postmortem":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --postmortem requires a file path")
				return 2
			}
			pmPath = args[i+1]
			i++
		case "--format":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --format requires json or md")
				return 2
			}
			format = args[i+1]
			i++
		default:
			fmt.Fprintf(stderr, "error: unknown flag %s\n", arg)
			return 2
		}
	}

	switch sub {
	case "timeline":
		if inPath == "" {
			fmt.Fprintln(stderr, "error: timeline requires --in FILE")
			return 2
		}
		if format == "" {
			format = "json"
		}
		data, err := readFile(inPath)
		if err != nil {
			fmt.Fprintf(stderr, "error reading %s: %v\n", inPath, err)
			return 2
		}
		rep, err := AnalyzeTimeline(data, DefaultConfig())
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		out, err := FormatTimeline(rep, format)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprint(stdout, out)
		if len(rep.Anomalies) > 0 {
			return 1
		}
		return 0

	case "postmortem":
		if inPath == "" {
			fmt.Fprintln(stderr, "error: postmortem requires --in FILE")
			return 2
		}
		if format == "" {
			format = "md"
		}
		transcriptData, err := readFile(inPath)
		if err != nil {
			fmt.Fprintf(stderr, "error reading %s: %v\n", inPath, err)
			return 2
		}
		var metaData []byte
		if metaPath != "" {
			metaData, err = readFile(metaPath)
			if err != nil {
				fmt.Fprintf(stderr, "error reading %s: %v\n", metaPath, err)
				return 2
			}
		}
		pm, err := BuildPostmortem(transcriptData, metaData)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		out, err := FormatPostmortem(pm, format)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprint(stdout, out)
		return 0

	case "check":
		target := pmPath
		if target == "" {
			target = inPath
		}
		if target == "" {
			fmt.Fprintln(stderr, "error: check requires --postmortem FILE")
			return 2
		}
		if format == "" {
			format = "json"
		}
		data, err := readFile(target)
		if err != nil {
			fmt.Fprintf(stderr, "error reading %s: %v\n", target, err)
			return 2
		}
		rep, err := CheckPostmortem(data)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		out, err := FormatTimeline(rep, format)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprint(stdout, out)
		if len(rep.Anomalies) > 0 {
			return 1
		}
		return 0

	default:
		fmt.Fprintf(stderr, "error: unknown command %q\n", sub)
		return 2
	}
}
