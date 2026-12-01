package ide

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLaunchArgs(t *testing.T) {
	const (
		user    = "laborant"
		host    = "127.0.0.1"
		port    = "2222"
		workDir = "/home/laborant/project"
	)

	tests := []struct {
		name string
		ide  string
		want []string
	}{
		{
			name: "zed uses a positional ssh URI",
			ide:  Zed,
			want: []string{"ssh://laborant@127.0.0.1:2222/home/laborant/project"},
		},
		{
			name: "vscode uses --folder-uri",
			ide:  VSCode,
			want: []string{
				"--folder-uri",
				"vscode-remote://ssh-remote+laborant@127.0.0.1:2222/home/laborant/project",
			},
		},
		{
			name: "cursor falls into the vscode family",
			ide:  Cursor,
			want: []string{
				"--folder-uri",
				"vscode-remote://ssh-remote+laborant@127.0.0.1:2222/home/laborant/project",
			},
		},
		{
			name: "jetbrains uses a Toolbox universal link",
			ide:  JetBrains,
			want: []string{
				"jetbrains://gateway/ssh/environment?h=127.0.0.1&launchIde=true&p=2222&projectHint=%2Fhome%2Flaborant%2Fproject&u=laborant",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := LaunchArgs(tt.ide, user, host, port, workDir)
			assert.Equal(t, tt.want, got)
		})
	}
}
