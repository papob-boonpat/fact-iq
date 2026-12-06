package erp

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"time"
)

// FallbackPrefix marks keys built here, so they can never equal an ERP id.
const FallbackPrefix = "h:"

// KeyBuilder assigns erp_row_id to the rows of ONE complete fetch scope (one
// machine range, job or lot). Rows without an id are keyed by their stable
// identity fields plus an occurrence number, so identical rows are all kept.
// Mutable fields (ended_at, quantities, note) are not part of the key.
//
// Rows must be offered in a deterministic order (sorted by payload hash).
// When ERP later sends a real id, the hash row is no longer seen and normal
// soft-delete reconciliation retires it.
type KeyBuilder struct{ seen map[string]int }

func (b *KeyBuilder) Key(id OptString, identity ...string) string {
	if id.V != nil {
		return *id.V
	}
	h := sha256.New()
	for _, part := range identity {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(part)))
		h.Write(n[:]) // length prefix: ("ab","c") differs from ("a","bc")
		h.Write([]byte(part))
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if b.seen == nil {
		b.seen = map[string]int{}
	}
	b.seen[sum]++
	return FallbackPrefix + sum + "#" + strconv.Itoa(b.seen[sum])
}

func text(s *string) string {
	if s == nil {
		return "\x00"
	}
	return *s
}

func stamp(t *time.Time) string {
	if t == nil {
		return "\x00"
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// Identity lists the fields that make up the fallback key.
func (w WorkSession) Identity() []string {
	return []string{"ws", text(w.MachineCode.V), text(w.LotNo.V), text(w.EmployeeID.V), text(w.ProcessName.V), stamp(w.StartedAt.V)}
}

func (p DailyPlan) Identity() []string {
	return []string{"dp", text(p.JobNo.V), stamp(p.PlanDate.V), text(p.MachineCode.V), text(p.PartNo.V), text(p.ProcessName.V)}
}

func (q QualityResult) Identity() []string {
	return []string{"qr", text(q.LotNo.V), text(q.PartNo.V), text(q.ProcessName.V), text(q.DefectName.V), stamp(q.RecordedOn.V)}
}
