// Package ingest turns the IoT box MQTT messages (topics Data and Event) into
// raw telemetry rows and machine state intervals.
package ingest

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"factiq/internal/erp"
)

// State values stored in the database. UNKNOWN is never read from a message:
// it is inferred by the Tracker from silence.
const (
	StateRun     = "RUN"
	StateStop    = "STOP"
	StateUnknown = "UNKNOWN"
)

// Reading is one decoded Data message.
type Reading struct {
	ObservedAt time.Time
	MAC        string
	MachineID  string // Product.MachineID as the box sent it
	State      string // RUN or STOP
}

// LogEvent is one decoded Event message.
type LogEvent struct {
	ObservedAt time.Time
	MAC        string
	MachineID  string
	Event      string
	Cause      string // MachineCause; "**" or empty means none given
}

type dataMessage struct {
	Data struct {
		Timestamp int64  `json:"timestamp"`
		MAC       string `json:"MACLan1"`
		Machine   struct {
			Status  string `json:"Status"`
			Running bool   `json:"Running"`
		} `json:"Machine"`
		Product struct {
			MachineID string `json:"MachineID"`
		} `json:"Product"`
	} `json:"data"`
}

type eventMessage struct {
	Event struct {
		Timestamp int64  `json:"timestamp"`
		MAC       string `json:"MACLan1"`
		Log       struct {
			MachineEvent string `json:"MachineEvent"`
			MachineID    string `json:"MachineID"`
			TimeEvent    string `json:"TimeEvent"`
			MachineCause string `json:"MachineCause"`
		} `json:"Log"`
	} `json:"Event"`
}

// ParseData decodes a Data payload.
//
// State rule: RUN only when Machine.Status is "ON" and Machine.Running is true.
// Anything else the box reports (OFF, or ON while not running) is STOP. The
// BreakDown and MinorStop flags and the box's own OEE values are ignored: a
// breakdown is not claimed without a cause from the floor or the ERP.
func ParseData(payload []byte) (Reading, error) {
	var m dataMessage
	if err := json.Unmarshal(payload, &m); err != nil {
		return Reading{}, fmt.Errorf("decode Data: %w", err)
	}
	d := m.Data
	if d.Timestamp <= 0 {
		return Reading{}, fmt.Errorf("Data has no timestamp")
	}
	state := StateStop
	if strings.EqualFold(d.Machine.Status, "ON") && d.Machine.Running {
		state = StateRun
	}
	return Reading{
		ObservedAt: time.UnixMilli(d.Timestamp).UTC(),
		MAC:        strings.TrimSpace(d.MAC),
		MachineID:  strings.TrimSpace(d.Product.MachineID),
		State:      state,
	}, nil
}

// ParseEvent decodes an Event payload. The message timestamp is UTC epoch
// milliseconds; Log.TimeEvent ("YYYY-MM-DD,HH:mm") is Bangkok wall clock and
// is used only when the timestamp is missing.
func ParseEvent(payload []byte) (LogEvent, error) {
	var m eventMessage
	if err := json.Unmarshal(payload, &m); err != nil {
		return LogEvent{}, fmt.Errorf("decode Event: %w", err)
	}
	e := m.Event
	ev := LogEvent{
		MAC:       strings.TrimSpace(e.MAC),
		MachineID: strings.TrimSpace(e.Log.MachineID),
		Event:     strings.TrimSpace(e.Log.MachineEvent),
		Cause:     cleanCause(e.Log.MachineCause),
	}
	switch {
	case e.Timestamp > 0:
		ev.ObservedAt = time.UnixMilli(e.Timestamp).UTC()
	case e.Log.TimeEvent != "":
		t, err := time.ParseInLocation("2006-01-02,15:04", e.Log.TimeEvent, erp.Bangkok)
		if err != nil {
			return LogEvent{}, fmt.Errorf("Event TimeEvent %q: %w", e.Log.TimeEvent, err)
		}
		ev.ObservedAt = t.UTC()
	default:
		return LogEvent{}, fmt.Errorf("Event has no time")
	}
	return ev, nil
}

// cleanCause maps the box's "no value" markers to empty.
func cleanCause(s string) string {
	s = strings.TrimSpace(s)
	if strings.Trim(s, "*") == "" {
		return ""
	}
	return s
}
