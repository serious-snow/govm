package cmd

import "fmt"

func (a *application) Println(args ...any) { _, _ = fmt.Fprintln(a.stdout, args...) }
func (a *application) ErrorLn(args ...any) { _, _ = fmt.Fprintln(a.stderr, args...) }

func (a *application) Printf(format string, args ...any) {
	_, _ = fmt.Fprintf(a.stdout, format, args...)
}

func (a *application) Errorf(format string, args ...any) {
	_, _ = fmt.Fprintf(a.stderr, format, args...)
}
