package repo

import (
	"os"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Section 3 of migrations/010 backfills the quota bucket of historical runs.
// The application resolves the same rows in run_admission.go (rowBucketKey ->
// runAdmissionBucketKey), so the SQL must land exactly where the binary would:
// an unbound project auto-assignment run belongs to its project's elastic
// queue, everything else to the platform bucket (or its personal machine).
// This test runs the statement read from the migration file itself so SQL and
// Go cannot drift. It needs AGENTFLOW_TEST_MYSQL_DSN (like the other MySQL
// tests) and only touches rows it inserted.
func TestMigration010BackfillMatchesAdmissionBuckets(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MySQL required")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	t.Cleanup(func() {
		db.Exec("DELETE FROM runs WHERE id LIKE 'mig010-%'")
	})
	migration, err := os.ReadFile("../../migrations/010_project_run_admission.sql")
	if err != nil {
		t.Fatal(err)
	}
	backfill := section3(string(migration))
	if backfill == "" {
		t.Fatal("section 3 of 010 not found")
	}

	cases := []struct {
		id      string
		name    string
		context string
		exempt  bool
		want    string
	}{
		{"mig010-unbound", "unbound project-auto", `{"projectId":"mig010-p","executionPool":"project-auto"}`, false, "project-auto:mig010-p"},
		{"mig010-assigned", "assigned project-auto", `{"projectId":"mig010-p","executionPool":"project-auto","executionMode":"cloud"}`, false, "platform"},
		{"mig010-cloud", "cloud", `{"projectId":"mig010-p","executionMode":"cloud"}`, false, "platform"},
		{"mig010-personal", "personal machine", `{"projectId":"mig010-p","executionRunnerId":"mig010-r","executionMode":"runner"}`, true, "runner:mig010-r"},
	}
	for _, c := range cases {
		// The application rule, independent of the SQL under test.
		run := runFromRow(runRow{ID: c.id, ExecutionContext: []byte(c.context)})
		run.ConcurrencyExempt = c.exempt
		if got := runAdmissionBucketKey(run); got != c.want {
			t.Fatalf("%s: application bucket %q, want %q", c.name, got, c.want)
		}
		// Legacy state of the row: written by the previous binary, bucket NULL.
		for _, stmt := range []string{
			`INSERT INTO projects (id, project_key, name, owner_user_id) VALUES ('mig010-p','MIG','mig',900001) ON DUPLICATE KEY UPDATE id=id`,
			`INSERT INTO runners (id, name, owner_user_id, status) VALUES ('mig010-r','mig010-r',900001,'offline') ON DUPLICATE KEY UPDATE owner_user_id=VALUES(owner_user_id)`,
			`INSERT INTO runs (id, kind, status, execution_context) VALUES (?, 'sop', 'queued', ?) ON DUPLICATE KEY UPDATE quota_bucket=NULL, quota_project_id=NULL, quota_exempt=NULL, quota_parent_run_id=NULL`,
		} {
			args := []any{}
			if strings.Contains(stmt, "?") {
				args = []any{c.id, c.context}
			}
			if err := db.Exec(stmt, args...).Error; err != nil {
				t.Fatal(err)
			}
		}
		for _, stmt := range strings.Split(backfill, ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if err := db.Exec(stmt).Error; err != nil {
				t.Fatalf("%s: backfill statement: %v", c.name, err)
			}
		}
		var row runRow
		if err := db.Select("quota_bucket").Where("id = ?", c.id).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		got := "<null>"
		if row.QuotaBucket != nil {
			got = canonicalAdmissionBucketKey(*row.QuotaBucket)
		}
		if got != c.want {
			t.Fatalf("%s: SQL backfill bucket %q, want %q", c.name, got, c.want)
		}
	}
}

// section3 returns the data-backfill statements of 010, comments stripped.
func section3(sql string) string {
	start := strings.Index(sql, "-- 3.")
	end := strings.Index(sql, "-- 4.")
	if start < 0 || end < start {
		return ""
	}
	var b strings.Builder
	for _, line := range strings.Split(sql[start:end], "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}
