package ide

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRepoBaseNameTrailingSlash(t *testing.T) {
	tests := map[string]string{
		"https://github.com/foo/bar":      "bar",
		"https://github.com/foo/bar.git":  "bar",
		"https://github.com/foo/bar/":     "bar",
		"https://github.com/foo/bar.git/": "bar",
		"https://github.com/foo/bar//":    "bar",
		"git@github.com:foo/bar.git":      "bar",
		"git@github.com:bar":              "bar",
	}
	for in, want := range tests {
		assert.Equal(t, want, repoBaseName(in), in)
	}

	repo := repoSpec{url: "https://github.com/foo/bar/"}
	assert.Equal(t, "/home/laborant/bar", repo.cloneTarget("/home/laborant"))
}
