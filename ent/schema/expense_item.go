package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// ExpenseItem 表示一笔账单下的具体商品或消费明细（如烤鸡、牛排、门票）。
type ExpenseItem struct {
	ent.Schema
}

func (ExpenseItem) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

func (ExpenseItem) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty(),
		field.Int64("amount_cents").Positive(),
	}
}

func (ExpenseItem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("expense", Expense.Type).
			Ref("items").
			Unique().
			Required(),
		edge.To("splits", ExpenseSplit.Type),
	}
}
