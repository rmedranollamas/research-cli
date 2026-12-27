package ui

import (
	"fmt"
	"os"
	"strings"
)

const (
	ansiReset          = "\x1b[0m"
	ansiBrightRed      = "\x1b[91m"
	ansiBrightGreen    = "\x1b[92m"
	ansiBoldBrightBlue = "\x1b[1;94m"
)

func useColor() bool {
	if _, disabled := os.LookupEnv("NO_COLOR"); disabled {
		return false
	}
	return os.Getenv("TERM") != "dumb"
}

func styleText(code, s string) string {
	if !useColor() {
		return s
	}
	return code + s + ansiReset
}

func PrintError(msg string) {
	fmt.Println(styleText(ansiBrightRed, "Error: "+msg))
}

func PrintSuccess(msg string) {
	fmt.Println(styleText(ansiBrightGreen, msg))
}

func PrintReport(report string) {
	fmt.Println("\n" + strings.Repeat("=", 40) + "\n")
	fmt.Print(report)
	if report != "" && !strings.HasSuffix(report, "\n") {
		fmt.Println()
	}
	fmt.Println("\n" + strings.Repeat("=", 40) + "\n")
}

func PrintPanel(title string, query string, model string) {
	fmt.Println(styleText(ansiBoldBrightBlue, "\n=== "+title+" ==="))
	fmt.Printf("Query: %s\n", query)
	fmt.Printf("Model: %s\n\n", model)
}
