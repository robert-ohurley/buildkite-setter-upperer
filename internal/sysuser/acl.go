package sysuser

// Well-known SIDs, used instead of names because group names are localized.
const (
	sidAdministrators = "*S-1-5-32-544"
	sidSystem         = "*S-1-5-18"
)

// ACLCommands returns icacls argument lists that lock root down to
// Administrators and SYSTEM, give user read on everything under it, and modify
// on writableDirs and writableFiles.
func ACLCommands(root, user string, writableDirs, writableFiles []string) [][]string {
	cmds := [][]string{{root, "/inheritance:r",
		"/grant:r", sidAdministrators + ":(OI)(CI)F",
		"/grant:r", sidSystem + ":(OI)(CI)F",
		"/grant:r", user + ":(OI)(CI)RX"}}
	for _, d := range writableDirs {
		cmds = append(cmds, []string{d, "/grant:r", user + ":(OI)(CI)M"})
	}
	for _, f := range writableFiles {
		cmds = append(cmds, []string{f, "/grant:r", user + ":M"})
	}
	return cmds
}
