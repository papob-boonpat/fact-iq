// Package ingest turns the IoT box event messages (one topic per machine,
// jkb/bang_khun_thian/area01/G02/<McCode>/event) into stored events, On/Off
// sessions and the exclusive machine state timeline.
package ingest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Topic layout: <prefix>/<McCode>/event.
const (
	TopicPrefix = "jkb/bang_khun_thian/area01/G02/"
	TopicSuffix = "/event"
	// DefaultTopicFilter is the wildcard subscription for every machine.
	DefaultTopicFilter = TopicPrefix + "+" + TopicSuffix
)

// State categories: five independent On/Off flags per machine.
const (
	CatPower        = "POWER"
	CatRunning      = "RUNNING"
	CatMinorStop    = "MINOR_STOP"
	CatBreakdown    = "BREAKDOWN"
	CatPlannedBreak = "PLANNED_BREAK"
)

const (
	TransOn  = "ON"
	TransOff = "OFF"
)

// Timeline states stored in iot.machine_state_intervals.
const (
	StateRun          = "RUN"
	StateIdle         = "IDLE" // powered, nothing else on
	StateMinorStop    = "MINOR_STOP"
	StateBreakdown    = "BREAKDOWN"
	StatePlannedBreak = "PLANNED_BREAK"
	StateOff          = "OFF"
	StateUnknown      = "UNKNOWN"
)

// Reject reasons stored in raw_machine_telemetry.reject_reason.
const (
	RejectBadTopic      = "BAD_TOPIC"
	RejectBadJSON       = "BAD_JSON"
	RejectBadField      = "BAD_FIELD"
	RejectUnknownEvent  = "UNKNOWN_EVENT"
	RejectTopicMismatch = "TOPIC_MISMATCH"
	RejectClockSkew     = "CLOCK_SKEW"
	RejectUnknownMach   = "UNKNOWN_MACHINE"
	RejectMACMismatch   = "MAC_MISMATCH"
)

// MaxClockSkew is how far in the future a device timestamp may be. Past
// timestamps are accepted: a box that was offline replays its backlog.
const MaxClockSkew = 5 * time.Minute

// EventTimeTolerance is how far eventTime may differ from timestamp before the
// message is flagged; timestamp still decides.
const EventTimeTolerance = 2 * time.Second

type eventDef struct{ category, transition string }

// eventNames is the allow-list of the ten events.
var eventNames = map[string]eventDef{
	"Machine On":             {CatPower, TransOn},
	"Machine Off":            {CatPower, TransOff},
	"Machine Running On":     {CatRunning, TransOn},
	"Machine Running Off":    {CatRunning, TransOff},
	"Machine Minor Stop On":  {CatMinorStop, TransOn},
	"Machine Minor Stop Off": {CatMinorStop, TransOff},
	"Machine Break Down On":  {CatBreakdown, TransOn},
	"Machine Break Down Off": {CatBreakdown, TransOff},
	"Machine Break On":       {CatPlannedBreak, TransOn},
	"Machine Break Off":      {CatPlannedBreak, TransOff},
}

// Event is one validated message.
type Event struct {
	Machine    string // machineId, equal to the topic's McCode
	MAC        string // upper-case
	At         time.Time
	EventTime  time.Time
	Name       string // the event string as sent
	Category   string
	Transition string
	PartID     string // "" = none
	LotID      string
	User       string
	Cause      string
	// TimeDisagree is set when eventTime differs from timestamp by more than EventTimeTolerance.
	TimeDisagree bool
}

// Reject is a message that cannot be used. It is kept raw and acknowledged.
type Reject struct {
	Reason string
	Detail string
}

func (r *Reject) Error() string { return r.Reason + ": " + r.Detail }

func reject(reason, format string, a ...any) *Reject {
	return &Reject{Reason: reason, Detail: fmt.Sprintf(format, a...)}
}

// McCodeFromTopic returns the machine code of a topic of the form
// jkb/bang_khun_thian/area01/G02/<McCode>/event.
func McCodeFromTopic(topic string) (string, bool) {
	if !strings.HasPrefix(topic, TopicPrefix) || !strings.HasSuffix(topic, TopicSuffix) {
		return "", false
	}
	mc := strings.TrimSuffix(strings.TrimPrefix(topic, TopicPrefix), TopicSuffix)
	if mc == "" || strings.ContainsAny(mc, "/+#") {
		return "", false
	}
	return mc, true
}

