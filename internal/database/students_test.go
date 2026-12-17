package database

import (
	"testing"
	"time"

	"group-bot/internal/config"
)

func TestSeedStudentsAndGetAll(t *testing.T) {
	db := setupTestDB(t)

	students := []config.SeedStudent{
		{Name: "Яблоков", ID: 3},
		{Name: "Абрикосов", ID: 1},
		{Name: "Бананов", ID: 2},
	}

	if err := SeedStudents(db, students, 1, 2); err != nil {
		t.Fatalf("SeedStudents: %v", err)
	}
	if err := SeedStudents(db, students, 1, 2); err != nil {
		t.Fatalf("SeedStudents second: %v", err)
	}

	all, err := GetAllStudents(db)
	if err != nil {
		t.Fatalf("GetAllStudents: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len=%d", len(all))
	}
	if all[0].FullName != "Абрикосов" || all[1].FullName != "Бананов" || all[2].FullName != "Яблоков" {
		t.Fatalf("sort order wrong: %+v", all)
	}
	roles := map[int64]string{}
	for _, s := range all {
		roles[s.TelegramID] = s.Role
	}
	if roles[1] != "admin" || roles[2] != "admin" || roles[3] != "student" {
		t.Fatalf("roles=%v", roles)
	}

	st, err := GetStudentByTelegramID(db, 1)
	if err != nil || st == nil || st.FullName != "Абрикосов" || st.Role != "admin" {
		t.Fatalf("GetStudentByTelegramID: %+v %v", st, err)
	}
	if st, err := GetStudentByTelegramID(db, 999); err != nil || st != nil {
		t.Fatalf("missing student: %+v %v", st, err)
	}
}

