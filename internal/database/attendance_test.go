package database

import "testing"

func TestAttendanceCRUD(t *testing.T) {
	db := setupTestDB(t)
	s1 := insertTestStudent(t, db, 1001, "Иванов")
	s2 := insertTestStudent(t, db, 1002, "Петров")

	if a, err := GetAttendance(db, s1, "2026-12-16"); err != nil || a != nil {
		t.Fatalf("missing attendance: a=%+v err=%v", a, err)
	}

	if err := SetAttendance(db, s1, "2026-12-16", "present", "all", "self"); err != nil {
		t.Fatalf("SetAttendance: %v", err)
	}
	a, err := GetAttendance(db, s1, "2026-12-16")
	if err != nil || a == nil {
		t.Fatalf("GetAttendance: %+v %v", a, err)
	}
	if a.Status != "present" || a.AttendedPairs != "all" || a.MarkedBy != "self" || a.UpdatedAt == "" {
		t.Fatalf("attendance fields: %+v", a)
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM attendance WHERE student_id=? AND lesson_date=?`, s1, "2026-12-16").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count=%d", count)
	}

	// обновление той же даты не создаёт дубль
	if err := SetAttendance(db, s1, "2026-12-16", "absent", "", "admin"); err != nil {
		t.Fatal(err)
	}
	a, _ = GetAttendance(db, s1, "2026-12-16")
	if a.Status != "absent" || a.AttendedPairs != "" || a.MarkedBy != "admin" {
		t.Fatalf("updated attendance: %+v", a)
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM attendance WHERE student_id=? AND lesson_date=?`, s1, "2026-12-16").Scan(&count)
	if count != 1 {
		t.Fatalf("after update count=%d", count)
	}

	// диапазон
	if err := SetAttendance(db, s1, "2026-12-15", "present", "all", "self"); err != nil {
		t.Fatal(err)
	}
	if err := SetAttendance(db, s2, "2026-12-16", "ill", "", "auto"); err != nil {
		t.Fatal(err)
	}
	list, err := GetAttendanceRange(db, "2026-12-15", "2026-12-16")
	if err != nil || len(list) != 3 {
		t.Fatalf("range 15..16: len=%d err=%v", len(list), err)
	}
	list, _ = GetAttendanceRange(db, "2026-12-16", "2026-12-16")
	if len(list) != 2 {
		t.Fatalf("range 16..16 len=%d", len(list))
	}
	list, _ = GetAttendanceRange(db, "2026-12-17", "2026-12-18")
	if len(list) != 0 {
		t.Fatalf("range future len=%d", len(list))
	}

	// ClearIllAttendance удаляет только ill
	if err := ClearIllAttendance(db, s1, "2026-12-16"); err != nil {
		t.Fatal(err)
	}
	if a, _ := GetAttendance(db, s1, "2026-12-16"); a == nil {
		t.Fatal("absent must not be cleared by ClearIllAttendance")
	}
	if err := ClearIllAttendance(db, s2, "2026-12-16"); err != nil {
		t.Fatal(err)
	}
	if a, _ := GetAttendance(db, s2, "2026-12-16"); a != nil {
		t.Fatal("ill must be cleared")
	}

	if err := DeleteAttendance(db, s1, "2026-12-16"); err != nil {
		t.Fatal(err)
	}
	if a, _ := GetAttendance(db, s1, "2026-12-16"); a != nil {
		t.Fatal("attendance not deleted")
	}
	if err := DeleteAttendance(db, s1, "2026-12-16"); err != nil {
		t.Fatalf("delete missing must not error: %v", err)
	}
}
