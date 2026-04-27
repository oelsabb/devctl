package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
)

var (
	Green  = color.New(color.FgGreen).SprintFunc()
	Red    = color.New(color.FgRed).SprintFunc()
	Yellow = color.New(color.FgYellow).SprintFunc()
	Cyan   = color.New(color.FgCyan).SprintFunc()
	Bold   = color.New(color.Bold).SprintFunc()
	Dim    = color.New(color.Faint).SprintFunc()
)

func Info(format string, args ...any) {
	fmt.Printf("  "+format+"\n", args...)
}

func Success(format string, args ...any) {
	fmt.Printf("  %s "+format+"\n", append([]any{Green("✓")}, args...)...)
}

func Warn(format string, args ...any) {
	fmt.Printf("  %s "+format+"\n", append([]any{Yellow("!")}, args...)...)
}

func Error(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "  %s "+format+"\n", append([]any{Red("✗")}, args...)...)
}

func Fatal(format string, args ...any) {
	Error(format, args...)
	os.Exit(1)
}

func Header(title string) {
	fmt.Printf("\n%s\n", Bold(title))
}

// Confirm asks the user a yes/no question and returns true if they answer yes.
func Confirm(question string) bool {
	fmt.Printf("  %s %s [y/N] ", Yellow("?"), question)
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes"
}

// Prompt asks for a string value with an optional default.
func Prompt(question, defaultVal string) string {
	if defaultVal != "" {
		fmt.Printf("  %s (default: %s): ", question, Dim(defaultVal))
	} else {
		fmt.Printf("  %s: ", question)
	}
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return defaultVal
	}
	return answer
}

// StatusIcon returns a colored status symbol.
func StatusIcon(status string) string {
	switch status {
	case "running":
		return Green("●")
	case "stopped":
		return Dim("○")
	case "unhealthy":
		return Red("●")
	case "starting":
		return Yellow("◐")
	default:
		return Dim("?")
	}
}

// CostWarning prints a warning for cost-sensitive services.
func CostWarning(name string) {
	fmt.Printf("\n  %s Service %s may incur charges while running.\n",
		Yellow("⚠ WARNING:"), Bold(name))
}
