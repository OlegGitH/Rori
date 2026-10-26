package migrations

import (
	"context"
	"database/sql"
	"embed"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"strconv"
	"strings"
)

//go:embed *.sql
var files embed.FS

func Up(ctx context.Context, url string) error {
	db, e := sql.Open("pgx", url)
	if e != nil {
		return e
	}
	defer db.Close()
	goose.SetBaseFS(files)
	return goose.UpContext(ctx, db, ".")
}

// Latest is the highest embedded migration version; readiness requires it.
func Latest() int64 {
	entries, _ := files.ReadDir(".")
	var latest int64
	for _, entry := range entries {
		prefix, _, _ := strings.Cut(entry.Name(), "_")
		if v, e := strconv.ParseInt(prefix, 10, 64); e == nil && v > latest {
			latest = v
		}
	}
	return latest
}
