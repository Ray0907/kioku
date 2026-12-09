package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func sourceFixture(t *testing.T, kind string) (*sql.DB, *sql.DB, string) {
	t.Helper()
	if kind == "hermes" {
		return hermesFixture(t)
	}
	var src *sql.DB
	var path string
	if kind == "agy" {
		src, path = warningAgyFixture(t)
	} else {
		doctorHome(t)
		switch kind {
		case "file":
			path = filepath.Join(roots()["claude"], "project", "session.jsonl")
			doctorFile(t, path)
			if err := os.WriteFile(path, []byte(`{"type":"user","message":{"role":"user","content":"synthetic question"},"timestamp":"2026-09-27T10:00:00Z","cwd":"/work/demo","sessionId":"session"}`+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
		case "cursor":
			path = filepath.Join(roots()["cursor"], "project", "session", "meta.json")
			doctorFile(t, path)
			if err := os.WriteFile(path, []byte(`{"cwd":"/work/demo","createdAtMs":1700000000000}`), 0600); err != nil {
				t.Fatal(err)
			}
			src = doctorDB(t, filepath.Join(filepath.Dir(path), "store.db"), `CREATE TABLE blobs(data BLOB); INSERT INTO blobs VALUES('{"role":"user","content":"synthetic question"}');`)
		case "opencode":
			path = opencodePath()
			src = doctorDB(t, path, `CREATE TABLE session(id TEXT, parent_id TEXT, directory TEXT, time_created INTEGER, time_updated INTEGER);
CREATE TABLE message(id TEXT, session_id TEXT, time_created INTEGER, data TEXT);
CREATE TABLE part(id TEXT, message_id TEXT, data TEXT);
INSERT INTO session VALUES('session',NULL,'/work/demo',1700000000000,1700000000000);
INSERT INTO message VALUES('message','session',1700000000000,'{"role":"user"}');
INSERT INTO part VALUES('part','message','{"type":"text","text":"synthetic question"}');`)
		default:
			t.Fatalf("unknown source kind %q", kind)
		}
	}
	idx, err := openDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { idx.Close() })
	return src, idx, path
}

func TestSyncSourceFingerprints(t *testing.T) {
	for _, kind := range []struct {
		name    string
		changed []string
		ignored []string
	}{
		{"file", []string{"mtime", "size"}, []string{"inode", "updated"}},
		{"cursor", []string{"mtime", "size", "updated", "inode"}, []string{"offset"}},
		{"opencode", []string{"updated", "inode"}, []string{"mtime", "size"}},
		{"agy", []string{"updated", "size"}, []string{"mtime", "inode"}},
		{"hermes", []string{"updated", "size"}, []string{"mtime", "inode"}},
	} {
		t.Run(kind.name, func(t *testing.T) {
			_, idx, _ := sourceFixture(t, kind.name)
			if s := hermesSync(t, idx, false); s.Changed != 1 || s.Skipped != 0 {
				t.Fatalf("initial sync: %+v", s)
			}
			if s := hermesSync(t, idx, false); s.Changed != 0 || s.Skipped != 0 {
				t.Fatalf("unchanged sync: %+v", s)
			}
			for _, group := range []struct {
				fields  []string
				changed int
			}{{kind.changed, 1}, {kind.ignored, 0}} {
				for _, field := range group.fields {
					t.Run(field, func(t *testing.T) {
						// Perturb only the stored comparison field; leave source contents and other fields intact.
						hermesExec(t, idx, "UPDATE sources SET "+field+"="+field+"+1")
						if s := hermesSync(t, idx, false); s.Changed != group.changed || s.Skipped != 0 {
							t.Fatalf("%s: want %d changed, got %+v", field, group.changed, s)
						}
						if s := hermesSync(t, idx, false); s.Changed != 0 {
							t.Fatalf("second sync: %+v", s)
						}
					})
				}
			}
		})
	}
}

func sourceMessageIDs(t *testing.T, idx *sql.DB) []int64 {
	t.Helper()
	rows, err := idx.Query("SELECT id FROM messages ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestSyncFileAppendIDs(t *testing.T) {
	_, idx, path := sourceFixture(t, "file")
	hermesSync(t, idx, false)
	before := sourceMessageIDs(t, idx)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"synthetic answer"}]},"timestamp":"2026-09-27T10:01:00Z"}` + "\n")
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("append: %v, close: %v", err, closeErr)
	}
	if s := hermesSync(t, idx, false); s.Changed != 1 {
		t.Fatalf("append sync: %+v", s)
	}
	after := sourceMessageIDs(t, idx)
	var count int
	if err := idx.QueryRow("SELECT msg_count FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if len(before) != 1 || len(after) != 2 || !reflect.DeepEqual(before, after[:1]) || count != 2 {
		t.Fatalf("ids %v -> %v, msg_count=%d", before, after, count)
	}
}

func TestSyncFailedSourceRebuild(t *testing.T) {
	for _, tc := range []struct{ kind, table, warning string }{
		{"opencode", "session", ": neither session nor session_v2 table found"},
		{"agy", "conversation_summaries", "no such table: conversation_summaries"},
		{"hermes", "sessions", "sessions table not found"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			src, idx, path := sourceFixture(t, tc.kind)
			hermesSync(t, idx, false)
			before := sourceMessageIDs(t, idx)
			hermesExec(t, src, "DROP TABLE "+tc.table)
			warning := tc.warning
			if tc.kind == "opencode" {
				warning = path + warning
			}
			for _, rebuild := range []bool{false, true} {
				s := hermesSync(t, idx, rebuild)
				if s.Changed != 0 || s.Skipped != 1 || s.Files != 1 || !reflect.DeepEqual(s.Warnings, []string{tc.kind + ": " + warning}) {
					t.Fatalf("rebuild=%v: %+v", rebuild, s)
				}
				if after := sourceMessageIDs(t, idx); !reflect.DeepEqual(before, after) {
					t.Fatalf("rebuild=%v: ids %v -> %v", rebuild, before, after)
				}
				var sessions, sources, messages int
				if err := idx.QueryRow("SELECT (SELECT count(*) FROM sessions),(SELECT count(*) FROM sources),(SELECT sum(msg_count) FROM sessions)").Scan(&sessions, &sources, &messages); err != nil {
					t.Fatal(err)
				}
				if sessions != 1 || sources != 1 || messages != len(before) || s.Messages[tc.kind] != len(before) {
					t.Fatalf("lost rows: sessions=%d sources=%d messages=%d stats=%+v", sessions, sources, messages, s)
				}
			}
		})
	}
}

func TestSyncCursorMissingStore(t *testing.T) {
	src, idx, path := sourceFixture(t, "cursor")
	hermesSync(t, idx, false)
	before := sourceMessageIDs(t, idx)
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(filepath.Dir(path), "store.db")
	if err := os.Rename(store, store+".saved"); err != nil {
		t.Fatal(err)
	}
	if s := hermesSync(t, idx, false); s.Changed != 0 || s.Skipped != 1 || s.Files != 1 {
		t.Fatalf("missing store: %+v", s)
	}
	if ids := sourceMessageIDs(t, idx); !reflect.DeepEqual(ids, before) {
		t.Fatalf("missing store changed cached rows: %v -> %v", before, ids)
	}
	if err := os.Rename(store+".saved", store); err != nil {
		t.Fatal(err)
	}
	if s := hermesSync(t, idx, false); s.Changed != 0 || s.Skipped != 0 {
		t.Fatalf("restored store: %+v", s)
	}
}

// A reparse that finds the same messages must leave their rows alone: every
// delete and reinsert leaves dead entries behind in the FTS index.
func TestSyncReparseKeepsUnchangedIDs(t *testing.T) {
	for _, kind := range []struct{ name, field string }{
		{"file", "mtime"}, {"cursor", "mtime"}, {"opencode", "updated"}, {"agy", "updated"}, {"hermes", "updated"},
	} {
		t.Run(kind.name, func(t *testing.T) {
			_, idx, _ := sourceFixture(t, kind.name)
			hermesSync(t, idx, false)
			// Without a higher id in the table, a reinsert would be handed the same ids again.
			hermesExec(t, idx, "INSERT INTO sessions(session_id,uid) VALUES(1000,'sentinel'); INSERT INTO messages(id,session_id,idx,ts,role,text) VALUES(1000,1000,0,'','user','sentinel')")
			before := sourceMessageIDs(t, idx)
			var session int64
			if err := idx.QueryRow("SELECT session_id FROM sessions WHERE uid!='sentinel'").Scan(&session); err != nil {
				t.Fatal(err)
			}
			hermesExec(t, idx, "UPDATE sources SET "+kind.field+"="+kind.field+"+1")
			if s := hermesSync(t, idx, false); s.Changed != 1 {
				t.Fatalf("reparse sync: %+v", s)
			}
			after := sourceMessageIDs(t, idx)
			var sessionAfter int64
			if err := idx.QueryRow("SELECT session_id FROM sessions WHERE uid!='sentinel'").Scan(&sessionAfter); err != nil {
				t.Fatal(err)
			}
			if len(before) == 0 || !reflect.DeepEqual(before, after) || session != sessionAfter {
				t.Fatalf("ids %v -> %v, session %d -> %d", before, after, session, sessionAfter)
			}
		})
	}
}

func TestSyncRewriteReplacesOnlyChangedTail(t *testing.T) {
	_, idx, path := sourceFixture(t, "file")
	line := func(role, text, ts string) string {
		return `{"type":"` + role + `","message":{"role":"` + role + `","content":[{"type":"text","text":"` + text + `"}]},"timestamp":"` + ts + `","cwd":"/work/demo","sessionId":"session"}` + "\n"
	}
	write := func(lines ...string) {
		t.Helper()
		data := ""
		for _, l := range lines {
			data += l
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	matches := func(word string) int {
		t.Helper()
		var n int
		if err := idx.QueryRow("SELECT count(*) FROM messages_fts WHERE messages_fts MATCH ?", word).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	first := line("user", "synthetic question", "2026-09-27T10:00:00Z")
	write(first, line("assistant", "walrus answer padded so the rewrite is shorter", "2026-09-27T10:01:00Z"), line("user", "walrus followup", "2026-09-27T10:02:00Z"))
	hermesSync(t, idx, false)
	hermesExec(t, idx, "INSERT INTO messages(id,session_id,idx,ts,role,text) VALUES(1000,1000,0,'','user','sentinel')")
	before := sourceMessageIDs(t, idx)
	// Shorter than before, so this is a rewrite and never an append.
	write(first, line("assistant", "otter answer", "2026-09-27T10:01:00Z"))
	if s := hermesSync(t, idx, false); s.Changed != 1 {
		t.Fatalf("rewrite sync: %+v", s)
	}
	after := sourceMessageIDs(t, idx)
	var count int
	if err := idx.QueryRow("SELECT msg_count FROM sessions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if len(before) != 4 || len(after) != 3 || after[0] != before[0] || after[2] != 1001 || count != 2 {
		t.Fatalf("ids %v -> %v, msg_count=%d", before, after, count)
	}
	if matches("walrus") != 0 || matches("otter") != 1 || matches("synthetic") != 1 {
		t.Fatalf("fts walrus=%d otter=%d synthetic=%d, want 0 1 1", matches("walrus"), matches("otter"), matches("synthetic"))
	}
}

// Indexes written before version 8 carry dead FTS entries from whole-session reinserts.
func TestSyncUpgradeCompactsFTS(t *testing.T) {
	_, idx, _ := sourceFixture(t, "file")
	hermesSync(t, idx, false)
	for _, id := range []string{"1000", "1001", "1002"} {
		hermesExec(t, idx, "INSERT INTO messages(id,session_id,idx,ts,role,text) VALUES("+id+",1000,0,'','user','sentinel')")
	}
	hermesExec(t, idx, "DELETE FROM messages WHERE id=1001")
	segments := func() int {
		t.Helper()
		var n int
		if err := idx.QueryRow("SELECT count(DISTINCT segid) FROM messages_fts_idx").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if segments() < 2 {
		t.Fatalf("fixture has %d FTS segments, want several", segments())
	}
	hermesExec(t, idx, "UPDATE meta SET schema_version=7")
	ids := sourceMessageIDs(t, idx)
	hermesSync(t, idx, false)
	var version int
	if err := idx.QueryRow("SELECT schema_version FROM meta").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 8 || segments() != 1 || !reflect.DeepEqual(ids, sourceMessageIDs(t, idx)) {
		t.Fatalf("version=%d segments=%d ids %v -> %v, want 8, 1 and the same ids", version, segments(), ids, sourceMessageIDs(t, idx))
	}
}
