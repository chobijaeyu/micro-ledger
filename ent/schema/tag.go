package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Tag 表示消费标签，与 Expense 是多对多关系，且在同一 Ledger 下名称唯一。
type Tag struct {
	ent.Schema
}

func (Tag) Mixin() []ent.Mixin {
	return []ent.Mixin{
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

func (Tag) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty(),
	}
}

func (Tag) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("ledger", Ledger.Type).
			Ref("tags").
			Unique().
			Required(),
		edge.From("expenses", Expense.Type).
			Ref("tags"),
	}
}

func (Tag) Indexes() []ent.Index {
	return []ent.Index{
		// 跨外键的复合唯一索引：(ledger_id, name)
		index.Fields("name").Edges("ledger").Unique(),
	}
}
