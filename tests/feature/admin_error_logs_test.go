package feature_test

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

const errorLogsPath = "/admin/error-logs"

func TestAdminErrorJournalIsPrivateRedactedAndPaginatesWhileWriting(t *testing.T) {
	root := filepath.Join(t.TempDir(), "journal")
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{
		"ERROR_JOURNAL_ROOT": root, "ERROR_JOURNAL_ENABLED": "true", "ERROR_JOURNAL_MAX_FILES": "2",
	}))
	client.Get(errorLogsPath).AssertRedirect("/admin/login")
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	admin.Get(errorLogsPath).AssertInertia("Admin/ErrorLogs").AssertProp("journal.entries", []any{})
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Operazioni", "permissions": []string{"operations.read"}}).AssertRedirect(roles)
	roleID := catalogID(t, client, "admin_roles", "name", "Operazioni")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	reader := client.NewBrowser().ActingAs(&operator)
	reader.Get(operationLogPath).AssertOK()
	reader.Get(errorLogsPath).AssertForbidden()
	admin.Get(errorLogsPath + "?date=2026-02-31").AssertStatus(400)
	admin.Get(errorLogsPath + "?date=../../etc").AssertStatus(400)
	admin.Get(errorLogsPath + "?before=1").AssertStatus(400)

	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	oldDays := []string{"2024-01-01", "2024-01-02", "2024-01-03"}
	for _, day := range oldDays {
		if err := os.WriteFile(filepath.Join(root, "errors."+day+".jsonl"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	journal := services.From(client.Context()).ErrorJournal
	writer := journal.Start()
	logger := slog.New(writer.Handler())
	logger.Warn("Un avviso non previsto nel registro")
	for i := range 205 {
		logger.Error(fmt.Sprintf("Evento %03d <b>test</b>", i),
			"payload", "private-order-body",
			"path", "/admin/reset-password/do-not-record-token?email=private@example.test",
			"location", "handlers/test.go:42",
			"type", `fixture {"password":"private-nested-secret"}`,
		)
	}
	writer.Close()
	day := time.Now().UTC().Format("2006-01-02")
	if _, err := os.Stat(filepath.Join(root, "errors."+oldDays[0]+".jsonl")); !os.IsNotExist(err) {
		t.Fatalf("expired daily file is still present: %v", err)
	}
	path := filepath.Join(root, "errors."+day+".jsonl")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("journal file lacks private permissions: %v", err)
	}
	first := admin.Get(errorLogsPath).AssertHeader("Cache-Control", "no-store").
		AssertProp("journal.dates", []string{day, oldDays[2]}).AssertProp("journal.entries.0.msg", "Evento 204 <b>test</b>").
		AssertProp("journal.entries.99.msg", "Evento 105 <b>test</b>").AssertPropMissing("journal.entries.100")
	details := first.Prop[string]("journal.entries.0.details")
	for _, secret := range []string{"private-order-body", "do-not-record-token", "private@example.test", "private-nested-secret"} {
		if strings.Contains(details, secret) {
			t.Fatalf("the error journal includes %q", secret)
		}
	}
	if !strings.Contains(details, "handlers/test.go:42") || !strings.Contains(details, "[redacted]") {
		t.Fatal("the diagnostic context or redaction marker is missing")
	}
	before := first.Prop[int64]("journal.before")
	writer = journal.Start()
	slog.New(writer.Handler()).Error("Encore", "type", "fixture")
	writer.Close()
	second := admin.Get(fmt.Sprintf("%s?date=%s&before=%d", errorLogsPath, day, before)).
		AssertProp("journal.entries.0.msg", "Evento 104 <b>test</b>").AssertProp("journal.entries.99.msg", "Evento 005 <b>test</b>")
	before = second.Prop[int64]("journal.before")
	admin.Get(fmt.Sprintf("%s?date=%s&before=%d", errorLogsPath, day, before)).
		AssertProp("journal.entries.0.msg", "Evento 004 <b>test</b>").AssertProp("journal.before", nil)
	if err := os.Symlink(path, filepath.Join(root, "errors.2024-01-01.jsonl")); err != nil {
		t.Fatal(err)
	}
	admin.Get(errorLogsPath + "?date=2024-01-01").AssertNotFound()
}

func TestAdminErrorJournalSkipsLargeAndPartialRecords(t *testing.T) {
	root := filepath.Join(t.TempDir(), "journal")
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{
		"ERROR_JOURNAL_ROOT": root, "ERROR_JOURNAL_ENABLED": "true",
	}))
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	const older = `{"time":"2026-03-01T04:02:01Z","level":"ERROR","msg":"Older"}`
	const newer = `{"time":"2026-03-01T05:03:02Z","level":"ERROR","msg":"Newer"}`
	data := older + "\n" + strings.Repeat("x", 300<<10) + "\n" + newer + "\n" + `{"msg":"unfin`
	if err := os.WriteFile(filepath.Join(root, "errors.2026-03-01.jsonl"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	base := errorLogsPath + "?date=2026-03-01"
	first := admin.Get(base).AssertProp("journal.entries.0.msg", "Newer").AssertPropMissing("journal.entries.1")
	before := first.Prop[int64]("journal.before")
	second := admin.Get(fmt.Sprintf("%s&before=%d", base, before)).
		AssertProp("journal.entries", []any{}).AssertProp("journal.skipped", true)
	olderOffset := second.Prop[int64]("journal.before")
	if olderOffset <= 0 || olderOffset >= before {
		t.Fatal("the oversized row stopped pagination from advancing")
	}
	admin.Get(fmt.Sprintf("%s&before=%d", base, olderOffset)).
		AssertProp("journal.entries.0.msg", "Older").AssertProp("journal.before", nil)
}
