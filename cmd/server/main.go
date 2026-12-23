package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"micro-ledger/ent/ledger"
	"micro-ledger/ent/membership"
	"micro-ledger/ent/schema"
	"micro-ledger/internal/db"
)

func main() {
	ctx := context.Background()

	// Step 4：纯数据层验证（先不引入 Connect），使用内存/本地 SQLite 文件观察 Ent SQL
	dsn := "file:micro_ledger.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	client, err := db.Open(ctx, dsn, true)
	if err != nil {
		slog.Error("init db failed", "err", err)
		os.Exit(1)
	}
	defer client.Close()

	// 1. 写入两个用户与一个账本（验证 AutoMigrate 与 Edge Schema）
	alice, err := client.User.Create().
		SetName("Alice").
		SetEmail(fmt.Sprintf("alice_%d@example.com", time.Now().UnixNano())).
		Save(ctx)
	if err != nil {
		panic(err)
	}
	bob, err := client.User.Create().
		SetName("Bob").
		SetEmail(fmt.Sprintf("bob_%d@example.com", time.Now().UnixNano())).
		Save(ctx)
	if err != nil {
		panic(err)
	}

	costco, err := client.Ledger.Create().
		SetName("Costco 周末采购").
		SetSplitMode(ledger.SplitModeItemized).
		Save(ctx)
	if err != nil {
		panic(err)
	}

	if _, err := client.Membership.Create().
		SetLedgerID(costco.ID).
		SetUserID(alice.ID).
		SetRole(membership.RoleOwner).
		Save(ctx); err != nil {
		panic(err)
	}
	if _, err := client.Membership.Create().
		SetLedgerID(costco.ID).
		SetUserID(bob.ID).
		SetRole(membership.RoleMember).
		Save(ctx); err != nil {
		panic(err)
	}

	// 2. 验证 TimeMixin：稍等 10ms 后更新账本名称，观察 updated_at 自动刷新
	time.Sleep(10 * time.Millisecond)
	updatedLedger, err := client.Ledger.UpdateOneID(costco.ID).
		SetName("Costco 周末大采购").
		Save(ctx)
	if err != nil {
		panic(err)
	}
	slog.Info("TimeMixin 验证",
		"created_at", updatedLedger.CreatedAt.Format(time.RFC3339Nano),
		"updated_at", updatedLedger.UpdatedAt.Format(time.RFC3339Nano),
		"updated_after_created", updatedLedger.UpdatedAt.After(updatedLedger.CreatedAt),
	)

	// 3. 验证 SoftDeleteMixin：删除 Bob，观察 SQL 是否被 Hook 改写为 UPDATE deleted_at
	if err := client.User.DeleteOneID(bob.ID).Exec(ctx); err != nil {
		panic(err)
	}

	normalCount, err := client.User.Query().Count(ctx)
	if err != nil {
		panic(err)
	}
	unscopedCount, err := client.User.Query().Count(schema.SkipSoftDelete(ctx))
	if err != nil {
		panic(err)
	}

	slog.Info("SoftDeleteMixin 验证",
		"normal_query_count", normalCount,
		"skip_soft_delete_count", unscopedCount,
	)
}
