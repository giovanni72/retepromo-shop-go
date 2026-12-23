package dashboard

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/support/checkout"
	"app/support/regional"
)

const maxSalesStatuses = 1000

type salesFilter struct {
	Period   string   `json:"period"`
	Metric   string   `json:"metric"`
	Filtered string   `json:"filtered"`
	Statuses []string `json:"-"`
}

type salesPeriod struct {
	Count  int
	Months bool
}

var salesPeriods = map[string]salesPeriod{
	"7d": {Count: 7}, "30d": {Count: 30}, "90d": {Count: 90}, "12m": {Count: 12, Months: true},
}

type salesHistory struct {
	Metric   string                 `json:"metric"`
	Period   string                 `json:"period"`
	TimeZone string                 `json:"time_zone"`
	Statuses []checkout.OrderStatus `json:"statuses"`
	Selected []int64                `json:"selected"`
	Dates    []string               `json:"dates"`
	Series   []salesSeries          `json:"series"`
}

type salesSeries struct {
	Currency string   `json:"currency"`
	Values   []string `json:"values"`
}

func loadSales(ctx context.Context, filters salesFilter, period salesPeriod) (salesHistory, error) {
	history := salesHistory{Metric: filters.Metric, Period: filters.Period, Series: []salesSeries{}}
	statuses, err := checkout.StatusChoices(ctx, false)
	if err != nil {
		return history, err
	}
	history.Statuses = statuses
	history.Selected, err = filters.selected(ctx, statuses)
	if err != nil {
		return history, err
	}
	settings, err := regional.Load(ctx)
	if err != nil {
		return history, err
	}
	history.TimeZone = settings.TimeZone
	location, err := time.LoadLocation(settings.TimeZone)
	if err != nil {
		return history, fmt.Errorf("load sales reporting time zone: %w", err)
	}
	now := date.Now(ctx).In(location)
	start, dates, sqlFormat := period.calendar(now)
	history.Dates = dates
	if len(history.Selected) == 0 {
		return history, nil
	}

	query := checkout.Orders.
		SelectRaw("to_char(timezone(?, created_at AT TIME ZONE 'UTC'), ?) AS bucket", settings.TimeZone, sqlFormat).
		WhereGe("created_at", start.UTC()).WhereLe("created_at", now.UTC()).
		GroupBy("bucket")
	if filters.Filtered != "" || len(filters.Statuses) != 0 {
		query = query.WhereIn("display_status_id", history.Selected)
	}
	if filters.Metric == "amount" {
		query = query.SelectRaw(checkout.OrderCurrency + " AS currency").
			SelectRaw("sum(gross_cents)::text AS value").GroupBy("currency")
	} else {
		query = query.SelectRaw("'' AS currency").SelectRaw("count(*)::text AS value")
	}
	buckets, err := query.Get[struct {
		Bucket   string `json:"bucket"`
		Currency string `json:"currency"`
		Value    string `json:"value"`
	}](ctx)
	if err != nil {
		return history, err
	}

	currencies := map[string]map[string]string{}
	for _, row := range buckets {
		if currencies[row.Currency] == nil {
			currencies[row.Currency] = map[string]string{}
		}
		currencies[row.Currency][row.Bucket] = row.Value
	}
	for _, currency := range slices.Sorted(maps.Keys(currencies)) {
		series := salesSeries{Currency: currency, Values: make([]string, len(dates))}
		for i, day := range dates {
			value := currencies[currency][day]
			if value == "" {
				value = "0"
			}
			series.Values[i] = value
		}
		history.Series = append(history.Series, series)
	}
	return history, nil
}

func (filter salesFilter) selected(ctx context.Context, statuses []checkout.OrderStatus) ([]int64, error) {
	ids := make([]int64, 0, len(statuses))
	for _, status := range statuses {
		ids = append(ids, status.ID)
	}
	if filter.Filtered == "" && len(filter.Statuses) == 0 {
		return ids, nil
	}
	if (filter.Filtered != "" && filter.Filtered != "1") || len(filter.Statuses) > maxSalesStatuses {
		return nil, web.Errorf(400, "%s", lang.Get(ctx, "Invalid status selection."))
	}
	selected := make([]int64, 0, len(filter.Statuses))
	for _, value := range filter.Statuses {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || !slices.Contains(ids, id) {
			return nil, web.Errorf(400, "%s", lang.Get(ctx, "Invalid order status."))
		}
		selected = append(selected, id)
	}
	slices.Sort(selected)
	return slices.Compact(selected), nil
}

func (p salesPeriod) calendar(now time.Time) (time.Time, []string, string) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	stepDays, stepMonths := 1, 0
	goFormat, sqlFormat := time.DateOnly, "YYYY-MM-DD"
	if p.Months {
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		stepDays, stepMonths = 0, 1
		goFormat, sqlFormat = "2006-01", "YYYY-MM"
	}
	start = start.AddDate(0, -(p.Count-1)*stepMonths, -(p.Count-1)*stepDays)
	dates := make([]string, p.Count)
	for i := range dates {
		dates[i] = start.AddDate(0, i*stepMonths, i*stepDays).Format(goFormat)
	}
	return start, dates, sqlFormat
}
