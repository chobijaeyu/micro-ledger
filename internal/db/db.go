package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "modernc.org/sqlite"

	"micro-ledger/ent"
	"micro-ledger/ent/hook"
	"micro-ledger/ent/intercept"
	"micro-ledger/ent/schema"
)

// Open 打开纯 Go SQLite 数据库，注册软删除 Interceptor/Hook，并自动建表。
func Open(ctx context.Context, dsn string, debug bool) (*ent.Client, error) {
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite 单写者特性：本地开发限制为 1 条连接避免 SQLITE_BUSY
	sqlDB.SetMaxOpenConns(1)

	drv := entsql.OpenDB(dialect.SQLite, sqlDB)
	client := ent.NewClient(ent.Driver(drv))
	if debug {
		client = client.Debug()
	}

	// 注册全局软删除：读拦截（自动过滤 deleted_at IS NULL）+ 删改写（DELETE -> UPDATE）
	registerSoftDelete(client)

	if err := client.Schema.Create(ctx); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("auto migrate schema: %w", err)
	}
	return client, nil
}

func registerSoftDelete(client *ent.Client) {
	// 1. 查询拦截器（TraverseFunc 会同时拦截顶层 Query 和 WithXxx 关联边遍历）
	client.Intercept(intercept.TraverseFunc(func(ctx context.Context, q intercept.Query) error {
		if schema.IsSoftDeleteSkipped(ctx) {
			return nil
		}
		q.WhereP(entsql.FieldIsNull("deleted_at"))
		return nil
	}))

	// 2. 删除改写 Hook（把 OpDelete / OpDeleteOne 原地转成 OpUpdate 设置 deleted_at）
	client.Use(hook.On(
		func(next ent.Mutator) ent.Mutator {
			return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
				// 传了 schema.SkipSoftDelete(ctx) 时放行真实物理删除
				if schema.IsSoftDeleteSkipped(ctx) {
					return next.Mutate(ctx, m)
				}
				mx, ok := m.(interface {
					SetOp(ent.Op)
					Client() *ent.Client
					SetDeletedAt(time.Time)
					WhereP(...func(*entsql.Selector))
				})
				if !ok {
					return nil, fmt.Errorf("unexpected mutation type %T for soft delete", m)
				}
				mx.WhereP(entsql.FieldIsNull("deleted_at"))
				mx.SetOp(ent.OpUpdate)
				mx.SetDeletedAt(time.Now())
				return mx.Client().Mutate(ctx, m)
			})
		},
		ent.OpDelete|ent.OpDeleteOne,
	))
}
