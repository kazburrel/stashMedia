package models

import (
	"go.laravel.com/model"
	"time"
)

type MisuseReport struct {
	model.Model
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	RequestID string    `json:"request_id"`
	Email     string    `json:"email"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
