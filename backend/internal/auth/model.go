package auth

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUserAlreadyExists = errors.New("email already registered")
	ErrInvalidCreds      = errors.New("invalid email or password")
	ErrUserNotFound      = errors.New("user not found")
)

// User represents an authenticated platform user stored in MongoDB.
type User struct {
	ID           string    `bson:"_id,omitempty" json:"id"`
	Name         string    `bson:"name" json:"name"`
	Email        string    `bson:"email" json:"email"`
	PasswordHash string    `bson:"passwordHash" json:"-"`
	Role         string    `bson:"role" json:"role"`
	CreatedAt    time.Time `bson:"createdAt" json:"createdAt"`
}

// Repository abstracts user persistence so auth logic is decoupled from MongoDB.
type Repository interface {
	CreateUser(ctx context.Context, user *User) error
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindByID(ctx context.Context, id string) (*User, error)
}
