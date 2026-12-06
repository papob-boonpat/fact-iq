package syncer

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"factiq/internal/erp"
	"factiq/internal/erp/client"
	"factiq/internal/erp/staging"
)

type fakeAPI struct {
	sessions    []erp.WorkSession
	sessionsErr error
	failLot     string
}

func (f fakeAPI) WorkSessions(context.Context, string, erp.DateRange) ([]erp.WorkSession, error) {
	return f.sessions, f.sessionsErr
}
func (f fakeAPI) DailyPlans(context.Context, string) ([]erp.DailyPlan, error) { return nil, nil }
func (f fakeAPI) QualityResults(_ context.Context, lot string) ([]erp.QualityResult, error) {
	if lot == f.failLot {
		return nil, errors.New("boom")
	}
	return nil, nil
}

type fakeStaging struct {
	mu          sync.Mutex
	sessionsOK  []bool // Scope.Complete of each session apply
	appliedLots []string
}

func (f *fakeStaging) ApplyWorkSessions(_ context.Context, s staging.Scope, _ string, _ erp.DateRange, rows []erp.WorkSession) (staging.Outcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessionsOK = append(f.sessionsOK, s.Complete)
	return staging.Outcome{Upserted: len(rows)}, nil
}
func (f *fakeStaging) ApplyDailyPlans(context.Context, staging.Scope, string, []erp.DailyPlan) (staging.Outcome, error) {
	return staging.Outcome{}, nil
}
func (f *fakeStaging) ApplyQualityResults(_ context.Context, _ staging.Scope, lot string, _ []erp.QualityResult) (staging.Outcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.appliedLots = append(f.appliedLots, lot)
	return staging.Outcome{Upserted: 1}, nil
}

type fakeState struct {
	synced  bool
	pending []string
	status  error
	runs    int
}

func (s *fakeState) TargetMachines(context.Context) ([]string, error)       { return nil, nil }
func (s *fakeState) Checkpoint(context.Context, string) (Checkpoint, error) { return Checkpoint{}, nil }
func (s *fakeState) StartRun(context.Context, Trigger, string, erp.DateRange) (int64, error) {
	s.runs++
	return 7, nil
}
func (s *fakeState) FinishRun(_ context.Context, _ int64, _ Report, cause error) error {
	s.status = cause
	return nil
}
func (s *fakeState) AdvanceBackfill(context.Context, string, time.Time, bool) error { return nil }
func (s *fakeState) MarkSynced(context.Context, string, erp.DateRange, int64, time.Time) error {
	s.synced = true
	return nil
}
func (s *fakeState) PendingQCLots(context.Context, time.Time) ([]string, error) {
	return s.pending, nil
}

type noLock struct{}

func (noLock) Lock(context.Context) (func(), error) { return func() {}, nil }

func ws(lot, job string) erp.WorkSession {
	s := func(v string) erp.OptString { return erp.OptString{V: &v} }
	return erp.WorkSession{LotNo: s(lot), JobNo: s(job)}
}

var rng = erp.DateRange{From: time.Date(2020, 3, 1, 0, 0, 0, 0, erp.Bangkok), To: time.Date(2020, 3, 5, 0, 0, 0, 0, erp.Bangkok)}

func TestSyncMarksSyncedAndQueriesPendingLots(t *testing.T) {
	st, state := &fakeStaging{}, &fakeState{pending: []string{"OLD"}}
	s := &Syncer{API: fakeAPI{sessions: []erp.WorkSession{ws("L1", "J1"), ws("L1", "J1")}}, Staging: st, State: state, Lock: noLock{}, QCWindowDays: 90}
	rep, err := s.Sync(context.Background(), TriggerScheduled, "M1", rng)
	if err != nil || !state.synced {
		t.Fatalf("err=%v synced=%v", err, state.synced)
	}
	if len(st.appliedLots) != 2 || rep.Lots != 2 { // L1 once, plus the pending OLD
		t.Fatalf("lots queried = %v, report %+v", st.appliedLots, rep)
	}
}

func TestSyncOneFailedLotLeavesDaysUnsynced(t *testing.T) {
	st, state := &fakeStaging{}, &fakeState{}
	s := &Syncer{API: fakeAPI{sessions: []erp.WorkSession{ws("L1", "J1"), ws("L2", "J2")}, failLot: "L2"}, Staging: st, State: state, Lock: noLock{}}
	rep, err := s.Sync(context.Background(), TriggerScheduled, "M1", rng)
	if err == nil || state.synced || rep.FailedLots != 1 {
		t.Fatalf("err=%v synced=%v rep=%+v", err, state.synced, rep)
	}
	if len(st.appliedLots) != 1 || st.appliedLots[0] != "L1" {
		t.Fatalf("the healthy lot must still be applied: %v", st.appliedLots)
	}
}

func TestSyncIncompleteSessionsNeverSoftDelete(t *testing.T) {
	st, state := &fakeStaging{}, &fakeState{}
	s := &Syncer{API: fakeAPI{sessions: []erp.WorkSession{ws("L1", "J1")}, sessionsErr: client.ErrIncomplete}, Staging: st, State: state, Lock: noLock{}}
	if _, err := s.Sync(context.Background(), TriggerManual, "M1", rng); err == nil {
		t.Fatal("expected an error")
	}
	if len(st.sessionsOK) != 1 || st.sessionsOK[0] {
		t.Fatalf("incomplete fetch must be applied with Complete=false: %v", st.sessionsOK)
	}
	if state.synced {
		t.Fatal("days must not be marked synced")
	}
}
