package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// ExpenseSplit 表示最终落库的分摊账目：某位成员（debtor）在一笔账单中应付多少钱。
// 按项分摊（itemized）时 item 边指向具体 ExpenseItem；整账平分（pool_equal）时 item 为空。
type ExpenseSplit struct {
	ent.Schema
}

func (ExpenseSplit) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

func (ExpenseSplit) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("share_cents").NonNegative(),
	}
}

func (ExpenseSplit) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("expense", Expense.Type).
			Ref("splits").
			Unique().
			Required(),
		// 可选边（未调用 Required）：整账平分时允许为 NULL
		edge.From("item", ExpenseItem.Type).
			Ref("splits").
			Unique(),
		edge.To("debtor", User.Type).
			Unique().
			Required(),
	}
}
