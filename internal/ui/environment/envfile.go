package environment

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
)

func (s *Screen) importEnv(environmentID string) {
	fileDialog := dialog.NewFileOpen(
		func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, s.window)
				return
			}

			if reader == nil {
				return
			}

			defer reader.Close()

			data, err := io.ReadAll(reader)
			if err != nil {
				dialog.ShowError(err, s.window)
				return
			}

			values, err := parseEnvFile(string(data))
			if err != nil {
				dialog.ShowError(err, s.window)
				return
			}

			if len(values) == 0 {
				dialog.ShowInformation(
					"Import Environment",
					"No variables found in the selected file.",
					s.window,
				)
				return
			}

			s.importEnvValues(environmentID, values)

			dialog.ShowInformation(
				"Import Environment",
				fmt.Sprintf(
					"%d variable(s) imported into %s. Save changes to apply them.",
					len(values),
					s.environmentName(environmentID),
				),
				s.window,
			)
		},
		s.window,
	)

	fileDialog.SetFilter(
		storage.NewExtensionFileFilter([]string{".env"}),
	)
	fileDialog.Show()
}

func (s *Screen) importEnvValues(
	environmentID string,
	values map[string]string,
) {
	for name, value := range values {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		var existing *variableRow

		for _, row := range s.rows {
			if row.isNew || isDeleted(row.item) {
				continue
			}

			if strings.TrimSpace(row.keyEntry.Text) == name {
				existing = row
				break
			}
		}

		if existing != nil {
			s.setSecretValue(&existing.item, environmentID, value)

			if entry := existing.valueEntry[environmentID]; entry != nil {
				entry.SetText(value)
			}

			continue
		}

		item := newLocalItem()
		row := s.newRow(item, false)
		row.keyEntry.SetText(name)

		s.setSecretValue(&row.item, environmentID, value)

		if entry := row.valueEntry[environmentID]; entry != nil {
			entry.SetText(value)
		}

		newRows := make([]*variableRow, 0, len(s.rows)+1)

		for _, current := range s.rows {
			if !current.isNew {
				newRows = append(newRows, current)
			}
		}

		newRows = append(newRows, row)
		newRows = append(
			newRows,
			s.newRow(newLocalItem(), true),
		)

		s.rows = newRows
	}

	s.markDirty()
	s.buildTable()
}

func (s *Screen) exportEnv(environmentID string) {
	content := s.buildEnvFile(environmentID)

	fileDialog := dialog.NewFileSave(
		func(writer fyne.URIWriteCloser, err error) {
			if err != nil {
				dialog.ShowError(err, s.window)
				return
			}

			if writer == nil {
				return
			}

			defer writer.Close()

			if _, err := io.WriteString(writer, content); err != nil {
				dialog.ShowError(err, s.window)
				return
			}

			dialog.ShowInformation(
				"Export Environment",
				"Environment exported successfully.",
				s.window,
			)
		},
		s.window,
	)

	fileDialog.SetFileName(".env")
	fileDialog.SetFilter(
		storage.NewExtensionFileFilter([]string{".env"}),
	)
	fileDialog.Show()
}

func (s *Screen) buildEnvFile(environmentID string) string {
	var builder strings.Builder

	for _, row := range s.rows {
		if isDeleted(row.item) {
			continue
		}

		name := strings.TrimSpace(row.keyEntry.Text)
		if name == "" {
			continue
		}

		value := s.secretValue(row.item, environmentID)

		if entry := row.valueEntry[environmentID]; entry != nil {
			value = entry.Text
		}

		builder.WriteString(name)
		builder.WriteByte('=')
		builder.WriteString(encodeEnvValue(value))
		builder.WriteByte('\n')
	}

	return builder.String()
}

func encodeEnvValue(value string) string {
	if value == "" {
		return `""`
	}

	if strings.ContainsAny(value, " \t#'\"\\\n\r") ||
		strings.HasPrefix(value, "=") {
		return strconv.Quote(value)
	}

	return value
}

func parseEnvFile(content string) (map[string]string, error) {
	values := make(map[string]string)

	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 4096), 1024*1024)

	lineNumber := 0

	for scanner.Scan() {
		lineNumber++

		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))

		key, rawValue, found := strings.Cut(line, "=")
		if !found {
			return nil, fmt.Errorf(
				"invalid .env syntax at line %d: missing '='",
				lineNumber,
			)
		}

		key = strings.TrimSpace(key)
		rawValue = strings.TrimSpace(rawValue)

		if !isValidEnvKey(key) {
			return nil, fmt.Errorf(
				"invalid variable name at line %d: %s",
				lineNumber,
				key,
			)
		}

		value, err := parseEnvValue(rawValue)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid value at line %d: %w",
				lineNumber,
				err,
			)
		}

		values[key] = value
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return values, nil
}

func isValidEnvKey(key string) bool {
	if key == "" {
		return false
	}

	for i, char := range key {
		valid := char == '_' ||
			(char >= 'A' && char <= 'Z') ||
			(char >= 'a' && char <= 'z') ||
			(i > 0 && char >= '0' && char <= '9')

		if !valid {
			return false
		}
	}

	return true
}

func parseEnvValue(value string) (string, error) {
	if value == "" {
		return "", nil
	}

	if value[0] == '"' {
		if len(value) < 2 || value[len(value)-1] != '"' {
			return "", fmt.Errorf("unterminated double quote")
		}

		return strconv.Unquote(value)
	}

	if value[0] == '\'' {
		if len(value) < 2 || value[len(value)-1] != '\'' {
			return "", fmt.Errorf("unterminated single quote")
		}

		return value[1 : len(value)-1], nil
	}

	if index := strings.Index(value, " #"); index >= 0 {
		value = strings.TrimSpace(value[:index])
	}

	return value, nil
}
