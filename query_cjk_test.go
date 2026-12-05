package main

import (
	"reflect"
	"testing"
	"time"
)

func TestLiteralCJKMatch(t *testing.T) {
	db := ctxDB(t)
	addSession(t, db, "cjk", "codex", "/w/app", time.Hour,
		"user", "先查勞工退休，並查第38條、SQLite索引和勞工gen2",
		"user", "勞工可以申請，勞工享有退休保險",
		"user", "會議開始前有勞工與公司，常用函數 gen",
		"user", "会議は明日です。ｶﾞﾗｽとか\u3099ラス。",
		"user", "서울에서 학교에 갑니다。𠮷野、臺灣。",
		"tool", "勞工退休與時々的記錄，5月開會，空調を消して。")

	type result struct {
		id      int64
		score   float64
		preview string
		snippet string
	}
	search := func(t *testing.T, match string) []result {
		t.Helper()
		rows, err := db.Query(`SELECT rowid, bm25(messages_fts), highlight(messages_fts, 0, '[', ']'),
			snippet(messages_fts, 0, '[', ']', '…', 24)
			FROM messages_fts WHERE messages_fts MATCH ? ORDER BY 2, 1`, match)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []result
		for rows.Next() {
			var hit result
			if err := rows.Scan(&hit.id, &hit.score, &hit.preview, &hit.snippet); err != nil {
				t.Fatal(err)
			}
			got = append(got, hit)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, tc := range []struct{ query, exact, old string }{
		{"勞", `"勞"`, `"勞"*`},
		{"勞工", `"勞工"`, `"勞工"*`},
		{"勞工 -退休", `"勞工" NOT "退休"`, `"勞工"* NOT "退休"*`},
		{"勞工 gen", `"勞工" AND "gen"*`, `"勞工"* AND "gen"*`},
		{"明日", `"明日"`, `"明日"*`},
		{"교", `"교"`, `"교"*`},
		{"학교", `"학교"`, `"학교"*`},
		{"ｶﾞﾗｽ", `"ｶﾞﾗｽ"`, `"ｶﾞﾗｽ"*`},
		{"か\u3099ラス", "\"か\u3099ラス\"", "\"か\u3099ラス\"*"},
		{"𠮷野", `"𠮷野"`, `"𠮷野"*`},
		{"台灣", `"台灣"`, `"台灣"*`},
		{"第38條", `"第38條"`, `"第38條"*`},
		{"5月", `"5月"`, `"5月"*`},
		{"々", `"々"`, `"々"*`},
		{"して", `"して"`, `"して"*`},
		{"SQLite索引", `"SQLite索引"`, `"SQLite索引"*`},
		{"勞工gen", `"勞工gen"*`, `"勞工gen"*`},
		{"gen", `"gen"*`, `"gen"*`},
		{`"勞工退休"`, `"勞工退休"`, `"勞工退休"`},
	} {
		t.Run(tc.query, func(t *testing.T) {
			if got := toFTS(tc.query); got != tc.exact {
				t.Fatalf("MATCH %q, want %q", got, tc.exact)
			}
			want, got := search(t, tc.old), search(t, tc.exact)
			if len(want) == 0 || !reflect.DeepEqual(got, want) {
				t.Fatalf("ranked results differ: got %+v, want %+v", got, want)
			}
		})
	}
	for _, query := range []string{"未出現的關鍵詞", "勞工 -勞工", `"不存在的片語"`} {
		t.Run(query, func(t *testing.T) {
			if got := search(t, toFTS(query)); len(got) != 0 {
				t.Fatalf("unexpected matches: %+v", got)
			}
		})
	}
}
