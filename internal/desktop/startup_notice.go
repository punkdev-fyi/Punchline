package desktop

import "strings"

// notificationTextLimit is the longest text a Windows notification shows. It
// cuts anything longer without saying so.
const notificationTextLimit = 255

// startupNotice is the one notification shown at start, or an empty title when
// there is nothing to report. Two notifications in a row could replace one
// another, so a hotkey problem and settings problems share one, each shortened
// so that neither pushes the other out. The log holds both in full.
func startupNotice(hotkeyProblem error, settingsProblems []string) (title, text string) {
	settingsText := strings.Join(settingsProblems, "\n")
	switch {
	case hotkeyProblem != nil && settingsText != "":
		const halfOfText = (notificationTextLimit - 1) / 2 // less the line break
		return "Hotkey and settings problems",
			truncate(hotkeyProblem.Error(), halfOfText) + "\n" + truncate(settingsText, halfOfText)
	case hotkeyProblem != nil:
		return "Hotkey problem", hotkeyProblem.Error()
	case settingsText != "":
		return "Settings", settingsText
	}
	return "", ""
}
