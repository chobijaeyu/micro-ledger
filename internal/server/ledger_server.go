package server

import (
	"context"
	"fmt"
	"slices"

	"micro-ledger/ent"
	"micro-ledger/ent/expense"
	"micro-ledger/ent/expenseitem"
	"micro-ledger/ent/expensesplit"
	"micro-ledger/ent/ledger"
	"micro-ledger/ent/membership"
	"micro-ledger/ent/tag"
	ledgerv1 "micro-ledger/gen/ledger/v1"

	connect "connectrpc.com/connect/v2"
)

type LedgerServer struct {
	db *ent.Client
}

func NewLedgerServer(db *ent.Client) *LedgerServer {
	return &LedgerServer{db: db}
}

func (s *LedgerServer) CreateExpense(
	ctx context.Context,
	msg *ledgerv1.CreateExpenseRequest,
) (*ledgerv1.CreateExpenseResponse, error) {
	if msg.LedgerId <= 0 || msg.PayerUserId <= 0 || msg.Title == "" || len(msg.Items) == 0 {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"ledger_id, payer_user_id, title, and at least one item are required",
		)
	}

	var totalCents int64
	for _, it := range msg.Items {
		if it.Name == "" || it.AmountCents <= 0 {
			return nil, connect.NewError(
				connect.CodeInvalidArgument,
				fmt.Sprintf("invalid item %q: name must be non-empty and amount_cents > 0", it.Name),
			)
		}
		totalCents += it.AmountCents
	}

	tx, err := s.db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	ledgerID := int(msg.LedgerId)
	payerID := int(msg.PayerUserId)

	l, err := tx.Ledger.Query().
		Where(ledger.ID(ledgerID)).
		WithMemberships(func(mq *ent.MembershipQuery) {
			mq.WithUser()
		}).
		Only(ctx)
	if err != nil {
		return nil, err
	}

	memberIDs := make([]int, 0, len(l.Edges.Memberships))
	memberSet := make(map[int]struct{}, len(l.Edges.Memberships))
	for _, m := range l.Edges.Memberships {
		memberIDs = append(memberIDs, m.UserID)
		memberSet[m.UserID] = struct{}{}
	}
	slices.Sort(memberIDs)

	if _, ok := memberSet[payerID]; !ok {
		err = connect.NewError(connect.CodeFailedPrecondition, "payer is not a member of this ledger")
		return nil, err
	}

	mode := resolveSplitMode(msg.SplitMode, l.SplitMode)

	tagEntities := make([]*ent.Tag, 0, len(msg.Tags))
	for _, rawName := range msg.Tags {
		if rawName == "" {
			continue
		}
		t, qErr := tx.Tag.Query().
			Where(tag.HasLedgerWith(ledger.ID(ledgerID)), tag.Name(rawName)).
			Only(ctx)
		if ent.IsNotFound(qErr) {
			t, qErr = tx.Tag.Create().
				SetName(rawName).
				SetLedgerID(ledgerID).
				Save(ctx)
		}
		if qErr != nil {
			err = qErr
			return nil, err
		}
		tagEntities = append(tagEntities, t)
	}

	exp, err := tx.Expense.Create().
		SetLedgerID(ledgerID).
		SetPayerID(payerID).
		SetTitle(msg.Title).
		SetTotalCents(totalCents).
		SetSplitMode(mode).
		AddTags(tagEntities...).
		Save(ctx)
	if err != nil {
		return nil, err
	}

	balanceDelta := map[int]int64{
		payerID: totalCents,
	}
	var splitBuilders []*ent.ExpenseSplitCreate

	for _, it := range msg.Items {
		itemEnt, iErr := tx.ExpenseItem.Create().
			SetExpenseID(exp.ID).
			SetName(it.Name).
			SetAmountCents(it.AmountCents).
			Save(ctx)
		if iErr != nil {
			err = iErr
			return nil, err
		}

		if mode == expense.SplitModeItemized {
			participants, pErr := validateParticipants(it.ParticipantUserIds, memberSet)
			if pErr != nil {
				err = pErr
				return nil, err
			}
			for uid, share := range splitEvenly(it.AmountCents, participants) {
				balanceDelta[uid] -= share
				splitBuilders = append(splitBuilders,
					tx.ExpenseSplit.Create().
						SetExpenseID(exp.ID).
						SetItemID(itemEnt.ID).
						SetDebtorID(uid).
						SetShareCents(share),
				)
			}
		}
	}

	if mode == expense.SplitModePoolEqual {
		for uid, share := range splitEvenly(totalCents, memberIDs) {
			balanceDelta[uid] -= share
			splitBuilders = append(splitBuilders,
				tx.ExpenseSplit.Create().
					SetExpenseID(exp.ID).
					SetDebtorID(uid).
					SetShareCents(share),
			)
		}
	}

	if _, err = tx.ExpenseSplit.CreateBulk(splitBuilders...).Save(ctx); err != nil {
		return nil, err
	}

	for uid, delta := range balanceDelta {
		if delta == 0 {
			continue
		}
		if err = tx.Membership.Update().
			Where(membership.LedgerID(ledgerID), membership.UserID(uid)).
			AddBalanceCents(delta).
			Exec(ctx); err != nil {
			return nil, err
		}
	}

	fullExp, err := tx.Expense.Query().
		Where(expense.ID(exp.ID)).
		WithPayer().
		WithTags().
		WithItems().
		WithSplits(func(sq *ent.ExpenseSplitQuery) {
			sq.WithDebtor().WithItem()
		}).
		Only(ctx)
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}

	return &ledgerv1.CreateExpenseResponse{
		Expense: toExpenseView(ledgerID, fullExp),
	}, nil
}