func TestStudentMutations(t *testing.T) {
	db := setupTestDB(t)
	id1 := insertTestStudent(t, db, 1001, "Иванов")

	if err := CreateStudent(db, 1002, "Петров", "student"); err != nil {
		t.Fatal(err)
	}
	if err := CreateStudent(db, 1002, "Петров 2", "student"); err != nil {
		t.Fatal(err)
	}
	st2, _ := GetStudentByTelegramID(db, 1002)
	if st2 == nil || st2.FullName != "Петров" {
		t.Fatalf("duplicate CreateStudent changed name: %+v", st2)
	}
	all, _ := GetAllStudents(db)
	if len(all) != 2 {
		t.Fatalf("students=%d", len(all))
	}

	// is_ill
	if st, _ := GetStudentByTelegramID(db, 1001); st.IsIll {
		t.Fatal("must not be ill initially")
	}
	if err := ToggleIll(db, id1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); !st.IsIll {
		t.Fatal("must be ill")
	}
	if err := ToggleIll(db, id1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.IsIll {
		t.Fatal("must not be ill after toggle")
	}

	// remind_enabled default true
	if st, _ := GetStudentByTelegramID(db, 1001); !st.RemindEnabled {
		t.Fatal("remind must be enabled by default")
	}
	if err := ToggleRemind(db, id1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.RemindEnabled {
		t.Fatal("remind must be disabled")
	}
	if err := ToggleRemind(db, id1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); !st.RemindEnabled {
		t.Fatal("remind must be enabled")
	}

	// subject answers
	if err := AddSubjectAnswer(db, id1, "physics", 1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.PhysicsAnswers != 1 {
		t.Fatalf("physics=%d", st.PhysicsAnswers)
	}
	if err := AddSubjectAnswer(db, id1, "physics", -1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.PhysicsAnswers != 0 {
		t.Fatalf("physics after -1=%d", st.PhysicsAnswers)
	}
	if err := AddSubjectAnswer(db, id1, "physics", -1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.PhysicsAnswers != 0 {
		t.Fatalf("physics must clamp at 0: %d", st.PhysicsAnswers)
	}
	if err := AddSubjectAnswer(db, id1, "history", 2); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.HistoryAnswers != 2 {
		t.Fatalf("history=%d", st.HistoryAnswers)
	}
	if err := ResetSubjectAnswers(db, "physics"); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.PhysicsAnswers != 0 || st.HistoryAnswers != 2 {
		t.Fatalf("reset physics must keep history: %+v", st)
	}
	if err := ResetSubjectAnswers(db, "history"); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.HistoryAnswers != 0 {
		t.Fatalf("history after reset=%d", st.HistoryAnswers)
	}

	// trusted toggle resets strikes
	if st, _ := GetStudentByTelegramID(db, 1001); st.IsTrusted {
		t.Fatal("must not be trusted")
	}
	if err := ToggleTrusted(db, id1); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); !st.IsTrusted {
		t.Fatal("must be trusted")
	}
	if _, err := db.Exec(`UPDATE students SET strikes=2, last_violation_at='x' WHERE id=?`, id1); err != nil {
		t.Fatal(err)
	}
	if err := ToggleTrusted(db, id1); err != nil {
		t.Fatal(err)
	}
	st, _ := GetStudentByTelegramID(db, 1001)
	if st.IsTrusted || st.Strikes != 0 || st.LastViolationAt != "" {
		t.Fatalf("trusted toggle must reset strikes: %+v", st)
	}

	// last morning msg
	if err := UpdateLastMorningMsg(db, id1, 123); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetStudentByTelegramID(db, 1001); st.LastMorningMsg != 123 {
		t.Fatalf("last morning msg=%d", st.LastMorningMsg)
	}
}

func TestAddRemoveStrikeAndReset(t *testing.T) {
	db := setupTestDB(t)
	id := insertTestStudent(t, db, 1001, "Иванов")

	// обычному студенту страйк не выписывается
	if strikes, revoked, err := AddStrike(db, id); err != nil || strikes != 0 || revoked {
		t.Fatalf("non-trusted AddStrike: strikes=%d revoked=%v err=%v", strikes, revoked, err)
	}

	if _, err := db.Exec(`UPDATE students SET is_trusted=1, strikes=0 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}

	// первый страйк — сразу 1, без предупреждения
	strikes, revoked, err := AddStrike(db, id)
	if err != nil || strikes != 1 || revoked {
		t.Fatalf("first strike: strikes=%d revoked=%v err=%v", strikes, revoked, err)
	}
	st, _ := GetStudentByTelegramID(db, 1001)
	if !st.IsTrusted || st.Strikes != 1 || st.LastViolationAt == "" {
		t.Fatalf("after first strike: %+v", st)
	}

	strikes, revoked, err = AddStrike(db, id)
	if err != nil || strikes != 2 || revoked {
		t.Fatalf("second strike: strikes=%d revoked=%v err=%v", strikes, revoked, err)
	}

	strikes, revoked, err = AddStrike(db, id)
	if err != nil || strikes != 3 || !revoked {
		t.Fatalf("third strike: strikes=%d revoked=%v err=%v", strikes, revoked, err)
	}
	st, _ = GetStudentByTelegramID(db, 1001)
	if st.IsTrusted || st.Strikes != 0 || st.LastViolationAt != "" {
		t.Fatalf("after revoke: %+v", st)
	}

	// снятие страйков
	if _, err := db.Exec(`UPDATE students SET is_trusted=1, strikes=2 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if strikes, err := RemoveStrike(db, id); err != nil || strikes != 1 {
		t.Fatalf("RemoveStrike 2->1: strikes=%d err=%v", strikes, err)
	}
	if strikes, err := RemoveStrike(db, id); err != nil || strikes != 0 {
		t.Fatalf("RemoveStrike 1->0: strikes=%d err=%v", strikes, err)
	}
	st, _ = GetStudentByTelegramID(db, 1001)
	if st.Strikes != 0 || st.LastViolationAt != "" {
		t.Fatalf("after remove: %+v", st)
	}
	if strikes, err := RemoveStrike(db, id); err != nil || strikes != 0 {
		t.Fatalf("RemoveStrike at 0: strikes=%d err=%v", strikes, err)
	}

	// ResetExpiredStrikes
	idOld := insertTestStudent(t, db, 1002, "Старый")
	idRecent := insertTestStudent(t, db, 1003, "Новый")
	oldDate := time.Now().UTC().AddDate(0, 0, -15).Format(time.RFC3339)
	recentDate := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`UPDATE students SET strikes=2, last_violation_at=? WHERE id=?`, oldDate, idOld); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE students SET strikes=2, last_violation_at=? WHERE id=?`, recentDate, idRecent); err != nil {
		t.Fatal(err)
	}
	if err := ResetExpiredStrikes(db); err != nil {
		t.Fatalf("ResetExpiredStrikes: %v", err)
	}
	oldSt, _ := GetStudentByTelegramID(db, 1002)
	if oldSt.Strikes != 0 || oldSt.LastViolationAt != "" {
		t.Fatalf("old strikes not reset: %+v", oldSt)
	}
	recentSt, _ := GetStudentByTelegramID(db, 1003)
	if recentSt.Strikes != 2 {
		t.Fatalf("recent strikes must remain: %+v", recentSt)
	}
}
