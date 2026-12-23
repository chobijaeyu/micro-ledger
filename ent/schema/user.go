package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// User 表示参与记账的用户。
type User struct {
	ent.Schema
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty(),
		field.String("email").Unique().NotEmpty(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (User) Edges() []ent.Edge {
	return []ent.Edge{
		// User -> Ledger 是多对多关系，通过 Edge Schema "Membership" 承载角色和余额
		edge.To("ledgers", Ledger.Type).
			Through("memberships", Membership.Type),
	}
}
