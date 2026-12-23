package console

import (
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/stretchr/testify/require"
)

func TestWrapWords(t *testing.T) {
	require.Equal(t,
		[]string{"Which database should", "the new service use?"},
		WrapWords("Which database should the new service use?", 21))
	require.Equal(t, []string{"one", "", "two"}, WrapWords("one\n\ntwo", 10))
	require.Equal(t, []string{"abcde", "fghij", "k"}, WrapWords("abcdefghijk", 5), "an over-wide word splits")

	for _, line := range WrapWords("数据库应该用哪一个 really-long-identifier-name here", 8) {
		require.LessOrEqual(t, runewidth.StringWidth(line), 8, line)
	}
}