var macPattern = regexp.MustCompile(`^([0-9A-F]{2}:){5}[0-9A-F]{2}$`)

var requiredKeys = []string{"timestamp", "macLan1", "machineId", "event", "eventTime", "partId", "lotId", "user", "cause"}

// ParseEvent validates a message published on topic.
//
// All nine keys must be present. user and cause may be null; partId and lotId
// must be strings (empty means none). timestamp is a JSON integer in Unix
// milliseconds and decides every pairing; eventTime is kept for audit.
func ParseEvent(topic string, payload []byte, now time.Time) (Event, *Reject) {
	mc, ok := McCodeFromTopic(topic)
	if !ok {
		return Event{}, reject(RejectBadTopic, "topic %q", topic)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(payload, &m); err != nil || m == nil {
		return Event{}, reject(RejectBadJSON, "payload is not a JSON object")
	}
	for _, k := range requiredKeys {
		if _, present := m[k]; !present {
			return Event{}, reject(RejectBadField, "missing %s", k)
		}
	}
	var e Event

	// timestamp: a bare integer, never a string or a fraction.
	tsRaw := bytes.TrimSpace(m["timestamp"])
	ts, err := strconv.ParseInt(string(tsRaw), 10, 64)
	if err != nil || ts < 1_000_000_000_000 { // below 2001 in ms: seconds or junk
		return Event{}, reject(RejectBadField, "timestamp must be an integer in Unix milliseconds")
	}
	e.At = time.UnixMilli(ts).UTC()
	if e.At.After(now.Add(MaxClockSkew)) {
		return Event{}, reject(RejectClockSkew, "timestamp %s is in the future", e.At.Format(time.RFC3339))
	}

	str := func(key string) (string, *Reject) {
		var s string
		if bytes.Equal(bytes.TrimSpace(m[key]), []byte("null")) { // Unmarshal would accept it as ""
			return "", reject(RejectBadField, "%s must be a string, not null", key)
		}
		if err := json.Unmarshal(m[key], &s); err != nil {
			return "", reject(RejectBadField, "%s must be a string", key)
		}
		return strings.TrimSpace(s), nil
	}
	nullable := func(key string) (string, *Reject) {
		if bytes.Equal(bytes.TrimSpace(m[key]), []byte("null")) {
			return "", nil
		}
		s, r := str(key)
		return cleanText(s), r
	}

	var r *Reject
	if e.MAC, r = str("macLan1"); r != nil {
		return Event{}, r
	}
	e.MAC = strings.ToUpper(e.MAC)
	if !macPattern.MatchString(e.MAC) {
		return Event{}, reject(RejectBadField, "macLan1 must look like AA:BB:CC:DD:EE:FF")
	}
	if e.Machine, r = str("machineId"); r != nil {
		return Event{}, r
	}
	if e.Machine == "" {
		return Event{}, reject(RejectBadField, "machineId is empty")
	}
	if e.Machine != mc {
		return Event{}, reject(RejectTopicMismatch, "topic machine %q, payload machineId %q", mc, e.Machine)
	}
	if e.Name, r = str("event"); r != nil {
		return Event{}, r
	}
	def, known := eventNames[e.Name]
	if !known {
		return Event{}, reject(RejectUnknownEvent, "event %q", e.Name)
	}
	e.Category, e.Transition = def.category, def.transition

	et, r := str("eventTime")
	if r != nil {
		return Event{}, r
	}
	if e.EventTime, err = time.Parse(time.RFC3339, et); err != nil {
		return Event{}, reject(RejectBadField, "eventTime must be RFC 3339 with an offset")
	}
	if d := e.EventTime.Sub(e.At); d > EventTimeTolerance || d < -EventTimeTolerance {
		e.TimeDisagree = true
	}

	for key, dst := range map[string]*string{"partId": &e.PartID, "lotId": &e.LotID} {
		s, r := str(key)
		if r != nil {
			return Event{}, r
		}
		*dst = cleanText(s)
	}
	if e.User, r = nullable("user"); r != nil {
		return Event{}, r
	}
	if e.Cause, r = nullable("cause"); r != nil {
		return Event{}, r
	}
	return e, nil
}

// cleanText maps "no value" markers ("", "**") to the empty string.
func cleanText(s string) string {
	s = strings.TrimSpace(s)
	if strings.Trim(s, "*") == "" {
		return ""
	}
	return s
}
