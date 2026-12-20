package domain

import "testing"

func TestRoleIsValid(t *testing.T) {
	cases := []struct {
		role Role
		want bool
	}{
		{RoleAdmin, true},
		{RoleDeputy, true},
		{RoleStudent, true},
		{Role(""), false},
		{Role("owner"), false},
		{Role("ADMIN"), false},
	}
	for _, c := range cases {
		if got := c.role.IsValid(); got != c.want {
			t.Errorf("Role(%q).IsValid() = %v, want %v", c.role, got, c.want)
		}
	}
}

func TestStudentRoleHelpers(t *testing.T) {
	admin := Student{Role: RoleAdmin}
	deputy := Student{Role: RoleDeputy}
	student := Student{Role: RoleStudent}

	if !admin.IsAdmin() || admin.IsDeputy() || !admin.CanManage() || !admin.CanManageAdmins() {
		t.Fatalf("admin flags wrong: %+v", admin)
	}
	if deputy.IsAdmin() || !deputy.IsDeputy() || !deputy.CanManage() || deputy.CanManageAdmins() {
		t.Fatalf("deputy flags wrong: %+v", deputy)
	}
	if student.IsAdmin() || student.IsDeputy() || student.CanManage() || student.CanManageAdmins() {
		t.Fatalf("student flags wrong: %+v", student)
	}
}

func TestStudentAutoConfirm(t *testing.T) {
	cases := []struct {
		name string
		s    Student
		want bool
	}{
		{"trusted healthy", Student{IsTrusted: true, IsIll: false}, true},
		{"trusted ill", Student{IsTrusted: true, IsIll: true}, false},
		{"untrusted healthy", Student{IsTrusted: false, IsIll: false}, false},
		{"untrusted ill", Student{IsTrusted: false, IsIll: true}, false},
	}
	for _, c := range cases {
		if got := c.s.AutoConfirm(); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
