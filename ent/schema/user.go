package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// User 表示参与记账的用户。
type User struct {
	ent.Schema
}

func (User) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty(),
		field.String("email").Unique().NotEmpty(),
	}
}

func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("ledgers", Ledger.Type).
			Through("memberships", Membership.Type),
		edge.From("paid_expenses", Expense.Type).
			Ref("payer"),
		edge.From("expense_splits", ExpenseSplit.Type).
			Ref("debtor"),
	}
}
