package state

import (
	"context"
	"database/sql"
	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"io/fs"
	"net/url"
	"os"
	"testing"
)

func TestIntegrationInboxMigrationPreservesPopulatedLegacyRecords(t *testing.T) {
	admin := integrationStore(t)
	name := "inbox_upgrade_" + ID()
	if _, e := admin.Pool.Exec(t.Context(), "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		_, _ = admin.Pool.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
	})
	u, e := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	u.Path = "/" + name
	db, e := sql.Open("pgx", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	migrationFS, e := fs.Sub(migrations, "migrations")
	if e != nil {
		t.Fatal(e)
	}
	provider, e := goose.NewProvider(goose.DialectPostgres, db, migrationFS)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = provider.UpTo(t.Context(), 49); e != nil {
		t.Fatal(e)
	}
	tx, e := db.BeginTx(t.Context(), nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	_, e = tx.ExecContext(t.Context(), `
 INSERT INTO projects(id,organization_id,title) VALUES('legacy_project','org_bootstrap','Legacy project');
 INSERT INTO inbox_connections(id,organization_id,project_id,name,policy,secret_hash,operation_key,request_hash) VALUES('legacy_connection','org_bootstrap','legacy_project','Legacy source','{"allowed_users":["42"],"allowed_chats":["42"]}',decode('00','hex'),'create','request');
 INSERT INTO inbox_items(id,organization_id,project_id,connection_id,chat_id,message_id,text,source_chat_id,source_url,kind,origin,latest_version_id,source_timestamp) VALUES('legacy_item','org_bootstrap','legacy_project','legacy_connection','42',1,'Legacy text','','','message','manual_import','legacy_version',now());
 INSERT INTO inbox_versions(id,organization_id,item_id,update_id,kind,text,raw_payload,raw_hash,content_hash,request_hash,source_timestamp) VALUES('legacy_version','org_bootstrap','legacy_item',1,'message','Legacy text',decode('7b7d','hex'),'raw','content','request',now());
 INSERT INTO inbox_events(id,organization_id,item_id,operation,operation_key,actor,outcome) VALUES('legacy_event','org_bootstrap','legacy_item','received','received','user:owner','stored');
 INSERT INTO inbox_commands(id,organization_id,item_id,version_id,operation_key) VALUES('legacy_command','org_bootstrap','legacy_item','legacy_version','classify');
 `)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	if _, e = provider.Up(t.Context()); e != nil {
		t.Fatal("populated legacy upgrade", e)
	}
	var status, content string
	var versions, commands, events int
	if e = db.QueryRowContext(t.Context(), "SELECT status,text,(SELECT count(*) FROM inbox_versions),(SELECT count(*) FROM inbox_commands),(SELECT count(*) FROM inbox_events) FROM inbox_items WHERE id='legacy_item'").Scan(&status, &content, &versions, &commands, &events); e != nil || status != "saved" || content != "Legacy text" || versions != 1 || commands != 1 || events != 2 {
		t.Fatal(status, content, versions, commands, events, e)
	}
}
