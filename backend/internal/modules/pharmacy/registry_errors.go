package pharmacy

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/tesserix/helivanta/internal/platform/respond"
)

func registryWriteError(c *gin.Context, err error, resource string) {
	if errors.Is(err, errStockIdentity) {
		respond.Conflict(c, resource+" registration already exists with different details")
		return
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		respond.Conflict(c, resource+" code or registration reference already exists")
		return
	}
	catalogueError(c, err)
}
