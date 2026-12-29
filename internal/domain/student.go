package domain

type Role string

const (
	RoleAdmin   Role = "admin"
	RoleDeputy  Role = "deputy"
	RoleStudent Role = "student"
)

func (r Role) IsValid() bool {
	switch r {
	case RoleAdmin, RoleDeputy, RoleStudent:
		return true
	}
	return false
}

type Student struct {
	ID             int64
	GroupID        int64
	TelegramID     int64
	Username       string
	FullName       string
	Role           Role
	IsTrusted      bool
	IsIll          bool
	RemindEnabled  bool
	LastMorningMsg int
}

func (s Student) IsAdmin() bool         { return s.Role == RoleAdmin }
func (s Student) IsDeputy() bool        { return s.Role == RoleDeputy }
func (s Student) CanManage() bool       { return s.IsAdmin() || s.IsDeputy() }
func (s Student) CanManageAdmins() bool { return s.IsAdmin() }

// AutoConfirm — студент считается присутствующим без отметки,
// если он надёжный и не на больничном.
func (s Student) AutoConfirm() bool {
	return s.IsTrusted && !s.IsIll
}
