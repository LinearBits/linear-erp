package db

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// LibpqTarget splits a database URL for a libpq command-line tool (pg_dump,
// pg_restore, psql): connArg is what goes on the command line and env carries
// the password as PGPASSWORD. A password on the command line is readable by
// every process on the host for as long as the tool runs (ps, /proc/*/cmdline).
//
// A postgres:// URL keeps everything but the password in connArg. A keyword
// DSN ("host=... password=...") cannot be edited safely, so it is passed
// entirely through the PG* environment and connArg is empty.
func LibpqTarget(databaseURL string) (connArg string, env []string, err error) {
	databaseURL = strings.TrimSpace(databaseURL)
	if databaseURL == "" {
		return "", nil, fmt.Errorf("database URL is empty")
	}
	if strings.HasPrefix(databaseURL, "postgres://") || strings.HasPrefix(databaseURL, "postgresql://") {
		u, parseErr := url.Parse(databaseURL)
		if parseErr != nil {
			// The parse error quotes its input: do not pass the URL on.
			return "", nil, fmt.Errorf("database URL is not a valid postgres:// URL")
		}
		if u.User != nil {
			if password, has := u.User.Password(); has {
				env = append(env, "PGPASSWORD="+password)
				u.User = url.User(u.User.Username())
			}
		}
		// A password may also ride in the query string.
		query := u.Query()
		if password := query.Get("password"); password != "" {
			env = append(env, "PGPASSWORD="+password)
			query.Del("password")
			u.RawQuery = query.Encode()
		}
		return u.String(), env, nil
	}
	cfg, parseErr := pgconn.ParseConfig(databaseURL)
	if parseErr != nil {
		return "", nil, fmt.Errorf("database DSN could not be parsed")
	}
	env = []string{
		"PGHOST=" + cfg.Host,
		"PGPORT=" + strconv.Itoa(int(cfg.Port)),
		"PGUSER=" + cfg.User,
		"PGDATABASE=" + cfg.Database,
	}
	if cfg.Password != "" {
		env = append(env, "PGPASSWORD="+cfg.Password)
	}
	if cfg.TLSConfig != nil {
		env = append(env, "PGSSLMODE=require")
	}
	return "", env, nil
}
