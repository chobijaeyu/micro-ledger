package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Ledger 表示一个账本容器（如“Costco 周末采购”或“关西 5 日游”）。
type Ledger struct {
	ent.Schema
}

func (Ledger) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

func (Ledger) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty(),
		field.Enum("split_mode").
			Values("pool_equal", "itemized").
			Default("pool_equal"),
	}
}

func (Ledger) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("users", User.Type).
			Ref("ledgers").
			Through("memberships", Membership.Type),
		edge.To("expenses", Expense.Type),
		edge.To("tags", Tag.Type),
	}
}
