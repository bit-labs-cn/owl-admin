package tenant

import (
	"fmt"
	"regexp"
	"strings"
)

var duplicateAssignment = regexp.MustCompile("(?i)^\\s*(`?[a-z_][a-z0-9_]*`?)\\s*=\\s*(VALUES\\(`?[a-z_][a-z0-9_]*`?\\)|\\?|[0-9]+|true|false|null|current_timestamp|`[a-z_][a-z0-9_]*`)\\s*$")

const duplicatePrefix = "ON DUPLICATE KEY UPDATE "

func (r *Rewriter) duplicate(target, tail string) (string, error) {
	return mysqlDuplicateUpdate(tail, r.IsOwnedTable(target))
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
