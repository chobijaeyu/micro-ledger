package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Expense 表示账本里的一笔实际支付单据（如一张 Costco 小票或一顿晚餐）。
type Expense struct {
	ent.Schema
}

func (Expense) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

func (Expense) Fields() []ent.Field {
	return []ent.Field{
		field.String("title").NotEmpty(),
		field.Int64("total_cents").Positive(),
		field.Enum("split_mode").
			Values("pool_equal", "itemized"),
	}
}

func (Expense) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("ledger", Ledger.Type).
			Ref("expenses").
			Unique().
			Required(),
		edge.To("payer", User.Type).
			Unique().
			Required(),
		edge.To("items", ExpenseItem.Type),
		edge.To("splits", ExpenseSplit.Type),
		edge.To("tags", Tag.Type),
	}
}
