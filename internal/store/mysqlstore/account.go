package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
	"github.com/yunhesheng/ad-delivery/internal/model"
	"github.com/yunhesheng/ad-delivery/internal/service"
)

// AccountStore 是 service.AccountStore 的 MySQL 实现。
type AccountStore struct {
	db *sql.DB
}

func NewAccountStore(db *sql.DB) *AccountStore {
	return &AccountStore{db: db}
}

func (s *AccountStore) ready() error {
	if s == nil || s.db == nil {
		return errors.New("mysqlstore: account store not initialized")
	}
	return nil
}

func (s *AccountStore) Create(ctx context.Context, acc *service.Account) error {
	if err := s.ready(); err != nil {
		return err
	}
	status := string(acc.Status)
	if status == "" {
		status = "PENDING_SUBMIT"
	}
	qual := acc.QualStatus
	if qual == "" {
		qual = "PENDING"
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO advertiser (company, contact_phone, account_status, qual_status, balance, frozen)
		 VALUES (?, NULLIF(?, ''), ?, ?, ?, ?)`,
		acc.Company, acc.ContactPhone, status, qual, acc.Balance, acc.Frozen)
	if err != nil {
		return fmt.Errorf("insert advertiser: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("advertiser last insert id: %w", err)
	}
	acc.ID = id
	acc.Status = model.AccountStatus(status)
	acc.QualStatus = qual
	return nil
}

func (s *AccountStore) Get(ctx context.Context, id int64) (service.Account, error) {
	if err := s.ready(); err != nil {
		return service.Account{}, err
	}
	var (
		acc    service.Account
		status string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, company, COALESCE(contact_phone, ''), account_status, qual_status, balance, frozen
		   FROM advertiser WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&acc.ID, &acc.Company, &acc.ContactPhone, &status, &acc.QualStatus, &acc.Balance, &acc.Frozen)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Account{}, fmt.Errorf("account %d not found", id)
	}
	if err != nil {
		return service.Account{}, fmt.Errorf("query advertiser: %w", err)
	}
	acc.Status = model.AccountStatus(status)
	return acc, nil
}

func (s *AccountStore) SetStatus(ctx context.Context, id int64, status model.AccountStatus) error {
	if err := s.ready(); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE advertiser SET account_status = ? WHERE id = ? AND deleted_at IS NULL`, string(status), id)
	if err != nil {
		return fmt.Errorf("update advertiser status: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("advertiser rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("account %d not found", id)
	}
	return nil
}

// Recharge 在单个事务里锁行、加余额、写流水，避免并发充值互相覆盖（铁律 4 / 幂等语义）。
func (s *AccountStore) Recharge(ctx context.Context, id int64, amount decimal.Decimal, channel string) (service.RechargeRecord, service.Account, error) {
	if err := s.ready(); err != nil {
		return service.RechargeRecord{}, service.Account{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return service.RechargeRecord{}, service.Account{}, fmt.Errorf("begin recharge: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var balance decimal.Decimal
	err = tx.QueryRowContext(ctx,
		`SELECT balance FROM advertiser WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return service.RechargeRecord{}, service.Account{}, fmt.Errorf("account %d not found", id)
	}
	if err != nil {
		return service.RechargeRecord{}, service.Account{}, fmt.Errorf("lock advertiser: %w", err)
	}

	next := balance.Add(amount)
	if _, err := tx.ExecContext(ctx,
		`UPDATE advertiser SET balance = ? WHERE id = ?`, next, id); err != nil {
		return service.RechargeRecord{}, service.Account{}, fmt.Errorf("update balance: %w", err)
	}

	if channel == "" {
		channel = "MANUAL"
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO recharge_record (advertiser_id, amount, balance_after, channel) VALUES (?, ?, ?, ?)`,
		id, amount, next, channel)
	if err != nil {
		return service.RechargeRecord{}, service.Account{}, fmt.Errorf("insert recharge_record: %w", err)
	}
	flowID, err := res.LastInsertId()
	if err != nil {
		return service.RechargeRecord{}, service.Account{}, fmt.Errorf("recharge last insert id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return service.RechargeRecord{}, service.Account{}, fmt.Errorf("commit recharge: %w", err)
	}

	rec := service.RechargeRecord{ID: flowID, AccountID: id, Amount: amount, BalanceAfter: next, Channel: channel}
	acc, err := s.Get(ctx, id)
	if err != nil {
		return service.RechargeRecord{}, service.Account{}, err
	}
	return rec, acc, nil
}

// Recharges 接口无 error，查询失败返回空切片（与内存实现一致）。
func (s *AccountStore) Recharges(ctx context.Context, id int64) []service.RechargeRecord {
	if s.ready() != nil {
		return []service.RechargeRecord{}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, advertiser_id, amount, balance_after, channel
		   FROM recharge_record WHERE advertiser_id = ? ORDER BY id`, id)
	if err != nil {
		return []service.RechargeRecord{}
	}
	defer func() { _ = rows.Close() }()

	out := []service.RechargeRecord{}
	for rows.Next() {
		var r service.RechargeRecord
		if err := rows.Scan(&r.ID, &r.AccountID, &r.Amount, &r.BalanceAfter, &r.Channel); err != nil {
			return []service.RechargeRecord{}
		}
		out = append(out, r)
	}
	return out
}
