package syncer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PataroLucas/api-vagas/schemas"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type stubSource struct {
	jobs []schemas.Opening
	err  error
}

type orderedSource struct {
	calls        atomic.Int32
	firstStarted chan struct{}
	releaseFirst chan struct{}
}

func (s *orderedSource) Fetch(context.Context, string, string) ([]schemas.Opening, error) {
	if s.calls.Add(1) == 1 {
		close(s.firstStarted)
		<-s.releaseFirst
		return []schemas.Opening{job("demo", "A", "Older")}, nil
	}
	return []schemas.Opening{job("demo", "A", "Newer")}, nil
}

func (s *stubSource) Fetch(context.Context, string, string) ([]schemas.Opening, error) {
	return s.jobs, s.err
}

func TestSyncIsIdempotentUpdatesAndClosesOnlyCompleteBoardSnapshots(t *testing.T) {
	verifySnapshot(t, testDB(t))
}

func verifySnapshot(t *testing.T, db *gorm.DB) {
	t.Helper()
	manual := schemas.Opening{Role: "Manual", Company: "Local", Source: "manual", Active: true}
	otherBoard := job("other", "1", "Outside")
	if err := db.Create(&manual).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&otherBoard).Error; err != nil {
		t.Fatal(err)
	}

	source := &stubSource{jobs: []schemas.Opening{job("demo", "A", "Alpha"), job("demo", "B", "Beta")}}
	syncer := newSynchronizer(db, source, func() time.Time { return time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) })
	first, err := syncer.Sync(context.Background(), "demo", "Demo")
	if err != nil || first.Created != 2 {
		t.Fatalf("first sync = %+v, error = %v", first, err)
	}
	var alpha schemas.Opening
	if err := db.Where("source = ? AND board = ? AND external_id = ?", "greenhouse", "demo", "A").First(&alpha).Error; err != nil {
		t.Fatal(err)
	}
	alphaID, betaID := alpha.ID, uint(0)
	if err := db.Model(&schemas.Opening{}).Select("id").Where("source = ? AND board = ? AND external_id = ?", "greenhouse", "demo", "B").Scan(&betaID).Error; err != nil {
		t.Fatal(err)
	}

	second, err := syncer.Sync(context.Background(), "demo", "Demo")
	if err != nil || second.Unchanged != 2 {
		t.Fatalf("repeat sync = %+v, error = %v", second, err)
	}
	source.jobs = []schemas.Opening{job("demo", "A", "Alpha Updated"), job("demo", "B", "Beta")}
	changed, err := syncer.Sync(context.Background(), "demo", "Demo")
	if err != nil || changed.Updated != 1 {
		t.Fatalf("update sync = %+v, error = %v", changed, err)
	}
	source.err = errors.New("partial HTTP response")
	if _, err := syncer.Sync(context.Background(), "demo", "Demo"); err == nil {
		t.Fatal("failed source response was accepted")
	}
	var betaAfterFailure schemas.Opening
	if err := db.Where("source = ? AND board = ? AND external_id = ?", "greenhouse", "demo", "B").First(&betaAfterFailure).Error; err != nil || !betaAfterFailure.Active {
		t.Fatalf("failed response closed an opening: %+v error=%v", betaAfterFailure, err)
	}
	source.err = nil
	source.jobs = []schemas.Opening{job("demo", "A", "Alpha Updated")}
	closed, err := syncer.Sync(context.Background(), "demo", "Demo")
	if err != nil || closed.Closed != 1 {
		t.Fatalf("complete removal sync = %+v, error = %v", closed, err)
	}
	var beta schemas.Opening
	if err := db.Where("source = ? AND board = ? AND external_id = ?", "greenhouse", "demo", "B").First(&beta).Error; err != nil {
		t.Fatal(err)
	}
	if beta.Active || beta.ClosedAt == nil || beta.ID != betaID {
		t.Fatalf("removed job state = %+v", beta)
	}
	source.jobs = []schemas.Opening{job("demo", "A", "Alpha Updated"), job("demo", "B", "Beta")}
	reopened, err := syncer.Sync(context.Background(), "demo", "Demo")
	if err != nil || reopened.Reactivated != 1 {
		t.Fatalf("reappearance sync = %+v, error = %v", reopened, err)
	}
	if err := db.First(&alpha, alphaID).Error; err != nil || alpha.Role != "Alpha Updated" || alpha.FirstSeenAt == nil {
		t.Fatalf("updated row ID/content = %+v, error = %v", alpha, err)
	}
	var reopenedBeta schemas.Opening
	if err := db.First(&reopenedBeta, betaID).Error; err != nil || !reopenedBeta.Active || reopenedBeta.ClosedAt != nil {
		t.Fatalf("reopened row ID/state = %+v, error = %v", reopenedBeta, err)
	}
	var manualAfter, otherAfter schemas.Opening
	if err := db.First(&manualAfter, manual.ID).Error; err != nil || manualAfter.Source != "manual" {
		t.Fatalf("manual opening changed: %+v error=%v", manualAfter, err)
	}
	if err := db.First(&otherAfter, otherBoard.ID).Error; err != nil || !otherAfter.Active {
		t.Fatalf("other board changed: %+v error=%v", otherAfter, err)
	}
}

