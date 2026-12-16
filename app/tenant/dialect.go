package tenant

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// GORM uses backticks and anonymous parameters on MySQL and SQLite. Keep
// literals intact and number parameters before the AST can reorder them.
var sqlToken = regexp.MustCompile("(?is)'(?:''|[^'])*'|\x60(?:\x60\x60|[^\x60])*\x60|\"(?:\"\"|[^\"])*\"|--[^\\n]*|/\\*.*?\\*/|\\$[0-9]+|[a-z_][a-z_0-9]*|.")
var duplicateAssignment = regexp.MustCompile("(?i)^\\s*(`?[a-z_][a-z0-9_]*`?)\\s*=\\s*(VALUES\\(`?[a-z_][a-z0-9_]*`?\\)|\\?|[0-9]+|true|false|null|current_timestamp|`[a-z_][a-z0-9_]*`)\\s*$")

const duplicatePrefix = "ON DUPLICATE KEY UPDATE "

func (r *Rewriter) rewriteAnonymous(ctx context.Context, query string, args []any) (string, []any, error) {
	var normalized strings.Builder
	var tail string
	n := 0
	quoted := make(map[string]bool)
	for _, pos := range sqlToken.FindAllStringIndex(query, -1) {
		token := query[pos[0]:pos[1]]
		if r.dialect == "mysql" && strings.EqualFold(token, "on") && isDuplicateUpdate(query[pos[0]:]) {
			tail = query[pos[0]+len(duplicatePrefix):]
			if strings.TrimSpace(tail) == "" {
				return "", nil, fmt.Errorf("%w: empty duplicate key update", ErrUnsupportedSQL)
			}
			break
		}
		switch token[0] {
		case '`':
			if len(token) < 2 {
				return "", nil, fmt.Errorf("%w: unterminated identifier", ErrUnsupportedSQL)
			}
			name := strings.ReplaceAll(token[1:len(token)-1], "``", "`")
			quoted[name] = true
			token = "\"" + strings.ReplaceAll(name, "\"", "\"\"") + "\""
		case '?':
			n++
			token = "$" + strconv.Itoa(n)
		case '$':
			return "", nil, fmt.Errorf("%w: expected anonymous parameters", ErrUnsupportedSQL)
		}
		normalized.WriteString(token)
	}
	if n > len(args) || tail == "" && n != len(args) {
		return "", nil, fmt.Errorf("%w: parameter count mismatch", ErrUnsupportedSQL)
	}
	sql, params, target, err := r.rewriteSQL(ctx, normalized.String(), args[:n])
	if err != nil {
		return "", nil, err
	}
	var out strings.Builder
	bound := make([]any, 0, len(params))
	for _, token := range sqlToken.FindAllString(sql, -1) {
		switch {
		case token[0] == '$':
			index, err := strconv.Atoi(token[1:])
			if err != nil || index < 1 || index > len(params) {
				return "", nil, fmt.Errorf("%w: invalid parameter", ErrUnsupportedSQL)
			}
			bound = append(bound, params[index-1])
			token = "?"
		case token[0] == '"' && len(token) >= 2:
			token = backtick(strings.ReplaceAll(token[1:len(token)-1], "\"\"", "\""))
		case quoted[token]:
			token = backtick(token)
		}
		out.WriteString(token)
	}
	if tail != "" {
		if target == "" || strings.Count(tail, "?") != len(args)-n {
			return "", nil, fmt.Errorf("%w: invalid duplicate key update", ErrUnsupportedSQL)
		}
		suffix, err := mysqlDuplicateUpdate(tail, r.IsOwnedTable(target))
		if err != nil {
			return "", nil, err
		}
		out.WriteString(suffix)
		bound = append(bound, args[n:]...)
	}
	return out.String(), bound, nil
}

func isDuplicateUpdate(sql string) bool {
	return len(sql) >= len(duplicatePrefix) && strings.EqualFold(sql[:len(duplicatePrefix)], duplicatePrefix)
}

func backtick(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// MySQL lacks an upsert WHERE clause. Guard every generated assignment
// individually and accept only the simple assignments emitted by GORM.
func mysqlDuplicateUpdate(tail string, owned bool) (string, error) {
	assignments := strings.Split(tail, ",")
	for i, assignment := range assignments {
		parts := duplicateAssignment.FindStringSubmatch(assignment)
		if parts == nil || strings.EqualFold(strings.Trim(parts[1], "`"), tenantColumn) {
			return "", fmt.Errorf("%w: unsupported duplicate key assignment", ErrUnsupportedSQL)
		}
		if owned {
			assignments[i] = parts[1] + "=IF(`tenant_id`=VALUES(`tenant_id`)," + parts[2] + "," + parts[1] + ")"
		}
	}
	return " " + duplicatePrefix + strings.Join(assignments, ","), nil
}
