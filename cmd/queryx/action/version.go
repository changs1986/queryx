package action

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

var Version = "0.2.14" + getCommitSHA()

func getCommitSHA() string {
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return "-" + strings.TrimSpace(string(out))
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Prints current version",
	Run: func(cmd *cobra.Command, args []string) {
		RootCmd.Println(fmt.Sprintf("queryx %s", Version))
	},
}
