package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// Writer handles formatted output
type Writer struct {
	out       io.Writer
	noColor   bool
	jsonMode  bool
	quietMode bool
}

// NewWriter creates a new output writer
func NewWriter(noColor, jsonMode, quietMode bool) *Writer {
	return &Writer{
		out:       os.Stdout,
		noColor:   noColor,
		jsonMode:  jsonMode,
		quietMode: quietMode,
	}
}

// SetOutput sets the output destination (useful for testing)
func (w *Writer) SetOutput(out io.Writer) {
	w.out = out
}

// ANSI color codes
const (
	Reset     = "\033[0m"
	Bold      = "\033[1m"
	Dim       = "\033[2m"
	Red       = "\033[31m"
	Green     = "\033[32m"
	Yellow    = "\033[33m"
	Blue      = "\033[34m"
	Magenta   = "\033[35m"
	Cyan      = "\033[36m"
	White     = "\033[37m"
	BoldGreen = "\033[1;32m"
	BoldRed   = "\033[1;31m"
	BoldBlue  = "\033[1;34m"
)

// color applies color if not disabled
func (w *Writer) color(color, text string) string {
	if w.noColor || w.jsonMode {
		return text
	}
	return color + text + Reset
}

// Print writes a line to output
func (w *Writer) Print(format string, args ...interface{}) {
	if w.quietMode {
		return
	}
	fmt.Fprintf(w.out, format, args...)
}

// Println writes a line to output with newline
func (w *Writer) Println(format string, args ...interface{}) {
	if w.quietMode {
		return
	}
	fmt.Fprintf(w.out, format+"\n", args...)
}

// Success prints a success message
func (w *Writer) Success(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	w.Println("%s %s", w.color(Green, "✓"), msg)
}

// Error prints an error message
func (w *Writer) Error(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(os.Stderr, "%s %s\n", w.color(Red, "✗"), msg)
}

// Warning prints a warning message
func (w *Writer) Warning(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	w.Println("%s %s", w.color(Yellow, "!"), msg)
}

// Info prints an info message
func (w *Writer) Info(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	w.Println("%s %s", w.color(Blue, "ℹ"), msg)
}

// Header prints a header/title
func (w *Writer) Header(text string) {
	w.Println(w.color(Bold, text))
}

// Dim prints dimmed text
func (w *Writer) Dim(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	w.Println(w.color(Dim, msg))
}

// JSON outputs data as JSON
func (w *Writer) JSON(data interface{}) error {
	enc := json.NewEncoder(w.out)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

// Table represents a simple table for output
type Table struct {
	headers []string
	rows    [][]string
	writer  *Writer
}

// NewTable creates a new table
func (w *Writer) NewTable(headers ...string) *Table {
	return &Table{
		headers: headers,
		rows:    [][]string{},
		writer:  w,
	}
}

// AddRow adds a row to the table
func (t *Table) AddRow(values ...string) {
	t.rows = append(t.rows, values)
}

// Render outputs the table
func (t *Table) Render() {
	if t.writer.jsonMode {
		// Output as JSON array of objects
		data := make([]map[string]string, len(t.rows))
		for i, row := range t.rows {
			data[i] = make(map[string]string)
			for j, header := range t.headers {
				if j < len(row) {
					data[i][header] = row[j]
				}
			}
		}
		t.writer.JSON(data)
		return
	}

	if t.writer.quietMode {
		return
	}

	// Calculate column widths
	widths := make([]int, len(t.headers))
	for i, h := range t.headers {
		widths[i] = len(h)
	}
	for _, row := range t.rows {
		for i, cell := range row {
			if i < len(widths) && len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}

	// Print header
	headerLine := ""
	for i, h := range t.headers {
		if i > 0 {
			headerLine += "  "
		}
		headerLine += t.writer.color(Bold, padRight(h, widths[i]))
	}
	fmt.Fprintln(t.writer.out, headerLine)

	// Print separator
	sepLine := ""
	for i, w := range widths {
		if i > 0 {
			sepLine += "  "
		}
		sepLine += strings.Repeat("-", w)
	}
	fmt.Fprintln(t.writer.out, t.writer.color(Dim, sepLine))

	// Print rows
	for _, row := range t.rows {
		rowLine := ""
		for i := range widths {
			if i > 0 {
				rowLine += "  "
			}
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			rowLine += padRight(cell, widths[i])
		}
		fmt.Fprintln(t.writer.out, rowLine)
	}
}

// padRight pads a string to the given width
func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

// StatusIndicator returns a colored status indicator
func (w *Writer) StatusIndicator(status string) string {
	switch status {
	case "main":
		return w.color(Cyan, "main")
	case "configured":
		return w.color(Green, "configured")
	case "unconfigured":
		return w.color(Yellow, "unconfigured")
	case "stale":
		return w.color(Red, "stale")
	default:
		return status
	}
}
