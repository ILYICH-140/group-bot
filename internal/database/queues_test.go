package database

import (
	"database/sql"
	"fmt"
	"testing"
)

func TestSettings(t *testing.T) {
	db := setupTestDB(t)

	if v, err := GetSetting(db, "missing"); err != nil || v != "" {
		t.Fatalf("GetSetting missing: v=%q err=%v", v, err)
	}
	if err := SetSetting(db, "k", "v1"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if v, err := GetSetting(db, "k"); err != nil || v != "v1" {
		t.Fatalf("GetSetting: v=%q err=%v", v, err)
	}
	if err := SetSetting(db, "k", "v2"); err != nil {
		t.Fatalf("SetSetting overwrite: %v", err)
	}
	if v, _ := GetSetting(db, "k"); v != "v2" {
		t.Fatalf("GetSetting overwrite: v=%q", v)
	}
}

func TestCheckStudentPresenceByStatus(t *testing.T) {
	tests := []struct {
		name      string
		isTrusted bool
		status    sql.NullString
		pairs     sql.NullString
		pairNum   int
		want      bool
	}{
		{"trusted no attendance", true, sql.NullString{}, sql.NullString{}, 1, true},
		{"regular no attendance", false, sql.NullString{}, sql.NullString{}, 1, false},
		{"present", false, sql.NullString{String: "present", Valid: true}, sql.NullString{}, 1, true},
		{"absent", true, sql.NullString{String: "absent", Valid: true}, sql.NullString{}, 1, false},
		{"ill", true, sql.NullString{String: "ill", Valid: true}, sql.NullString{}, 1, false},
		{"partial contains", false, sql.NullString{String: "partial", Valid: true}, sql.NullString{String: "1,3", Valid: true}, 3, true},
		{"partial not contains", false, sql.NullString{String: "partial", Valid: true}, sql.NullString{String: "1,3", Valid: true}, 2, false},
		{"partial with spaces", false, sql.NullString{String: "partial", Valid: true}, sql.NullString{String: "1, 3", Valid: true}, 3, true},
		{"partial empty pairs", false, sql.NullString{String: "partial", Valid: true}, sql.NullString{}, 1, false},
		{"unknown status trusted fallback", true, sql.NullString{String: "weird", Valid: true}, sql.NullString{}, 1, true},
		{"unknown status regular fallback", false, sql.NullString{String: "weird", Valid: true}, sql.NullString{}, 1, false},
	}
	for _, tc := range tests {
		got := checkStudentPresenceByStatus(tc.isTrusted, tc.status, tc.pairs, tc.pairNum)
		if got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestQueuesCRUDAndParticipants(t *testing.T) {
	db := setupTestDB(t)

	s1 := insertTestStudent(t, db, 1001, "Иванов")
	s2 := insertTestStudent(t, db, 1002, "Петров")
	s3 := insertTestStudent(t, db, 1003, "Сидоров")

	if err := ToggleTrusted(db, s1); err != nil {
		t.Fatal(err)
	}
	if err := ToggleIll(db, s2); err != nil {
		t.Fatal(err)
	}

	qID, err := CreateQueue(db, "АиСД", "2026-12-16", 2, 0, 0, "")
	if err != nil {
		t.Fatalf("CreateQueue: %v", err)
	}
	q, err := GetQueueByID(db, qID)
	if err != nil || q == nil {
		t.Fatalf("GetQueueByID: %v", err)
	}
	if !q.IsOpen || q.OpenAt != "" {
		t.Fatalf("immediate queue must be open: %+v", q)
	}

	for _, sid := range []int64{s1, s2, s3} {
		if err := JoinQueue(db, qID, sid); err != nil {
			t.Fatalf("JoinQueue %d: %v", sid, err)
		}
	}

	parts, err := GetQueueParticipants(db, q)
	if err != nil {
		t.Fatalf("GetQueueParticipants: %v", err)
	}
	if len(parts) != 3 {
		t.Fatalf("participants=%d", len(parts))
	}
	// s1 trusted без отметки -> present; s2 ill -> absent; s3 обычный без отметки -> absent
	if !parts[0].IsPresent || parts[1].IsPresent || parts[2].IsPresent {
		t.Fatalf("presence flags wrong: %+v", parts)
	}

	// s3 частично на 2 паре -> present
	if err := SetAttendance(db, s3, "2026-12-16", "partial", "2", "self"); err != nil {
		t.Fatal(err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if !parts[2].IsPresent {
		t.Fatal("s3 must be present on pair 2")
	}

	// absent перекрывает partial
	if err := SetAttendance(db, s3, "2026-12-16", "absent", "", "self"); err != nil {
		t.Fatal(err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if parts[2].IsPresent {
		t.Fatal("s3 must be absent")
	}

	// present
	if err := SetAttendance(db, s3, "2026-12-16", "present", "all", "self"); err != nil {
		t.Fatal(err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if !parts[2].IsPresent {
		t.Fatal("s3 must be present")
	}

	// absent перекрывает trusted
	if err := SetAttendance(db, s1, "2026-12-16", "absent", "", "admin"); err != nil {
		t.Fatal(err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if parts[0].IsPresent {
		t.Fatal("trusted with absent must be absent")
	}

	active, err := GetStudentActiveQueues(db, s1)
	if err != nil {
		t.Fatalf("GetStudentActiveQueues: %v", err)
	}
	if len(active) != 1 || active[0].Position != 1 || active[0].TotalCount != 3 {
		t.Fatalf("active queues=%+v", active)
	}

	// запланированная очередь
	q2ID, err := CreateQueue(db, "Закрытая", "2026-12-17", 1, 0, 0, "2026-12-16 20:00")
	if err != nil {
		t.Fatal(err)
	}
	q2, _ := GetQueueByID(db, q2ID)
	if q2.IsOpen || q2.OpenAt != "2026-12-16 20:00" {
		t.Fatalf("scheduled queue=%+v", q2)
	}
	if err := JoinQueue(db, q2ID, s1); err != nil {
		t.Fatal(err)
	}
	active, _ = GetStudentActiveQueues(db, s1)
	if len(active) != 1 {
		t.Fatalf("closed queue must not be in active: %+v", active)
	}

	openByDate, _ := GetOpenQueuesByDate(db, "2026-12-16")
	if len(openByDate) != 1 || openByDate[0].ID != qID {
		t.Fatalf("openByDate=%+v", openByDate)
	}
	openByDate, _ = GetOpenQueuesByDate(db, "2026-12-17")
	if len(openByDate) != 0 {
		t.Fatalf("openByDate closed should be empty: %+v", openByDate)
	}

	ready, _ := GetQueuesReadyToOpen(db, "2026-12-16 19:59")
	if len(ready) != 0 {
		t.Fatalf("ready before time=%+v", ready)
	}
	ready, _ = GetQueuesReadyToOpen(db, "2026-12-16 20:00")
	if len(ready) != 1 || ready[0].ID != q2ID {
		t.Fatalf("ready at time=%+v", ready)
	}
	if err := MarkQueueOpened(db, q2ID); err != nil {
		t.Fatal(err)
	}
	q2, _ = GetQueueByID(db, q2ID)
	if !q2.IsOpen || q2.OpenAt != "" {
		t.Fatalf("after MarkQueueOpened: %+v", q2)
	}
	if err := ToggleQueueOpen(db, q2ID); err != nil {
		t.Fatal(err)
	}
	q2, _ = GetQueueByID(db, q2ID)
	if q2.IsOpen || q2.OpenAt != "" {
		t.Fatalf("after ToggleQueueOpen: %+v", q2)
	}
	if err := ToggleQueueOpen(db, q2ID); err != nil {
		t.Fatal(err)
	}
	q2, _ = GetQueueByID(db, q2ID)
	if !q2.IsOpen {
		t.Fatal("after second ToggleQueueOpen must be open")
	}

	if err := UpdateQueueMessageID(db, qID, 777); err != nil {
		t.Fatal(err)
	}
	q, _ = GetQueueByID(db, qID)
	if q.MessageID != 777 {
		t.Fatalf("message id=%d", q.MessageID)
	}

	// recent queues: лимит 10 и порядок по id desc
	for i := 0; i < 11; i++ {
		if _, err := CreateQueue(db, fmt.Sprintf("Q%d", i), "2026-12-18", 1, 0, 0, ""); err != nil {
			t.Fatal(err)
		}
	}
	recent, err := GetRecentQueues(db)
	if err != nil {
		t.Fatalf("GetRecentQueues: %v", err)
	}
	if len(recent) != 10 {
		t.Fatalf("recent len=%d", len(recent))
	}
	if recent[0].Title != "Q10" {
		t.Fatalf("recent[0]=%q", recent[0].Title)
	}

	// удаление очереди не должно оставлять queue_entries-сирот
	if err := DeleteQueue(db, qID); err != nil {
		t.Fatalf("DeleteQueue: %v", err)
	}
	if q, _ := GetQueueByID(db, qID); q != nil {
		t.Fatal("queue not deleted")
	}
	var orphans int
	if err := db.QueryRow(`SELECT COUNT(*) FROM queue_entries WHERE queue_id = ?`, qID).Scan(&orphans); err != nil {
		t.Fatal(err)
	}
	if orphans != 0 {
		t.Fatalf("orphan queue_entries=%d", orphans)
	}
}

func TestQueueMutations(t *testing.T) {
	db := setupTestDB(t)
	s1 := insertTestStudent(t, db, 1001, "Иванов")
	s2 := insertTestStudent(t, db, 1002, "Петров")

	qID, err := CreateQueue(db, "Q", "2026-12-16", 1, 0, 0, "")
	if err != nil {
		t.Fatal(err)
	}

	if err := JoinQueue(db, qID, s1); err != nil {
		t.Fatalf("join s1: %v", err)
	}
	if err := JoinQueue(db, qID, s1); err == nil {
		t.Fatal("duplicate join must fail")
	}
	if err := JoinQueue(db, qID, s2); err != nil {
		t.Fatalf("join s2: %v", err)
	}

	q, _ := GetQueueByID(db, qID)
	parts, _ := GetQueueParticipants(db, q)
	if len(parts) != 2 || parts[0].StudentID != s1 || parts[1].StudentID != s2 {
		t.Fatalf("initial order wrong: %+v", parts)
	}

	if err := SkipOnePosition(db, qID, s1); err != nil {
		t.Fatalf("skip s1: %v", err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if parts[0].StudentID != s2 || parts[1].StudentID != s1 {
		t.Fatalf("after skip order wrong: %+v", parts)
	}
	if err := SkipOnePosition(db, qID, s1); err == nil {
		t.Fatal("skip last must fail")
	}

	if err := LeaveQueue(db, qID, s2); err != nil {
		t.Fatalf("leave s2: %v", err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if len(parts) != 1 || parts[0].StudentID != s1 || parts[0].Position != 1 {
		t.Fatalf("after leave wrong: %+v", parts)
	}
	if err := LeaveQueue(db, qID, s2); err == nil {
		t.Fatal("leave non-member must fail")
	}

	if err := JoinQueue(db, qID, s2); err != nil {
		t.Fatalf("rejoin s2: %v", err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if len(parts) != 2 {
		t.Fatalf("rejoin parts=%d", len(parts))
	}
	var s1EntryID int64
	for _, p := range parts {
		if p.StudentID == s1 {
			s1EntryID = p.EntryID
		}
	}
	if err := RemoveEntryByID(db, qID, s1EntryID); err != nil {
		t.Fatalf("RemoveEntryByID: %v", err)
	}
	parts, _ = GetQueueParticipants(db, q)
	if len(parts) != 1 || parts[0].StudentID != s2 || parts[0].Position != 1 {
		t.Fatalf("after remove entry wrong: %+v", parts)
	}
	if err := RemoveEntryByID(db, qID, 999999); err == nil {
		t.Fatal("remove missing entry must fail")
	}
}
