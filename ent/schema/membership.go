package schema

import (
	"time"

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

func (Membership) Annotations() []schema.Annotation {
	return []schema.Annotation{
		// 声明复合主键 (user_id, ledger_id)，防止同一用户重复加入同一个账本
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
		field.Time("joined_at").Default(time.Now).Immutable(),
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
