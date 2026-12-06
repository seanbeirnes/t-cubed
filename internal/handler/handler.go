package handler

import (
	"context"
	"fmt"

	"t-cubed/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	gameService *service.GameService
}

// NewHandler builds the HTTP handlers and the services they depend on.
func NewHandler(ctx context.Context, db *pgxpool.Pool) (*Handler, error) {
	gameService, err := service.NewGameService(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("create game service: %w", err)
	}
	return &Handler{
		gameService: gameService,
	}, nil
}
