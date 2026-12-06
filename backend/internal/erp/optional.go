package erp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"math/big"
	"strings"
	"time"
	_ "time/tzdata" // Asia/Bangkok must load in minimal containers
)

// Bangkok is the zone of every ERP wall-clock time and business date.
var Bangkok = mustLoad("Asia/Bangkok")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// The Opt types keep "missing" apart from zero: JSON null, an absent field and a
// blank string all decode to a nil V. A malformed value is an error, so that a
// bad response fails its fetch instead of being stored as missing.

type OptString struct{ V *string }

type OptInt struct{ V *int64 }

// OptDecimal keeps the ERP's decimal text so no precision is lost.
type OptDecimal struct{ V *string }

type OptTime struct{ V *time.Time }

// scalar returns the trimmed text of a JSON string or number, or nil when blank.
func scalar(data []byte) (*string, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		return nil, nil
	}
	var s string
	if data[0] == '"' {
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, err
		}
	} else {
		var n json.Number
		if err := json.Unmarshal(data, &n); err != nil {
			return nil, fmt.Errorf("expected string or number, got %s", data)
		}
		s = n.String()
	}
	if s = strings.TrimSpace(s); s == "" {
		return nil, nil
	}
	return &s, nil
}

func (o *OptString) UnmarshalJSON(data []byte) (err error) {
	o.V, err = scalar(data)
	return err
}

// Unescaped decodes HTML entities, for part_name.
func (o OptString) Unescaped() *string {
	if o.V == nil {
		return nil
	}
	s := strings.TrimSpace(html.UnescapeString(*o.V))
	if s == "" {
		return nil
	}
	return &s
}

// UnmarshalJSON accepts whole numbers only ("12" and "12.00"); a fraction is an
// error rather than being truncated.
func (o *OptInt) UnmarshalJSON(data []byte) error {
	s, err := scalar(data)
	if err != nil || s == nil {
		o.V = nil
		return err
	}
	r, ok := new(big.Rat).SetString(*s)
	if !ok || !r.IsInt() || !r.Num().IsInt64() {
		return fmt.Errorf("not a whole number: %q", *s)
	}
	v := r.Num().Int64()
	o.V = &v
	return nil
}

func (o *OptDecimal) UnmarshalJSON(data []byte) error {
	s, err := scalar(data)
	if err != nil || s == nil {
		o.V = nil
		return err
	}
	if _, ok := new(big.Rat).SetString(*s); !ok {
		return fmt.Errorf("not a number: %q", *s)
	}
	o.V = s
	return nil
}

// UnmarshalJSON reads RFC 3339, or zone-less times as Bangkok wall clock. The
// MySQL zero date counts as missing.
func (o *OptTime) UnmarshalJSON(data []byte) error {
	s, err := scalar(data)
	if err != nil || s == nil || strings.HasPrefix(*s, "0000-00-00") {
		o.V = nil
		return err
	}
	if t, err := time.Parse(time.RFC3339, *s); err == nil {
		o.V = &t
		return nil
	}
	for _, layout := range []string{time.DateTime, "2006-01-02T15:04:05", "2006-01-02 15:04", time.DateOnly} {
		if t, err := time.ParseInLocation(layout, *s, Bangkok); err == nil {
			o.V = &t
			return nil
		}
	}
	return fmt.Errorf("unrecognised time %q", *s)
}
