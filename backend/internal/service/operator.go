package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"factiq/internal/domain"
	"factiq/internal/oee"
	"factiq/internal/privacy"
)

type Operators struct {
	repo OperatorRepository
}

func NewOperators(repo OperatorRepository) *Operators {
	return &Operators{repo: repo}
}

// List returns operator performance (best first) and per-operator quality,
// masked according to the viewer's permissions.
func (s *Operators) List(ctx context.Context, filter domain.OperatorFilter, viewer domain.User) (domain.U01OperatorsResponse, error) {
	// The repository is asked for every machine so that the filter options
	// always reflect the unfiltered data set.
	records, err := s.repo.Operators(ctx, "")
	if err != nil {
		return domain.U01OperatorsResponse{}, fmt.Errorf("load operators: %w", err)
	}

	metrics := make([]domain.OperatorMetric, 0, len(records))
	quality := make([]domain.OperatorQualityRow, 0, len(records))
	skus := []string{domain.FilterAll}
	machines := []string{domain.FilterAll}

	for _, op := range records {
		// Filter options always reflect the unfiltered data set.
		skus = appendUnique(skus, op.SKU)
		machines = appendUnique(machines, op.Machine)

		if !matches(filter.SKU, op.SKU) || !matches(filter.Machine, op.Machine) {
			continue
		}
		name := privacy.MaskThaiName(op.Name, viewer.CanViewPII)
		ppm, std := oee.OperatorRates(op.Qty, op.IdealMin, op.WorkMin)
		// "% of standard" compares with the time on rated parts only.
		if op.RatedWorkMin != nil {
			_, std = oee.OperatorRates(op.Qty, op.IdealMin, *op.RatedWorkMin)
		}
		metrics = append(metrics, domain.OperatorMetric{
			RowKey:       op.Key(),
			OperatorID:   op.ID,
			Name:         name,
			Rounds:       op.Rounds,
			Hours:        float64(int(op.WorkMin/60.0*10)) / 10.0, // truncated to 1 decimal
			Qty:          op.Qty,
			PiecesPerMin: ppm,
			StdPct:       std,
			Lots:         op.Lots,
			Machine:      op.Machine,
			SKU:          op.SKU,
			Process:      op.Process,
		})
		quality = append(quality, domain.OperatorQualityRow{
			RowKey:         op.Key(),
			OperatorID:     op.ID,
			Name:           name,
			SoloQualityPct: op.SoloQ,
			SoloLotCount:   op.SoloLots,
			EstQualityPct:  op.EstQ,
			SharedLotCount: op.SharedLots,
			SKU:            op.SKU,
			Process:        op.Process,
			Machine:        op.Machine,
		})
	}

	slices.SortStableFunc(metrics, func(a, b domain.OperatorMetric) int {
		return cmp.Compare(valueOrZero(b.StdPct), valueOrZero(a.StdPct))
	})

	return domain.U01OperatorsResponse{
		Operators: metrics,
		Quality:   quality,
		SKUs:      skus,
		Machines:  machines,
	}, nil
}

func matches(filter, value string) bool {
	return filter == "" || filter == domain.FilterAll || filter == value
}

func appendUnique(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

func valueOrZero(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
