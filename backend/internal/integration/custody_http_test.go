package integration

import (
	"context"
	"net/http"
	"testing"
	"time"

	"eldercare-coordination/internal/domain"
	"eldercare-coordination/internal/httpapi"
	"eldercare-coordination/internal/repository"
	"eldercare-coordination/internal/service"
)

func TestHandoffRejectsIncompleteHandoffInput(t *testing.T) {
	pool, ctx := openDatabase(t)
	defer pool.Close()
	staff := insertStaffMember(t, ctx, pool, "caregiver")
	svc := service.New(repository.NewPostgres(pool))
	_, task := createWorkflowUntilCollected(t, ctx, svc, staff)
	handler := httpapi.New(svc, pool.Ping).Handler()
	apiRequest(t, handler, http.MethodPost, "/v1/care_tasks/"+task.ID+"/handoff", map[string]any{"to_staff": staff, "location": "", "recorded_at": time.Now().UTC(), "version": 2}, staff, http.StatusConflict, nil)
	loaded, err := repository.NewPostgres(pool).GetCareTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != "completed" {
		t.Fatalf("status=%s", loaded.Status)
	}
}

func createWorkflowUntilCollected(t *testing.T, ctx context.Context, svc *service.Service, staff string) (service.CreatePlanResponse, domain.CareTask) {
	t.Helper()
	now := time.Now().UTC()
	svc.WithClock(func() time.Time { return now })
	plan, err := svc.CreatePlan(ctx, service.RequestMeta{RequestID: "handoff"}, service.CreatePlanRequest{Code: "CUSTODY-PLAN", Name: "Handoff", Timezone: "UTC", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), CreatedBy: staff, Residents: []repository.ResidentInput{{Code: "CUSTODY-SITE", RoomLabel: "A", RequiredTasks: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SchedulePlan(ctx, service.RequestMeta{RequestID: "schedule"}, plan.Plan.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := svc.ActivatePlan(ctx, service.RequestMeta{RequestID: "completeing"}, plan.Plan.ID, 2); err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateCareTask(ctx, service.RequestMeta{RequestID: "care_task"}, repository.CareTaskInput{PlanID: plan.Plan.ID, ResidentID: plan.ResidentIDs[0], TaskCode: "CUSTODY-SAMPLE", ExpiresAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CompleteCareTask(ctx, service.RequestMeta{RequestID: "complete"}, task.ID, 1); err != nil {
		t.Fatal(err)
	}
	return plan, task
}
