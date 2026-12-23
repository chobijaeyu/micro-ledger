package schema

import (
	"context"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/mixin"
)

// TimeMixin 为所有挂接它的 Schema 统一注入 created_at 与自动刷新的 updated_at。
type TimeMixin struct {
	mixin.Schema
}

func (TimeMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now),
	}
}

type softDeleteKey struct{}

// SkipSoftDelete 返回一个新的 context，用于跳过软删除过滤或执行真实物理删除（类似 GORM 的 Unscoped）。
func SkipSoftDelete(parent context.Context) context.Context {
	return context.WithValue(parent, softDeleteKey{}, true)
}

// IsSoftDeleteSkipped 判断当前 context 是否显式跳过了软删除。
func IsSoftDeleteSkipped(ctx context.Context) bool {
	skip, _ := ctx.Value(softDeleteKey{}).(bool)
	return skip
}

// SoftDeleteMixin 为挂接它的 Schema 统一注入 deleted_at 字段。
// 对应的查询过滤 Interceptor 和删除改写 Hook 在创建 *ent.Client 时注册，
// 避免 ent/schema 反向 import 生成的 micro-ledger/ent 导致 Go 循环依赖。
type SoftDeleteMixin struct {
	mixin.Schema
}

func (SoftDeleteMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("deleted_at").
			Optional(),
	}
}
