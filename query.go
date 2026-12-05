package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var termsRE = regexp.MustCompile(`(-?)"([^"]+)"|(-?)(\S+)`)

type term struct {
	Word     string
	Phrase   bool
	Negative bool
}

func terms(q string) []term {
	var out []term
	for _, m := range termsRE.FindAllStringSubmatch(q, -1) {
		t := m[2] + m[4]
		neg := m[1]+m[3] == "-" && !strings.HasPrefix(t, "-")
		if m[1]+m[3] == "-" && !neg {
			t = "-" + t
		}
		out = append(out, term{t, m[2] != "", neg})
	}
	return out
}

// FTS5 applies * to the final token. With messages_fts's cjk unigram 1,
// the final CJK token is a unigram. Every bigram sharing that prefix is
// co-located with the exact unigram, so prefix expansion adds no positions.
// Ranges mirror fts5-cjk, including kana marks outside Unicode script tables.
func endsWithCJK(word string) bool {
	r, _ := utf8.DecodeLastRuneInString(word)
	switch {
	case r >= 0x4E00 && r <= 0x9FFF, r >= 0x3400 && r <= 0x4DBF,
		r >= 0x20000 && r <= 0x3FFFD, r >= 0xF900 && r <= 0xFAFF,
		r >= 0x3040 && r <= 0x30FF, r >= 0x31F0 && r <= 0x31FF,
		r >= 0xFF66 && r <= 0xFF9F, r >= 0xAC00 && r <= 0xD7AF,
		r >= 0x1100 && r <= 0x11FF, r >= 0x3130 && r <= 0x318F,
		r >= 0x3005 && r <= 0x3007:
		return true
	default:
		return false
	}
}

func toFTS(q string) string {
	var pos, neg []string
	for _, t := range terms(q) {
		w := `"` + strings.ReplaceAll(t.Word, `"`, ` `) + `"`
		if !t.Phrase && !endsWithCJK(t.Word) {
			w += "*"
		}
		if t.Negative {
			neg = append(neg, w)
		} else {
			pos = append(pos, w)
		}
	}
	if len(pos) == 0 {
		return ""
	}
	out := strings.Join(pos, " AND ")
	for _, n := range neg {
		out += " NOT " + n
	}
	return out
}

