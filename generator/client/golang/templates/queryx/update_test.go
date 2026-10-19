package queryx

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewUpdate(t *testing.T) {
	s := NewUpdate().Table("users").Columns("name", "email").Values("test", "test@example.com")

	// where clause is required
	require.Panics(t, func() { s.ToSQL() })

	sql, args := s.Where(NewClause("id = ?", []interface{}{1})).ToSQL()
	require.Equal(t, "UPDATE users SET name = ?, email = ? WHERE id = ?", sql)
	require.Equal(t, []interface{}{"test", "test@example.com", 1}, args)
}
