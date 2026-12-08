package ingest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const sampleTopic = "jkb/bang_khun_thian/area01/G02/S-TW-21/event"

// sample is the specification's example payload (timestamp = eventTime instant).
const sample = `{"timestamp":1796642542000,"macLan1":"02:00:0A:4D:D9:B8","machineId":"S-TW-21","event":"Machine Break Off","eventTime":"2026-12-07T18:22:22+07:00","partId":"FGI2NCN011-001","lotId":"PN6909061","user":null,"cause":null}`

var sampleNow = time.UnixMilli(1796642542000).Add(time.Minute)

func TestParseEventSample(t *testing.T) {
	e, rej := ParseEvent(sampleTopic, []byte(sample), sampleNow)
	if rej != nil {
		t.Fatal(rej)
	}
	if e.Category != CatPlannedBreak || e.Transition != TransOff || e.Machine != "S-TW-21" || e.User != "" || e.Cause != "" ||
		e.PartID != "FGI2NCN011-001" || e.LotID != "PN6909061" || e.TimeDisagree {
		t.Fatalf("%+v", e)
	}
	if !e.At.Equal(e.EventTime) {
		t.Fatalf("timestamp %v and eventTime %v should be the same instant", e.At, e.EventTime)
	}
}

func payload(mut func(m map[string]string)) []byte {
	m := map[string]string{
		"timestamp": "1796642542000", "macLan1": `"02:00:0a:4d:d9:b8"`, "machineId": `"S-TW-21"`, "event": `"Machine On"`,
		"eventTime": `"2026-12-07T18:22:22+07:00"`, "partId": `"P1"`, "lotId": `"L1"`, "user": "null", "cause": "null",
	}
	if mut != nil {
		mut(m)
	}
	var parts []string
	for k, v := range m {
		parts = append(parts, fmt.Sprintf("%q:%s", k, v))
	}
	return []byte("{" + strings.Join(parts, ",") + "}")
}

func TestParseEventAllTenEvents(t *testing.T) {
	want := map[string][2]string{
		"Machine On": {CatPower, TransOn}, "Machine Off": {CatPower, TransOff},
		"Machine Running On": {CatRunning, TransOn}, "Machine Running Off": {CatRunning, TransOff},
		"Machine Minor Stop On": {CatMinorStop, TransOn}, "Machine Minor Stop Off": {CatMinorStop, TransOff},
		"Machine Break Down On": {CatBreakdown, TransOn}, "Machine Break Down Off": {CatBreakdown, TransOff},
		"Machine Break On": {CatPlannedBreak, TransOn}, "Machine Break Off": {CatPlannedBreak, TransOff},
	}
	for name, w := range want {
		e, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["event"] = fmt.Sprintf("%q", name) }), sampleNow)
		if rej != nil || e.Category != w[0] || e.Transition != w[1] {
			t.Errorf("%s: %+v %v", name, e, rej)
		}
	}
	if len(want) != 10 || len(eventNames) != 10 {
		t.Fatalf("allow-list has %d entries", len(eventNames))
	}
}

func TestParseEventMissingEachKey(t *testing.T) {
	for _, k := range requiredKeys {
		_, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { delete(m, k) }), sampleNow)
		if rej == nil || rej.Reason != RejectBadField || !strings.Contains(rej.Detail, k) {
			t.Errorf("missing %s: %v", k, rej)
		}
	}
}

func TestParseEventNullableAndCleaning(t *testing.T) {
	for _, c := range []struct{ raw, want string }{{"null", ""}, {`""`, ""}, {`"**"`, ""}, {`"ไฟตก"`, "ไฟตก"}} {
		e, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["user"], m["cause"] = c.raw, c.raw }), sampleNow)
		if rej != nil || e.User != c.want || e.Cause != c.want {
			t.Errorf("%s: %+v %v", c.raw, e, rej)
		}
	}
	// partId and lotId must be strings: null is not accepted, "" means none.
	if _, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["partId"] = "null" }), sampleNow); rej == nil {
		t.Error("partId null must be rejected")
	}
	e, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["lotId"] = `""` }), sampleNow)
	if rej != nil || e.LotID != "" {
		t.Errorf("empty lotId: %+v %v", e, rej)
	}
}

func TestParseEventTimestampForms(t *testing.T) {
	bad := []string{`"1796642542000"`, "1796642542.5", "0", "-5", "1796642542", "1.796642542e12", "null"}
	for _, ts := range bad {
		if _, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["timestamp"] = ts }), sampleNow); rej == nil {
			t.Errorf("timestamp %s must be rejected", ts)
		}
	}
	future := fmt.Sprint(sampleNow.Add(10 * time.Minute).UnixMilli())
	if _, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["timestamp"] = future }), sampleNow); rej == nil || rej.Reason != RejectClockSkew {
		t.Errorf("future timestamp: %v", rej)
	}
	// An old timestamp is a replayed backlog and is accepted.
	if _, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["timestamp"] = "1700000000000" }), sampleNow); rej != nil {
		t.Errorf("old timestamp: %v", rej)
	}
}

func TestParseEventTimeAndTopicChecks(t *testing.T) {
	for _, et := range []string{`"2026-12-07T18:22:22"`, `"not a time"`, "5"} {
		if _, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["eventTime"] = et }), sampleNow); rej == nil {
			t.Errorf("eventTime %s must be rejected", et)
		}
	}
	e, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["eventTime"] = `"2026-12-07T18:22:32+07:00"` }), sampleNow)
	if rej != nil || !e.TimeDisagree {
		t.Errorf("10 s apart: %+v %v", e, rej)
	}
	if _, rej := ParseEvent("jkb/bang_khun_thian/area01/G02/S-CT-11/event", payload(nil), sampleNow); rej == nil || rej.Reason != RejectTopicMismatch {
		t.Errorf("topic mismatch: %v", rej)
	}
	for _, topic := range []string{"Data", "Event", "jkb/bang_khun_thian/area01/G02/S-TW-21/Data", "jkb/bang_khun_thian/area01/G02/a/b/event", "other/area01/G02/S-TW-21/event"} {
		if _, rej := ParseEvent(topic, payload(nil), sampleNow); rej == nil || rej.Reason != RejectBadTopic {
			t.Errorf("topic %q: %v", topic, rej)
		}
	}
	for _, ev := range []string{"machine on", "Machine On ", "Machine Break", "Machine Pause On"} {
		_, rej := ParseEvent(sampleTopic, payload(func(m map[string]string) { m["event"] = fmt.Sprintf("%q", ev) }), sampleNow)
		if ev == "Machine On " { // trimmed
			if rej != nil {
				t.Errorf("trailing space should be trimmed: %v", rej)
			}
			continue
		}
		if rej == nil || rej.Reason != RejectUnknownEvent {
			t.Errorf("event %q: %v", ev, rej)
		}
	}
	if _, rej := ParseEvent(sampleTopic, []byte(`[1,2]`), sampleNow); rej == nil || rej.Reason != RejectBadJSON {
		t.Errorf("array payload: %v", rej)
	}
}