type hit struct {
	Harness   string `json:"harness"`
	SessionID string `json:"session_id"`
	Project   string `json:"project"`
	CWD       string `json:"cwd"`
	TS        string `json:"ts"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	Snippet   string `json:"snippet"`
	ResumeCmd string `json:"resume_cmd"`
	Path      string `json:"path"`
	UID       string `json:"-"`
	Index     int    `json:"-"`
	ID        int64  `json:"-"`
}

// Structured arguments let native clients launch without parsing shell text.
func resumeArgv(h, id, path, cwd string) []string {
	spec := findHarness(h)
	if spec == nil {
		spec = findHarness("pi")
	}
	args := append([]string(nil), spec.resume...)
	for i, arg := range args {
		switch arg {
		case "{id}":
			args[i] = id
		case "{path}":
			args[i] = path
		case "{cwd}":
			args[i] = cwd
		}
	}
	return args
}
func resumeCmd(h, id, path, cwd string) string {
	args := resumeArgv(h, id, path, cwd)
	for i, arg := range args {
		if arg == "" || strings.IndexFunc(arg, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_./:@%+=,-", r))
		}) >= 0 {
			args[i] = shellQuote(arg)
		}
	}
	return strings.Join(args, " ")
}
func shortLatin(q string) bool {
	found := false
	for _, t := range terms(q) {
		if t.Negative {
			continue
		}
		if found || t.Phrase || len(t.Word) < 1 || len(t.Word) > 2 {
			return false
		}
		for _, r := range t.Word {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
				return false
			}
		}
		found = true
	}
	return found
}

// At 90% coverage every token's FTS5 BM25 IDF is clamped near zero.
// Check the full MATCH too: frequent individual words can form a rare phrase.
func commonQuery(ctx context.Context, db *sql.DB, q, match string) (bool, error) {
	words := map[string]bool{}
	needsCount, positives := false, 0
	for _, t := range terms(q) {
		if t.Negative {
			needsCount = true
			continue
		}
		positives++
		parts := strings.Fields(t.Word)
		if positives > 1 || len(parts) > 1 {
			needsCount = true
		}
		for _, word := range parts {
			for _, r := range word {
				if r < 'a' || r > 'z' {
					if r < 'A' || r > 'Z' {
						return false, nil
					}
				}
			}
			words[strings.ToLower(word)] = true
		}
	}
	if len(words) == 0 {
		return false, nil
	}
	var total int64
	if e := db.QueryRowContext(ctx, `SELECT count(*) FROM messages`).Scan(&total); e != nil {
		return false, e
	}
	if total < 300 {
		return false, nil
	}
	for word := range words {
		var docs int64
		e := db.QueryRowContext(ctx, `SELECT doc FROM messages_vocab WHERE term=?`, word).Scan(&docs)
		if e == sql.ErrNoRows {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		if docs*10 < total*9 {
			return false, nil
		}
	}
	if !needsCount {
		return true, nil
	} // One term's prefix includes its frequent exact token.
	var matched int64
	if e := db.QueryRowContext(ctx, `SELECT count(*) FROM messages_fts WHERE messages_fts MATCH ?`, match).Scan(&matched); e != nil {
		return false, e
	}
	return matched*10 >= total*9, nil
}

func matchingProjects(ctx context.Context, db *sql.DB, filters []string) ([]string, error) {
	if len(filters) == 0 {
		return nil, nil
	}
	rows, e := db.QueryContext(ctx, `SELECT DISTINCT project FROM sessions`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if e = rows.Scan(&name); e != nil {
			return nil, e
		}
		for _, filter := range filters {
			if strings.EqualFold(name, filter) {
				names = append(names, name)
				break
			}
		}
	}
	return names, rows.Err()
}
func projectPredicate(filters, names []string) (string, []any) {
	if len(filters) == 0 {
		return "", nil
	}
	if len(names) == 0 {
		return `AND 0 `, nil
	}
	values := make([]any, len(names))
	for i, name := range names {
		values[i] = name
	}
	return `AND s.project IN (` + strings.TrimSuffix(strings.Repeat("?,", len(names)), ",") + `) `, values
}

// scopeRoot uses the nearest .git entry, including worktree files, without invoking git.
func scopeRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("cwd must be a directory")
	}
	root := dir
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			root = at
			break
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(at) == at {
			break
		}
	}
	home, _ := os.UserHomeDir()
	homeReal, _ := filepath.EvalSymlinks(home)
	for _, path := range []string{dir, root} {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
		if path == "/" || path == home || real == "/" || real == homeReal {
			return "", fmt.Errorf("--here cannot scope the home directory or /")
		}
	}
	return root, nil
}

// Compare both the given root and its physical path; no LIKE wildcards or sibling prefixes.
func scopePredicate(root string) (string, []any) {
	if root == "" {
		return "", nil
	}
	root = filepath.Clean(root)
	paths := []string{root}
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root {
		paths = append(paths, real)
	}
	clauses := make([]string, 0, len(paths))
	var args []any
	for _, path := range paths {
		clauses = append(clauses, `(s.cwd=? OR instr(s.cwd,?)=1)`)
		args = append(args, path, path+"/")
	}
	return `AND (` + strings.Join(clauses, ` OR `) + `) `, args
}

func selfFilter(includeSelf bool) string {
	if includeSelf {
		return ""
	}
	return `AND m.self=0 `
}

func searchFilter(includeSelf, includeAutomated bool) string {
	clause := selfFilter(includeSelf)
	if !includeAutomated {
		clause += `AND m.session_id NOT IN (SELECT session_id FROM sessions WHERE automated=1) `
	}
	return clause
}

// Pick by timestamp, then verify exactly against FTS in rowid ranges. Rowids
// are only seeks into FTS, never a recency limit or a ranking signal.
func newestMatches(ctx context.Context, db *sql.DB, k pageKey, match string, names []string, tool bool, want int) ([]int64, error) {
	limit := 400
	for {
		// ponytail: the ts index scans past the other role; add partial role/ts indexes only if tool-heavy corpora make this slow.
		query := `SELECT m.id FROM messages m INDEXED BY messages_ts `
		args := []any{}
		if len(k.Projects) > 0 {
			query = `SELECT m.id FROM sessions s CROSS JOIN messages m INDEXED BY messages_session_id ON m.session_id=s.session_id WHERE `
		} else if k.Harness != "" && k.Harness != "all" || k.Model != "" || k.Root != "" {
			query += `CROSS JOIN sessions s ON s.session_id=m.session_id WHERE `
		} else {
			query += `WHERE `
		}
		if k.Harness != "" && k.Harness != "all" {
			query += `s.harness=? AND `
			args = append(args, k.Harness)
		}
		if tool {
			query += `m.role='tool' `
		} else {
			query += `m.role!='tool' `
		}
		clause, values := projectPredicate(k.Projects, names)
		query += clause + searchFilter(k.IncludeSelf, k.IncludeAutomated)
		args = append(args, values...)
		if k.Model != "" {
			query += `AND instr(lower(s.model),lower(?))>0 `
			args = append(args, k.Model)
		}
		clause, values = scopePredicate(k.Root)
		query += clause
		args = append(args, values...)
		clause, values = rangePredicate(k.rng())
		query += clause + `ORDER BY m.ts DESC,m.id DESC LIMIT ?`
		args = append(args, values...)
		args = append(args, limit)
		rows, e := db.QueryContext(ctx, query, args...)
		if e != nil {
			return nil, e
		}
		ids := []int64{}
		for rows.Next() {
			var id int64
			if e = rows.Scan(&id); e != nil {
				break
			}
			ids = append(ids, id)
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			return nil, e
		}
		if len(ids) == 0 {
			return ids, nil
		}

		sorted := append([]int64(nil), ids...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		type gap struct {
			at   int
			size int64
		}
		// Split at the 15 largest gaps: at most 16 FTS seeks, minimal rowid span.
		gaps := []gap{}
		for i := 1; i < len(sorted); i++ {
			if d := sorted[i] - sorted[i-1]; d > 1 {
				gaps = append(gaps, gap{i, d})
			}
		}
		sort.Slice(gaps, func(i, j int) bool { return gaps[i].size > gaps[j].size })
		cuts := map[int]bool{}
		for _, g := range gaps[:min(15, len(gaps))] {
			cuts[g.at] = true
		}
		candidate := make(map[int64]bool, len(ids))
		for _, id := range ids {
			candidate[id] = true
		}
		matched := map[int64]bool{}
		lo := sorted[0]
		for i := 1; i <= len(sorted); i++ {
			if i < len(sorted) && !cuts[i] {
				continue
			}
			hits, e := db.QueryContext(ctx, `SELECT rowid FROM messages_fts WHERE messages_fts MATCH ? AND rowid BETWEEN ? AND ?`, match, lo, sorted[i-1])
			if e != nil {
				return nil, e
			}
			for hits.Next() {
				var id int64
				if e = hits.Scan(&id); e != nil {
					break
				}
				if candidate[id] {
					matched[id] = true
				}
			}
			if e == nil {
				e = hits.Err()
			}
			hits.Close()
			if e != nil {
				return nil, e
			}
			if i < len(sorted) {
				lo = sorted[i]
			}
		}
		selected := []int64{}
		for _, id := range ids {
			if matched[id] {
				selected = append(selected, id)
				if len(selected) == want {
					break
				}
			}
		}
		if len(selected) == want || len(ids) < limit {
			return selected, nil
		}
		limit *= 2
	}
}

func search(ctx context.Context, db *sql.DB, k pageKey) ([]hit, error) {
	match := toFTS(k.Query)
	names, err := matchingProjects(ctx, db, k.Projects)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	out := []hit{}
	common := false
	if match != "" && !shortLatin(k.Query) {
		var e error
		common, e = commonQuery(ctx, db, k.Query, match)
		if e != nil {
			return nil, e
		}
	}
	var e error
	if common {
		// Every current search caller leaves Model empty; pass the key through unchanged.
		ids, err := newestMatches(ctx, db, k, match, names, false, k.Limit)
		if err != nil {
			return nil, err
		}
		if len(ids) < k.Limit {
			tools, err := newestMatches(ctx, db, k, match, names, true, k.Limit-len(ids))
			if err != nil {
				return nil, err
			}
			ids = append(ids, tools...)
		}
		out, e = newestPageHits(ctx, db, ids)
	} else {
		from, args, _, err := matchSource(ctx, db, k, names, "bm25(messages_fts)", false)
		if err != nil {
			return nil, err
		}
		if match == "" {
			out, e = fetchPageHits(ctx, db, `SELECT `+hitColumns+` `+from+`ORDER BY m.ts DESC,m.id DESC LIMIT ?`, append(args, k.Limit)...)
		} else {
			out, e = rankedPageHits(ctx, db, from, args, "bm25(messages_fts)", `!='tool'`, k.Limit, 0)
			if e == nil && len(out) < k.Limit {
				var tools []hit
				tools, e = rankedPageHits(ctx, db, from, args, "bm25(messages_fts)", `='tool'`, k.Limit-len(out), 0)
				out = append(out, tools...)
			}
		}
	}
	timing("query", started)
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	started = time.Now()
	ts := terms(k.Query)
	for i := range out {
		if i%16 == 0 {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
		}
		out[i].Snippet = snippet(out[i].Text, ts)
		out[i].ResumeCmd = resumeCmd(out[i].Harness, out[i].SessionID, out[i].Path, out[i].CWD)
	}
	timing("snippet", started)
	return out, nil
}

func searchTotals(ctx context.Context, db *sql.DB, k pageKey, shown int) (int, int, error) {
	if toFTS(k.Query) == "" || shown < k.Limit {
		return 0, 0, nil
	}
	names, err := matchingProjects(ctx, db, k.Projects)
	if err != nil {
		return 0, 0, err
	}
	from, args, _, err := matchSource(ctx, db, k, names, "0", false)
	if err != nil {
		return 0, 0, err
	}
	var total, sessions int
	err = db.QueryRowContext(ctx, `SELECT count(*),count(DISTINCT m.session_id) `+from, args...).Scan(&total, &sessions)
	return total, sessions, err
}

func transcript(ctx context.Context, db *sql.DB, uid string) ([]message, error) {
	rows, e := db.QueryContext(ctx, "SELECT id,idx,ts,role,text FROM messages WHERE session_id=(SELECT session_id FROM sessions WHERE uid=?) ORDER BY idx", uid)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []message{}
	for rows.Next() {
		var m message
		if e = rows.Scan(&m.ID, &m.Index, &m.TS, &m.Role, &m.Text); e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func snippet(text string, ts []term) string {
	positive := false
	for _, t := range ts {
		if !t.Negative {
			positive = true
			break
		}
	}
	if !positive {
		return displayInline(text)
	}
	// Only the excerpt is displayed; keep the full message in hit.Text.
	if strings.IndexByte(text, '\x1b') < 0 {
		for _, t := range ts {
			if t.Negative {
				continue
			}
			word := strings.ToLower(t.Word)
			at := strings.Index(strings.ToLower(text[:min(len(text), 4096)]), word)
			if at < 0 {
				at = strings.Index(strings.ToLower(text), word)
			}
			if at < 0 || at >= len(text) {
				continue
			}
			from, end := max(0, at-256), min(len(text), at+2048)
			for from > 0 && !utf8.RuneStart(text[from]) {
				from--
			}
			for end < len(text) && !utf8.RuneStart(text[end]) {
				end--
			}
			part := displayInline(text[from:end])
			if pos := strings.Index(strings.ToLower(part), word); pos >= 0 {
				s := snippetAt(part, pos)
				if from > 0 && !strings.HasPrefix(s, "…") {
					s = "…" + s
				}
				return clip(s, 320)
			}
		}
	}
	text = displayInline(text)
	for _, t := range ts {
		if t.Negative {
			continue
		}
		if at := strings.Index(strings.ToLower(text), strings.ToLower(t.Word)); at >= 0 {
			return clip(snippetAt(text, at), 320)
		}
		r := []rune(text)
		if found := positions(r, t.Word); len(found) > 0 {
			return clip(snippetAt(text, len(string(r[:found[0]]))), 320)
		}
	}
	return clip(text, 320)
}
func snippetAt(text string, at int) string {
	start := at
	for cells := 0; start > 0 && cells < 12; {
		r, n := utf8.DecodeLastRuneInString(text[:start])
		start -= n
		cells += displayWidth(string(r))
	}
	if start > 0 && start < len(text) {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		cur, _ := utf8.DecodeRuneInString(text[start:])
		if unicode.IsLetter(prev) && !isCJK(cur) {
			for start > 0 {
				r, n := utf8.DecodeLastRuneInString(text[:start])
				if unicode.IsSpace(r) || isCJK(r) {
					break
				}
				start -= n
			}
		}
	}
	if start > 0 {
		return "…" + text[start:]
	}
	return text
}
func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
func jsonLines(rows []hit) error {
	enc := json.NewEncoder(output)
	enc.SetEscapeHTML(false)
	for _, r := range rows {
		if e := enc.Encode(r); e != nil {
			return e
		}
	}
	return nil
}
