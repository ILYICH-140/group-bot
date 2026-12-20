package turso

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"group-bot/internal/domain"
)

type InviteRepo struct{ db *sql.DB }

func NewInviteRepo(db *sql.DB) *InviteRepo { return &InviteRepo{db: db} }

func (r *InviteRepo) Create(ctx context.Context, inv domain.Invite) (domain.Invite, error) {
	var expires int64
	if !inv.ExpiresAt.IsZero() {
		expires = inv.ExpiresAt.Unix()
	}
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO invites (code, group_id, role, max_uses, used_count, expires_at, is_revoked)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		inv.Code, inv.GroupID, string(inv.Role), inv.MaxUses, inv.UsedCount, expires, inv.IsRevoked)
	if err != nil {
		return domain.Invite{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Invite{}, err
	}
	inv.ID = id
	return inv, nil
}

func scanInvite(row interface{ Scan(dest ...any) error }) (domain.Invite, error) {
	var inv domain.Invite
	var role string
	var expires int64
	if err := row.Scan(&inv.ID, &inv.Code, &inv.GroupID, &role, &inv.MaxUses, &inv.UsedCount, &expires, &inv.IsRevoked); err != nil {
		return domain.Invite{}, err
	}
	inv.Role = domain.Role(role)
	if expires != 0 {
		inv.ExpiresAt = time.Unix(expires, 0).UTC()
	}
	return inv, nil
}

const inviteCols = `id, code, group_id, role, max_uses, used_count, expires_at, is_revoked`

func (r *InviteRepo) GetByCode(ctx context.Context, code string) (domain.Invite, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+inviteCols+` FROM invites WHERE code = ?`, code)
	inv, err := scanInvite(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Invite{}, domain.ErrInviteNotFound
		}
		return domain.Invite{}, err
	}
	return inv, nil
}

func (r *InviteRepo) Consume(ctx context.Context, code string, now time.Time) (domain.Invite, error) {
	inv, err := r.GetByCode(ctx, code)
	if err != nil {
		return domain.Invite{}, err
	}
	if err := inv.IsUsable(now); err != nil {
		return domain.Invite{}, err
	}

	// Атомарно увеличиваем счётчик только если условия всё ещё выполнены.
	res, err := r.db.ExecContext(ctx,
		`UPDATE invites SET used_count = used_count + 1
		 WHERE code = ? AND is_revoked = 0 AND used_count < max_uses
		   AND (expires_at = 0 OR expires_at > ?)`,
		code, now.Unix())
	if err != nil {
		return domain.Invite{}, err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return domain.Invite{}, err
	}
	if aff == 0 {
		// Гонка: пока читали, инвайт исчерпали/отозвали/просрочили.
		// Перечитываем и возвращаем точную причину.
		fresh, err2 := r.GetByCode(ctx, code)
		if err2 != nil {
			return domain.Invite{}, err2
		}
		return domain.Invite{}, fresh.IsUsable(now)
	}
	inv.UsedCount++
	return inv, nil
}

func (r *InviteRepo) Revoke(ctx context.Context, code string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE invites SET is_revoked = 1 WHERE code = ?`, code)
	return err
}

func (r *InviteRepo) DeleteStaleBefore(ctx context.Context, before time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM invites WHERE (is_revoked = 1 OR (expires_at != 0 AND expires_at < ?) OR used_count >= max_uses)
		   AND id NOT IN (SELECT id FROM invites ORDER BY id DESC LIMIT 0)`,
		before.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
