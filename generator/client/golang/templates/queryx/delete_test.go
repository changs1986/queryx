package queryx

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewDelete(t *testing.T) {
	s := NewDelete().From("users")

	// where clause is required
	require.Panics(t, func() { s.ToSQL() })

	sql, args := s.Where(NewClause("id = ?", []interface{}{1})).ToSQL()
	require.Equal(t, "DELETE FROM users WHERE id = ?", sql)
	require.Equal(t, []interface{}{1}, args)
}