func (s *LedgerServer) ListExpenses(
	ctx context.Context,
	msg *ledgerv1.ListExpensesRequest,
) (*ledgerv1.ListExpensesResponse, error) {
	if msg.LedgerId <= 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "ledger_id must be positive")
	}
	ledgerID := int(msg.LedgerId)

	l, err := s.db.Ledger.Query().
		Where(ledger.ID(ledgerID)).
		WithMemberships(func(mq *ent.MembershipQuery) {
			mq.WithUser()
		}).
		WithExpenses(func(eq *ent.ExpenseQuery) {
			eq.Order(ent.Desc(expense.FieldID)).
				WithPayer().
				WithTags().
				WithItems().
				WithSplits(func(sq *ent.ExpenseSplitQuery) {
					sq.WithDebtor().WithItem()
				})
		}).
		Only(ctx)
	if err != nil {
		return nil, err
	}

	balances := make([]*ledgerv1.MemberBalance, 0, len(l.Edges.Memberships))
	for _, m := range l.Edges.Memberships {
		userName := ""
		if m.Edges.User != nil {
			userName = m.Edges.User.Name
		}
		balances = append(balances, &ledgerv1.MemberBalance{
			UserId:       int64(m.UserID),
			UserName:     userName,
			Role:         string(m.Role),
			BalanceCents: m.BalanceCents,
		})
	}

	expenses := make([]*ledgerv1.ExpenseView, 0, len(l.Edges.Expenses))
	for _, e := range l.Edges.Expenses {
		expenses = append(expenses, toExpenseView(ledgerID, e))
	}

	return &ledgerv1.ListExpensesResponse{
		LedgerId:         int64(l.ID),
		LedgerName:       l.Name,
		DefaultSplitMode: toProtoLedgerSplitMode(l.SplitMode),
		Balances:         balances,
		Expenses:         expenses,
	}, nil
}

