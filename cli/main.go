package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"unicode/utf8"
)

const usage = "expected read --input <path|-> [--delimiter auto|comma|semicolon|tab|pipe|CHAR] " +
	"[--encoding utf-8|windows-1252] [--require NAME]... [--skip-lines N] [--null TOKEN] " +
	"[--max-bytes N] [--no-header] [--keep-ragged] [--lenient], or --version"

func invalid(message string) *failure {
	return &failure{Code: "invalid_arguments", Message: message, exit: 2}
}

func run(args []string, stdin io.Reader) (*result, *failure) {
	if len(args) == 0 || args[0] != "read" {
		return nil, invalid(usage)
	}
	o := options{encoding: "utf-8"}
	input, maxBytes := "", 64<<20
	for i := 1; i < len(args); i++ {
		name := args[i]
		switch name {
		case "--no-header":
			o.noHeader = true
			continue
		case "--keep-ragged":
			o.keepRagged = true
			continue
		case "--lenient":
			o.lenient = true
			continue
		}
		if i+1 >= len(args) {
			return nil, invalid(usage)
		}
		i++
		value := args[i]
		if !utf8.ValidString(value) {
			return nil, invalid("arguments must be UTF-8")
		}
		switch name {
		case "--input":
			input = value
		case "--delimiter":
			named := map[string]byte{"auto": 0, "comma": ',', "semicolon": ';', "tab": '\t', "pipe": '|'}
			delim, known := named[value]
			if !known {
				if len(value) != 1 || value[0] >= utf8.RuneSelf || value == "\"" || value == "\r" || value == "\n" || value == "\x00" {
					return nil, invalid("delimiter must be one ASCII character other than quote, CR or LF")
				}
				delim = value[0]
			}
			o.delimiter = delim
		case "--encoding":
			if value != "utf-8" && value != "windows-1252" {
				return nil, invalid("unsupported encoding: " + value)
			}
			o.encoding = value
		case "--require":
			o.require = append(o.require, value)
		case "--null":
			o.null = &value
		case "--skip-lines", "--max-bytes":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n > 1<<30 {
				return nil, invalid(name + " must be a non-negative integer")
			}
			if name == "--skip-lines" {
				o.skipLines = n
			} else {
				maxBytes = n
			}
		default:
			return nil, invalid("unknown option: " + name)
		}
	}
	if input == "" || (o.noHeader && len(o.require) > 0) {
		return nil, invalid(usage)
	}
	source := stdin
	if input != "-" {
		file, err := os.Open(input)
		if err != nil {
			return nil, &failure{Code: "io", Message: err.Error(), exit: 3}
		}
		defer file.Close()
		source = file
	}
	data, err := io.ReadAll(io.LimitReader(source, int64(maxBytes)+1))
	if err != nil {
		return nil, &failure{Code: "io", Message: err.Error(), exit: 3}
	}
	if len(data) > maxBytes {
		return nil, &failure{Code: "resource_limit", Message: "input exceeds --max-bytes", exit: 6}
	}
	return parse(data, o)
}

func write(to io.Writer, value any) error {
	encoder := json.NewEncoder(to) // one line, LF terminated
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println(`{"protocol":1,"version":"21.0.2"}`)
		return
	}
	out, problem := run(args, os.Stdin)
	if problem != nil {
		write(os.Stderr, struct {
			Protocol int      `json:"protocol"`
			Error    *failure `json:"error"`
		}{1, problem})
		os.Exit(problem.exit)
	}
	if err := write(os.Stdout, out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
}
