package domain

// DataSource tells the UI how trustworthy a figure is.
type DataSource string

const (
	SourceReal      DataSource = "จริง"
	SourceSimulated DataSource = "จำลอง"
	SourceAssumed   DataSource = "สมมติ"
)

type KPICard struct {
	Key        string     `json:"key"`
	Label      string     `json:"label"`
	Value      string     `json:"value"`
	Note       string     `json:"note"`
	DataSource DataSource `json:"data_source"`
}