// DeleteExpense 软删除一笔账单，并在同一事务内反向冲正所有受影响成员的余额。
func (s *LedgerServer) DeleteExpense(
	ctx context.Context,
	msg *ledgerv1.DeleteExpenseRequest,
) (*ledgerv1.DeleteExpenseResponse, error) {
	if msg.ExpenseId <= 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "expense_id must be positive")
	}

	tx, err := s.db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// =========================================================================
	// [Stage 3 你的 10% 核心手写区] 请关掉 IDE 自动补全，亲手完成以下 4 步：
	//
	// 1. 用 tx 查询待删除的 Expense（id = int(msg.ExpenseId)），
	//    注意必须显式 Eager Load：Ledger、Payer、以及 Splits（含每条 Split 的 Debtor）！
	//    （查不到或已被软删时直接 return nil, err，拦截器会自动转成 CodeNotFound）
	//
	// 2. 计算反向冲正的 balanceDelta（map[int]int64）：
	//    - 记账时付款人 +total_cents，冲正时付款人应该是 -total_cents
	//    - 记账时每个分摊人 -share_cents，冲正时每个分摊人应该是 +share_cents
	//
	// 3. 在同一个 tx 里：
	//    - 循环更新受影响成员的 Membership.balance_cents（AddBalanceCents）
	//    - 软删除该账单下的 ExpenseSplit、ExpenseItem，以及 Expense 本身
	//      （提示：用 tx.ExpenseSplit.Delete().Where(expensesplit.HasExpenseWith(expense.ID(...))).Exec(ctx)、
	//       tx.ExpenseItem.Delete().Where(expenseitem.HasExpenseWith(expense.ID(...))).Exec(ctx)
	//       以及 tx.Expense.DeleteOneID(...).Exec(ctx) —— 都会自动触发你的软删除 Hook！）
	//
	// 4. 在 tx.Commit() 之前，重新查出该账本最新的 Memberships（WithUser）赋值给 updatedMemberships，
	//    然后调用 tx.Commit()！
	// =========================================================================
	exp, err := tx.Expense.Query().Where(expense.ID(int(msg.ExpenseId))).WithLedger().WithPayer().WithSplits(func(sq *ent.ExpenseSplitQuery) {
		sq.WithDebtor()
	}).Only(ctx)
	if err != nil {
		return nil, err
	}

	ledgerID := exp.Edges.Ledger.ID
	payerID := exp.Edges.Payer.ID

	balanceDelta := map[int]int64{
		payerID: -exp.TotalCents,
	}
	for _, sp := range exp.Edges.Splits {
		balanceDelta[sp.Edges.Debtor.ID] += sp.ShareCents
	}

	for uid, delta := range balanceDelta {
		if delta == 0 {
			continue
		}

		if err = tx.Membership.Update().Where(membership.LedgerID(ledgerID), membership.UserID(uid)).AddBalanceCents(delta).Exec(ctx); err != nil {
			return nil, err
		}

	}

	if _, err = tx.ExpenseSplit.Delete().Where(expensesplit.HasExpenseWith(expense.ID(exp.ID))).Exec(ctx); err != nil {
		return nil, err
	}

	if _, err = tx.ExpenseItem.Delete().Where(expenseitem.HasExpenseWith(expense.ID(exp.ID))).Exec(ctx); err != nil {
		return nil, err
	}

	if err = tx.Expense.DeleteOneID(exp.ID).Exec(ctx); err != nil {
		return nil, err
	}

	updatedMemberships, err := tx.Membership.Query().Where(membership.LedgerID(ledgerID)).WithUser().All(ctx)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}

	balances := make([]*ledgerv1.MemberBalance, 0, len(updatedMemberships))
	for _, m := range updatedMemberships {
		userName := ""
		if m.Edges.User != nil {
			userName = m.Edges.User.Name
		}
		balances = append(balances, &ledgerv1.MemberBalance{
			UserId:       int64(m.UserID),
			UserName:     userName,
			Role:         string(m.Role),
			BalanceCents: m.BalanceCents,
		})
	}

	return &ledgerv1.DeleteExpenseResponse{
		DeletedExpenseId: msg.ExpenseId,
		UpdatedBalances:  balances,
	}, nil
}

