package db

import (
	"context"
	"log/slog"

	"micro-ledger/ent"
	"micro-ledger/ent/ledger"
	"micro-ledger/ent/membership"
)

// SeedDemoData 在空库时初始化 3 个用户和 2 个典型账本，方便本地联调：
// - Ledger 1: "Costco 周末采购" (itemized：按商品各自指定参与人)
// - Ledger 2: "关西 5 日游"     (pool_equal：保留吃喝玩明细，但全员平分)
func SeedDemoData(ctx context.Context, client *ent.Client) error {
	count, err := client.User.Query().Count(ctx)
	if err != nil || count > 0 {
		return err
	}

	alice, err := client.User.Create().SetName("Alice").SetEmail("alice@example.com").Save(ctx)
	if err != nil {
		return err
	}
	bob, err := client.User.Create().SetName("Bob").SetEmail("bob@example.com").Save(ctx)
	if err != nil {
		return err
	}
	carol, err := client.User.Create().SetName("Carol").SetEmail("carol@example.com").Save(ctx)
	if err != nil {
		return err
	}

	costco, err := client.Ledger.Create().
		SetName("Costco 周末采购").
		SetSplitMode(ledger.SplitModeItemized).
		Save(ctx)
	if err != nil {
		return err
	}
	trip, err := client.Ledger.Create().
		SetName("关西 5 日游").
		SetSplitMode(ledger.SplitModePoolEqual).
		Save(ctx)
	if err != nil {
		return err
	}

	for _, l := range []*ent.Ledger{costco, trip} {
		for i, u := range []*ent.User{alice, bob, carol} {
			role := membership.RoleMember
			if i == 0 {
				role = membership.RoleOwner
			}
			if _, err := client.Membership.Create().
				SetLedgerID(l.ID).
				SetUserID(u.ID).
				SetRole(role).
				Save(ctx); err != nil {
				return err
			}
		}
	}

	slog.Info("seeded demo data",
		"users", "1=Alice, 2=Bob, 3=Carol",
		"ledger_1", "Costco 周末采购 (ITEMIZED)",
		"ledger_2", "关西 5 日游 (POOL_EQUAL)",
	)
	return nil
}
