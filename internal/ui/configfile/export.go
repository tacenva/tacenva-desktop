package configfile

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"

	"github.com/tacenva/tacenva-core/config"
	"github.com/tacenva/tacenva-core/util/keyring"
)

type SourceOfTruthFile struct {
	Address   string `json:"address"`
	SecretKey string `json:"secret_key"`
}

func ShowSaveJSON(
	window fyne.Window,
	filename string,
	data any,
	successMessage string,
) {
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		dialog.ShowError(err, window)
		return
	}

	if !strings.HasSuffix(strings.ToLower(filename), ".json") {
		filename += ".json"
	}

	fileDialog := dialog.NewFileSave(
		func(writer fyne.URIWriteCloser, err error) {
			if err != nil {
				dialog.ShowError(err, window)
				return
			}

			if writer == nil {
				return
			}
			defer writer.Close()

			if _, err := writer.Write(encoded); err != nil {
				dialog.ShowError(err, window)
				return
			}

			if successMessage == "" {
				successMessage = "JSON file saved successfully."
			}

			dialog.ShowInformation("Saved", successMessage, window)
		},
		window,
	)

	fileDialog.SetFileName(filename)
	fileDialog.SetFilter(
		storage.NewExtensionFileFilter([]string{".json"}),
	)

	fileDialog.Show()
}

func ShowSaveSourceOfTruth(
	window fyne.Window,
	fileData SourceOfTruthFile,
	identity string,
	server config.ServerConfig,
) {
	if strings.TrimSpace(fileData.Address) == "localhost" {
		if strings.TrimSpace(server.Hostname) == "" || server.Port == 0 {
			dialog.ShowError(
				fmt.Errorf("Source of Truth server configuration is unavailable"),
				window,
			)
			return
		}

		fileData.Address = fmt.Sprintf(
			"https://%s:%d",
			server.Hostname+".local",
			server.Port,
		)
	}

	timestamp := time.Now().Format("20060102_150405")

	filename := fmt.Sprintf(
		"source-of-truth_%s_%s.json",
		sanitizeFilename(identity),
		timestamp,
	)

	ShowSaveJSON(
		window,
		filename,
		fileData,
		"Source of Truth configuration saved successfully.",
	)
}

func ShowLoadSourceOfTruth(
	window fyne.Window,
	onLoad func(SourceOfTruthFile),
) {
	fileDialog := dialog.NewFileOpen(
		func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, window)
				return
			}

			if reader == nil {
				return
			}
			defer reader.Close()

			data, err := io.ReadAll(reader)
			if err != nil {
				dialog.ShowError(err, window)
				return
			}

			var fileData SourceOfTruthFile

			if err := json.Unmarshal(data, &fileData); err != nil {
				dialog.ShowError(
					fmt.Errorf("Invalid Source of Truth file: %w", err),
					window,
				)
				return
			}

			if strings.TrimSpace(fileData.Address) == "" {
				dialog.ShowError(
					fmt.Errorf("Address is missing from the file"),
					window,
				)
				return
			}

			if strings.TrimSpace(fileData.SecretKey) == "" {
				dialog.ShowError(
					fmt.Errorf("Secret key is missing from the file"),
					window,
				)
				return
			}

			if _, err := keyring.FromEncodedKey(fileData.SecretKey); err != nil {
				dialog.ShowError(
					fmt.Errorf("Invalid secret key: %w", err),
					window,
				)
				return
			}

			if onLoad != nil {
				onLoad(fileData)
			}
		},
		window,
	)

	fileDialog.SetFilter(
		storage.NewExtensionFileFilter([]string{".json"}),
	)

	fileDialog.Show()
}

func sanitizeFilename(value string) string {
	value = strings.TrimSpace(value)

	var builder strings.Builder
	lastWasSeparator := false

	for _, r := range value {
		if unicode.IsLetter(r) ||
			unicode.IsDigit(r) ||
			r == '-' ||
			r == '_' {
			builder.WriteRune(r)
			lastWasSeparator = false
			continue
		}

		if !lastWasSeparator {
			builder.WriteByte('-')
			lastWasSeparator = true
		}
	}

	result := strings.Trim(builder.String(), "-_")

	if result == "" {
		return "node"
	}

	return result
}
