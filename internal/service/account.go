package service

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/shopspring/decimal"
	"github.com/yunhesheng/ad-delivery/internal/model"
)

var (
	ErrInsufficientBalance = errors.New("insufficient balance")
	ErrAccountUnavailable  = errors.New("account not normal or frozen")
	ErrInvalidAmount       = errors.New("invalid amount")
)

// Account 是广告主账户的领域对象；金额一律 decimal.Decimal（铁律 1）。
type Account struct {
	ID           int64
	Company      string
	ContactPhone string
	Status       model.AccountStatus
	QualStatus   string
	Balance      decimal.Decimal
	Frozen       bool
}

// RechargeRecord 是只增不改的充值流水。
type RechargeRecord struct {
	ID           int64
	AccountID    int64
	Amount       decimal.Decimal
	BalanceAfter decimal.Decimal
	Channel      string
}

// AccountStore 抽象账户持久化，便于注入真实 GORM 实现或内存实现。
type AccountStore interface {
	Create(ctx context.Context, acc *Account) error
	Get(ctx context.Context, id int64) (Account, error)
	SetStatus(ctx context.Context, id int64, status model.AccountStatus) error
	Recharge(ctx context.Context, id int64, amount decimal.Decimal, channel string) (RechargeRecord, Account, error)
	Recharges(ctx context.Context, id int64) []RechargeRecord
}

type memAccountStore struct {
	mu          sync.Mutex
	accounts    map[int64]Account
	flows       map[int64][]RechargeRecord
	nextAccount int64
	nextFlow    int64
}

// NewInMemoryAccountStore 提供零外部依赖的账户存储，供单测与演示使用。
func NewInMemoryAccountStore() AccountStore {
	return &memAccountStore{
		accounts: map[int64]Account{},
		flows:    map[int64][]RechargeRecord{},
	}
}

func (m *memAccountStore) Create(ctx context.Context, acc *Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextAccount++
	acc.ID = m.nextAccount
	m.accounts[acc.ID] = *acc
	return nil
}

func (m *memAccountStore) Get(ctx context.Context, id int64) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	acc, ok := m.accounts[id]
	if !ok {
		return Account{}, fmt.Errorf("account %d not found", id)
	}
	return acc, nil
}

func (m *memAccountStore) SetStatus(ctx context.Context, id int64, status model.AccountStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	acc, ok := m.accounts[id]
	if !ok {
		return fmt.Errorf("account %d not found", id)
	}
	acc.Status = status
	m.accounts[id] = acc
	return nil
}

func (m *memAccountStore) Recharge(ctx context.Context, id int64, amount decimal.Decimal, channel string) (RechargeRecord, Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	acc, ok := m.accounts[id]
	if !ok {
		return RechargeRecord{}, Account{}, fmt.Errorf("account %d not found", id)
	}
	next := acc.Balance.Add(amount)
	acc.Balance = next
	m.accounts[id] = acc

	m.nextFlow++
	rec := RechargeRecord{
		ID:           m.nextFlow,
		AccountID:    id,
		Amount:       amount,
		BalanceAfter: next,
		Channel:      channel,
	}
	m.flows[id] = append(m.flows[id], rec)
	return rec, acc, nil
}

func (m *memAccountStore) Recharges(ctx context.Context, id int64) []RechargeRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	src := m.flows[id]
	out := make([]RechargeRecord, len(src))
	copy(out, src)
	return out
}

// AccountService 编排账户注册、充值、审核与投放前预算校验。
type AccountService struct {
	store AccountStore
}

func NewAccountService(store AccountStore) *AccountService {
	return &AccountService{store: store}
}

// Register 注册后状态必须是「待审核」。
func (s *AccountService) Register(ctx context.Context, company, phone string) (Account, error) {
	acc := Account{
		Company:      company,
		ContactPhone: phone,
		Status:       model.AccountPendingReview,
		QualStatus:   "PENDING",
		Balance:      decimal.Zero,
	}
	if err := s.store.Create(ctx, &acc); err != nil {
		return Account{}, err
	}
	return acc, nil
}

// Recharge 充值：余额用 DECIMAL 精确相加，并追加一条只增不改的流水。
func (s *AccountService) Recharge(ctx context.Context, id int64, amount decimal.Decimal, channel string) (Account, RechargeRecord, error) {
	if !amount.IsPositive() {
		return Account{}, RechargeRecord{}, ErrInvalidAmount
	}
	rec, acc, err := s.store.Recharge(ctx, id, amount, channel)
	if err != nil {
		return Account{}, RechargeRecord{}, err
	}
	return acc, rec, nil
}

// Approve 平台审核通过：待审核 → 正常。
func (s *AccountService) Approve(ctx context.Context, id int64) (Account, error) {
	acc, err := s.store.Get(ctx, id)
	if err != nil {
		return Account{}, err
	}
	if err := model.TransitionAccount(acc.Status, model.AccountNormal); err != nil {
		return Account{}, err
	}
	if err := s.store.SetStatus(ctx, id, model.AccountNormal); err != nil {
		return Account{}, err
	}
	acc.Status = model.AccountNormal
	return acc, nil
}

// CheckBudget 投放前的余额与状态校验；余额不足返回 ErrInsufficientBalance。
func (s *AccountService) CheckBudget(ctx context.Context, id int64, required decimal.Decimal) error {
	acc, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if acc.Status != model.AccountNormal || acc.Frozen {
		return ErrAccountUnavailable
	}
	if acc.Balance.LessThan(required) {
		return ErrInsufficientBalance
	}
	return nil
}

func (s *AccountService) Recharges(ctx context.Context, id int64) []RechargeRecord {
	return s.store.Recharges(ctx, id)
}
