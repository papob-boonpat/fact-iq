package domain

// OperatorRecord holds the raw per-operator totals that rates are derived from.
type OperatorRecord struct {
	ID      string
	Name    string
	Rounds  int
	WorkMin float64
	// RatedWorkMin is the time on parts that have a standard cycle time; the
	// denominator of "% of standard". nil means WorkMin is used (the demo data);
	// zero means no standard, so there is no percentage.
	RatedWorkMin *float64
	Qty          int
	IdealMin     float64
	Lots         int
	Machine      string
	SKU          string
	Process      string
	SoloQ        *float64
	SoloLots     int
	EstQ         *float64
	SharedLots   int
}

// OperatorFilter narrows the operator list. Empty or FilterAll disables a field.
type OperatorFilter struct {
	SKU     string
	Machine string
}

type OperatorMetric struct {
	// RowKey identifies the row: an operator has one row per part, process and machine.
	RowKey       string   `json:"row_key"`
	OperatorID   string   `json:"operator_id"`
	Name         string   `json:"name"`
	Rounds       int      `json:"rounds"`
	Hours        float64  `json:"hours"`
	Qty          int      `json:"qty"`
	PiecesPerMin *float64 `json:"pieces_per_min"`
	StdPct       *float64 `json:"std_pct"`
	Lots         int      `json:"lots"`
	Machine      string   `json:"machine"`
	SKU          string   `json:"sku"`
	Process      string   `json:"process"`
}

type OperatorQualityRow struct {
	RowKey         string   `json:"row_key"`
	OperatorID     string   `json:"operator_id"`
	Name           string   `json:"name"`
	SoloQualityPct *float64 `json:"solo_quality_pct"`
	SoloLotCount   int      `json:"solo_lot_count"`
	EstQualityPct  *float64 `json:"est_quality_pct"`
	SharedLotCount int      `json:"shared_lot_count"`
	SKU            string   `json:"sku"`
	Process        string   `json:"process"`
	Machine        string   `json:"machine"`
}

type U01OperatorsResponse struct {
	Operators []OperatorMetric     `json:"operators"`
	Quality   []OperatorQualityRow `json:"quality"`
	SKUs      []string             `json:"skus"`
	Machines  []string             `json:"machines"`
}

// Key identifies the operator's row: operator, part, process and machine.
func (o OperatorRecord) Key() string {
	return o.ID + "|" + o.SKU + "|" + o.Process + "|" + o.Machine
}
