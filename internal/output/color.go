package output

import "os"

// UseColor reports whether colored stdout output is appropriate.
func UseColor(path string) bool {
	if _, present := os.LookupEnv("NO_COLOR"); present || (path != "" && path != "-") {
		return false
	}
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
