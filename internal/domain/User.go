package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

type User struct {
	bun.BaseModel `bun:"table:users,alias:u"`

	ID           uuid.UUID `bun:"id,pk,type:uuid"     json:"id"`
	Email        string    `bun:"email,notnull"       json:"email"`
	PasswordHash string    `bun:"password_hash,notnull" json:"-"`
	Role         Role      `bun:"role,notnull"        json:"role"`
	CreatedAt    time.Time `bun:"created_at,notnull"  json:"created_at"`
	UpdatedAt    time.Time `bun:"updated_at,notnull"  json:"updated_at"`
}
