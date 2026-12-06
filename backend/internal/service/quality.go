package service

import (
	"context"
	"fmt"

	"factiq/internal/domain"
	"factiq/internal/privacy"
)

type Quality struct {
	repo QualityRepository
}

func NewQuality(repo QualityRepository) *Quality {
	return &Quality{repo: repo}
}

// Issues returns the data-issue list (A01), optionally filtered by type, with
// operator names masked according to the viewer's permissions. An empty type or
// domain.FilterAll lists every type.
func (s *Quality) Issues(ctx context.Context, machine, issueType string, viewer domain.User) (domain.A01IssuesResponse, error) {
	if issueType != "" && issueType != domain.FilterAll && !domain.IssueType(issueType).Known() {
		return domain.A01IssuesResponse{}, &domain.InputError{Field: "issue_type", Message: "ไม่รู้จักประเภทประเด็นที่เลือก"}
	}
	data, err := s.repo.DataIssues(ctx, machine)
	if err != nil {
		return domain.A01IssuesResponse{}, fmt.Errorf("load data issues: %w", err)
	}
	filtered := make([]domain.DataIssueRow, 0, len(data.Rows))
	for _, row := range data.Rows {
		if !matches(issueType, string(row.IssueType)) {
			continue
		}
		row.Operator = privacy.MaskThaiName(row.Operator, viewer.CanViewPII)
		filtered = append(filtered, row)
	}
	data.Rows = filtered
	return data, nil
}

// QCStatus returns the per-lot QC status (A02).
func (s *Quality) QCStatus(ctx context.Context, machine string) (domain.A02QCStatusResponse, error) {
	data, err := s.repo.QCStatus(ctx, machine)
	if err != nil {
		return domain.A02QCStatusResponse{}, fmt.Errorf("load QC status: %w", err)
	}
	return data, nil
}
