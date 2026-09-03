package repository

import (
	"context"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/appcalllog"
	"github.com/Wei-Shaw/sub2api/ent/predicate"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type appCallLogRepository struct {
	client *dbent.Client
}

func NewAppCallLogRepository(client *dbent.Client) service.AppCallLogRepository {
	return &appCallLogRepository{client: client}
}

func (r *appCallLogRepository) Create(ctx context.Context, item *service.AppCallLog) error {
	client := clientFromContext(ctx, r.client)
	created, err := client.AppCallLog.Create().
		SetUserID(item.UserID).
		SetRoom(item.Room).
		SetAction(item.Action).
		SetCreatedAt(item.CreatedAt).
		Save(ctx)
	if err != nil {
		return err
	}
	item.ID = created.ID
	return nil
}

func (r *appCallLogRepository) CountByUserAndDate(
	ctx context.Context,
	userID string,
	date time.Time,
) (service.AppCallCountSummary, error) {
	end := date.AddDate(0, 0, 1)
	base := []predicate.AppCallLog{
		appcalllog.CreatedAtGTE(date),
		appcalllog.CreatedAtLT(end),
	}
	if userID != "" {
		base = append(base, appcalllog.UserIDEQ(userID))
	}

	total, err := r.client.AppCallLog.Query().Where(base...).Count(ctx)
	if err != nil {
		return service.AppCallCountSummary{}, err
	}

	byAction := make(map[string]int64)
	for _, action := range []string{
		service.AppCallActionInject,
		service.AppCallActionInjectOff,
		service.AppCallActionPeek,
	} {
		count, countErr := r.client.AppCallLog.Query().Where(append(
			append([]predicate.AppCallLog{}, base...),
			appcalllog.ActionEQ(action),
		)...).Count(ctx)
		if countErr != nil {
			return service.AppCallCountSummary{}, countErr
		}
		byAction[action] = int64(count)
	}

	return service.AppCallCountSummary{
		UserID:     userID,
		Date:       date.Format(service.AppStatsDateFormat),
		TotalCalls: int64(total),
		ByAction:   byAction,
	}, nil
}

func (r *appCallLogRepository) List(
	ctx context.Context,
	params pagination.PaginationParams,
	filter service.AppCallLogFilter,
) ([]service.AppCallLog, *pagination.PaginationResult, error) {
	predicates := make([]predicate.AppCallLog, 0, 6)
	if filter.UserID != "" {
		predicates = append(predicates, appcalllog.UserIDEQ(filter.UserID))
	}
	if filter.Room != "" {
		predicates = append(predicates, appcalllog.RoomEQ(filter.Room))
	}
	if filter.Action != "" {
		predicates = append(predicates, appcalllog.ActionEQ(filter.Action))
	}
	if filter.Date != nil {
		end := filter.Date.AddDate(0, 0, 1)
		predicates = append(
			predicates,
			appcalllog.CreatedAtGTE(*filter.Date),
			appcalllog.CreatedAtLT(end),
		)
	}

	query := r.client.AppCallLog.Query().Where(predicates...)
	total, err := query.Count(ctx)
	if err != nil {
		return nil, nil, err
	}

	limit := params.Limit()
	page := params.Page
	if page < 1 {
		page = 1
	}
	rows, err := query.
		Order(dbent.Desc(appcalllog.FieldCreatedAt, appcalllog.FieldID)).
		Limit(limit).
		Offset((page - 1) * limit).
		All(ctx)
	if err != nil {
		return nil, nil, err
	}

	items := make([]service.AppCallLog, 0, len(rows))
	for _, row := range rows {
		items = append(items, service.AppCallLog{
			ID:        row.ID,
			UserID:    row.UserID,
			Room:      row.Room,
			Action:    row.Action,
			CreatedAt: row.CreatedAt,
		})
	}

	pages := int(float64(total) / float64(limit))
	if int64(total)%int64(limit) > 0 {
		pages++
	}
	if pages < 1 {
		pages = 1
	}
	return items, &pagination.PaginationResult{
		Total:    int64(total),
		Page:     page,
		PageSize: limit,
		Pages:    pages,
	}, nil
}
