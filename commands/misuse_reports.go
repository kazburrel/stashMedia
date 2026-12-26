package commands

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/model"

	"app/models"
)

type MisuseReports struct{}

func (*MisuseReports) Name() string        { return "misuse:reports" }
func (*MisuseReports) Description() string { return "Review the latest 50 private misuse reports" }
func (*MisuseReports) Run(ctx context.Context, c *console.Console) error {
	reports, err := model.Query[models.MisuseReport]().Latest().Limit(50).Get(ctx)
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(reports))
	for _, report := range reports {
		rows = append(rows, []string{strconv.FormatInt(report.ID, 10), report.CreatedAt.Format(time.RFC3339), report.URL, report.RequestID, report.Email, report.Reason})
	}
	c.Table([]string{"ID", "Received", "Post", "Request", "Contact", "Reason"}, rows)
	return nil
}
