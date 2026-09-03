package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AppCallLog holds the schema definition for the AppCallLog entity.
type AppCallLog struct {
	ent.Schema
}

func (AppCallLog) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "app_call_logs"},
	}
}

func (AppCallLog) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").
			MaxLen(64).
			Default("").
			Comment("External mqpk user ID; empty for inject_off"),
		field.String("room").
			MaxLen(64).
			Default("").
			Comment("External mqpk room number; empty for inject_off"),
		field.String("action").
			MaxLen(32).
			NotEmpty().
			Comment("inject, inject_off, or peek"),
		field.Time("created_at").
			Immutable().
			Default(time.Now).
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}

func (AppCallLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "created_at"),
		index.Fields("room", "created_at"),
		index.Fields("action", "created_at"),
	}
}