func resolveSplitMode(reqMode ledgerv1.SplitMode, ledgerDefault ledger.SplitMode) expense.SplitMode {
	switch reqMode {
	case ledgerv1.SplitMode_SPLIT_MODE_POOL_EQUAL:
		return expense.SplitModePoolEqual
	case ledgerv1.SplitMode_SPLIT_MODE_ITEMIZED:
		return expense.SplitModeItemized
	default:
		if ledgerDefault == ledger.SplitModeItemized {
			return expense.SplitModeItemized
		}
		return expense.SplitModePoolEqual
	}
}

func validateParticipants(raw []int64, memberSet map[int]struct{}) ([]int, error) {
	if len(raw) == 0 {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"itemized split requires participant_user_ids on every item",
		)
	}
	seen := make(map[int]struct{}, len(raw))
	out := make([]int, 0, len(raw))
	for _, id64 := range raw {
		uid := int(id64)
		if _, ok := memberSet[uid]; !ok {
			return nil, connect.NewError(
				connect.CodeFailedPrecondition,
				fmt.Errorf("participant %d is not a member of this ledger", uid).Error(),
			)
		}
		if _, dup := seen[uid]; !dup {
			seen[uid] = struct{}{}
			out = append(out, uid)
		}
	}
	slices.Sort(out)
	return out, nil
}

func splitEvenly(amount int64, userIDs []int) map[int]int64 {
	n := int64(len(userIDs))
	base := amount / n
	rem := amount % n
	res := make(map[int]int64, len(userIDs))
	for i, uid := range userIDs {
		share := base
		if int64(i) < rem {
			share++
		}
		res[uid] = share
	}
	return res
}

func toExpenseView(ledgerID int, e *ent.Expense) *ledgerv1.ExpenseView {
	payerID := int64(0)
	payerName := ""
	if e.Edges.Payer != nil {
		payerID = int64(e.Edges.Payer.ID)
		payerName = e.Edges.Payer.Name
	}

	tags := make([]string, 0, len(e.Edges.Tags))
	for _, t := range e.Edges.Tags {
		tags = append(tags, t.Name)
	}

	items := make([]*ledgerv1.ExpenseItemView, 0, len(e.Edges.Items))
	for _, it := range e.Edges.Items {
		items = append(items, &ledgerv1.ExpenseItemView{
			Id:          int64(it.ID),
			Name:        it.Name,
			AmountCents: it.AmountCents,
		})
	}

	splits := make([]*ledgerv1.ExpenseSplitView, 0, len(e.Edges.Splits))
	for _, sp := range e.Edges.Splits {
		debtorID := int64(0)
		debtorName := ""
		if sp.Edges.Debtor != nil {
			debtorID = int64(sp.Edges.Debtor.ID)
			debtorName = sp.Edges.Debtor.Name
		}
		itemName := ""
		if sp.Edges.Item != nil {
			itemName = sp.Edges.Item.Name
		}
		splits = append(splits, &ledgerv1.ExpenseSplitView{
			DebtorUserId: debtorID,
			DebtorName:   debtorName,
			ShareCents:   sp.ShareCents,
			ItemName:     itemName,
		})
	}

	return &ledgerv1.ExpenseView{
		Id:          int64(e.ID),
		LedgerId:    int64(ledgerID),
		Title:       e.Title,
		TotalCents:  e.TotalCents,
		SplitMode:   toProtoExpenseSplitMode(e.SplitMode),
		PayerUserId: payerID,
		PayerName:   payerName,
		Tags:        tags,
		Items:       items,
		Splits:      splits,
	}
}

func toProtoLedgerSplitMode(m ledger.SplitMode) ledgerv1.SplitMode {
	if m == ledger.SplitModeItemized {
		return ledgerv1.SplitMode_SPLIT_MODE_ITEMIZED
	}
	return ledgerv1.SplitMode_SPLIT_MODE_POOL_EQUAL
}

func toProtoExpenseSplitMode(m expense.SplitMode) ledgerv1.SplitMode {
	if m == expense.SplitModeItemized {
		return ledgerv1.SplitMode_SPLIT_MODE_ITEMIZED
	}
	return ledgerv1.SplitMode_SPLIT_MODE_POOL_EQUAL
}
