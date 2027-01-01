package app

import (
	"bufio"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

func ParseServerPropertiesFile(srvPropsPath string) (map[string]string, error) {
	file, err := os.Open(srvPropsPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return ParseServerProperties(bufio.NewScanner(file)), nil
}

func ParseServerPropertiesString(content string) map[string]string {
	return ParseServerProperties(bufio.NewScanner(strings.NewReader(content)))
}

func ParseServerProperties(scanner *bufio.Scanner) map[string]string {
	props := make(map[string]string)
	for scanner.Scan() {
		if key, value, ok := parseProperty(scanner.Text()); ok {
			props[key] = value
		}
	}
	return props
}

// parseProperty reads one "key=value" line; ok is false for comments and blank lines.
func parseProperty(line string) (key, value string, ok bool) {
	line = strings.TrimLeft(line, " \t")
	if line == "" || line[0] == '#' || line[0] == '!' {
		return "", "", false
	}
	key, value, _ = strings.Cut(line, "=")
	return strings.TrimSpace(key), unescapeProperty(strings.TrimLeft(value, " \t")), true
}

// Java writes these characters with a backslash in front of them.
var propertyEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`,
	"=", `\=`, ":", `\:`, "#", `\#`, "!", `\!`)

func formatProperty(key, value string) string {
	value = propertyEscaper.Replace(value)
	if strings.HasPrefix(value, " ") {
		value = `\` + value
	}
	return key + "=" + value
}

func unescapeProperty(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out []rune
	in := []rune(s)
	for i := 0; i < len(in); i++ {
		if in[i] != '\\' || i == len(in)-1 {
			out = append(out, in[i])
			continue
		}
		i++
		switch in[i] {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			if i+4 < len(in) {
				if code, err := strconv.ParseUint(string(in[i+1:i+5]), 16, 16); err == nil {
					r := rune(code)
					i += 4
					// Characters such as emojis are written as two \u codes.
					if n := len(out); n > 0 && utf16.IsSurrogate(out[n-1]) && utf16.IsSurrogate(r) {
						out[n-1] = utf16.DecodeRune(out[n-1], r)
					} else {
						out = append(out, r)
					}
					continue
				}
			}
			out = append(out, 'u')
		default:
			out = append(out, in[i])
		}
	}
	return string(out)
}

// SaveServerPropertiesFile writes a whole new file.
func SaveServerPropertiesFile(props map[string]string, path string) error {
	return writeLines(path, newPropertyLines(props))
}

// UpdateServerPropertiesFile changes some properties and keeps the other lines as they are.
func UpdateServerPropertiesFile(path string, changes map[string]string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	missing := make(map[string]string, len(changes))
	for k, v := range changes {
		missing[k] = v
	}
	lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	for i, line := range lines {
		key, _, ok := parseProperty(line)
		if !ok {
			continue
		}
		if value, changed := changes[key]; changed {
			lines[i] = formatProperty(key, value)
			delete(missing, key)
		}
	}
	return writeLines(path, append(lines, newPropertyLines(missing)...))
}

func newPropertyLines(props map[string]string) []string {
	var lines []string
	for k, v := range props {
		lines = append(lines, formatProperty(k, v))
	}
	sort.Strings(lines)
	return lines
}

func writeLines(path string, lines []string) error {
	tmp := path + ".part"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