func TestSyncDatabaseFailureRollsBackEntireSnapshot(t *testing.T) {
	db := testDB(t)
	before := job("demo", "A", "Before")
	if err := db.Create(&before).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TRIGGER reject_bad_job BEFORE INSERT ON openings WHEN NEW.external_id = 'bad' BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	source := &stubSource{jobs: []schemas.Opening{job("demo", "A", "Changed"), job("demo", "bad", "Bad")}}
	if _, err := newSynchronizer(db, source, time.Now).Sync(context.Background(), "demo", "Demo"); err == nil {
		t.Fatal("snapshot with a database error was accepted")
	}
	var existing schemas.Opening
	if err := db.Where("source = ? AND board = ? AND external_id = ?", "greenhouse", "demo", "A").First(&existing).Error; err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&schemas.Opening{}).Where("source = ? AND board = ?", "greenhouse", "demo").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if existing.Role != "Before" || count != 1 {
		t.Fatalf("partial snapshot persisted: row=%+v count=%d", existing, count)
	}
}

func TestNewerSyncGenerationDiscardsOlderSnapshot(t *testing.T) {
	db := testDB(t)
	source := &orderedSource{firstStarted: make(chan struct{}), releaseFirst: make(chan struct{})}
	syncer := newSynchronizer(db, source, time.Now)
	olderResult := make(chan error, 1)
	go func() {
		_, err := syncer.Sync(context.Background(), "demo", "Demo")
		olderResult <- err
	}()
	<-source.firstStarted
	if _, err := syncer.Sync(context.Background(), "demo", "Demo"); err != nil {
		t.Fatalf("newer sync failed: %v", err)
	}
	close(source.releaseFirst)
	if err := <-olderResult; err == nil {
		t.Fatal("older completed snapshot was not discarded")
	}
	var persisted schemas.Opening
	if err := db.Where("source = ? AND board = ? AND external_id = ?", "greenhouse", "demo", "A").First(&persisted).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.Role != "Newer" {
		t.Fatalf("persisted stale snapshot: role = %q", persisted.Role)
	}
}

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:sync?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := db.AutoMigrate(&schemas.Opening{}, &schemas.BoardSyncState{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func job(board, externalID, role string) schemas.Opening {
	company := "Demo"
	remote := true
	return schemas.Opening{Role: role, Company: company, Remote: &remote,
		Link: "https://jobs.example/" + externalID, Source: "greenhouse", Board: &board,
		ExternalID: &externalID, Active: true}
}

func TestPostgresSnapshot(t *testing.T) {
	port := os.Getenv("VAGAS_TEST_PG_PORT")
	if port == "" {
		t.Skip("set VAGAS_TEST_PG_PORT for a disposable local PostgreSQL")
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		t.Fatal("invalid VAGAS_TEST_PG_PORT")
	}
	db, err := gorm.Open(postgres.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=app dbname=vagas_test sslmode=disable", number)), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	// An isolated schema and transaction keep the test independent of existing tables.
	schema := fmt.Sprintf("vl_test_%d", time.Now().UnixNano())
	if err := tx.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec("SET LOCAL search_path TO " + schema).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.AutoMigrate(&schemas.Opening{}, &schemas.BoardSyncState{}); err != nil {
		t.Fatal(err)
	}
	verifySnapshot(t, tx)
}
