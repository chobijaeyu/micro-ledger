package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Membership 是 Ent 的 Edge Schema（带业务属性的中间表），
// 把“用户在某个账本里的角色与净余额”挂在 User <-> Ledger 这条边上。
type Membership struct {
	ent.Schema
}

func (Membership) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

func (Membership) Annotations() []schema.Annotation {
	return []schema.Annotation{
		field.ID("user_id", "ledger_id"),
	}
}

func (Membership) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id"),
		field.Int("ledger_id"),
		field.Enum("role").
			Values("owner", "member").
			Default("member"),
		field.Int64("balance_cents").Default(0),
	}
}

func (Membership) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", User.Type).
			Unique().
			Required().
			Field("user_id"),
		edge.To("ledger", Ledger.Type).
			Unique().
			Required().
			Field("ledger_id"),
	}
}
