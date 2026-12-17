package variables

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type Environment struct {
	ID   string
	Name string
}

type Variable struct {
	Key    string
	Values map[string]string
}

type Screen struct {
	window fyne.Window
	onBack func()

	content *fyne.Container

	environments []Environment
	variables    []Variable
	selected     []string
	visible      map[string]bool
}

func NewScreenWithEnvironments(
	window fyne.Window,
	environments []Environment,
	onBack func(),
) *Screen {
	return &Screen{
		window:  window,
		onBack:  onBack,
		content: container.NewMax(),

		// Dummy data.
		environments: []Environment{
			{ID: "development", Name: "Development"},
			{ID: "staging", Name: "Staging"},
			{ID: "production", Name: "Production"},
		},

		variables: []Variable{
			{
				Key: "APP_ENV",
				Values: map[string]string{
					"development": "development",
					"staging":     "staging",
					"production":  "production",
				},
			},
			{
				Key: "DB_HOST",
				Values: map[string]string{
					"development": "localhost",
					"staging":     "staging-db.internal",
					"production":  "production-db.internal",
				},
			},
			{
				Key: "DB_PASSWORD",
				Values: map[string]string{
					"development": "dev-secret",
					"staging":     "staging-secret",
					"production":  "production-secret",
				},
			},
			{
				Key: "API_KEY",
				Values: map[string]string{
					"development": "dev-api-key",
					"staging":     "staging-api-key",
					"production":  "production-api-key",
				},
			},
		},

		visible: make(map[string]bool),
	}
}

func (s *Screen) Content() fyne.CanvasObject {
	return s.content
}

func (s *Screen) Show() {
	s.showEnvironmentPicker()
}

func (s *Screen) showEnvironmentPicker() {
	selected := make(map[string]bool)

	for _, id := range s.selected {
		selected[id] = true
	}

	checks := make(map[string]*widget.Check)

	list := container.NewVBox()

	countLabel := widget.NewLabel("0 of 2 environments selected")

	updateSelection := func() {
		count := 0

		for _, checked := range selected {
			if checked {
				count++
			}
		}

		for id, check := range checks {
			if !selected[id] && count >= 2 {
				check.Disabled()
			} else {
				check.Enable()
			}
			check.Refresh()
		}

		countLabel.SetText(
			fmt.Sprintf("%d of 2 environments selected", count),
		)
	}

	for _, env := range s.environments {
		env := env

		check := widget.NewCheck(env.Name, nil)
		check.SetChecked(selected[env.ID])

		check.OnChanged = func(checked bool) {
			selected[env.ID] = checked
			updateSelection()
		}

		checks[env.ID] = check
		list.Add(check)
	}

	updateSelection()

	description := widget.NewLabel(
		"Select one or two environments to view their variables.",
	)
	description.Wrapping = fyne.TextWrapWord

	content := container.NewVBox(
		description,
		list,
		countLabel,
	)

	dialog.ShowCustomConfirm(
		"Select Environments",
		"Continue",
		"Cancel",
		content,
		func(ok bool) {
			if !ok {
				if len(s.selected) == 0 && s.onBack != nil {
					s.onBack()
				}
				return
			}

			s.selected = nil

			for _, env := range s.environments {
				if selected[env.ID] {
					s.selected = append(s.selected, env.ID)
				}
			}

			if len(s.selected) == 0 {
				dialog.ShowInformation(
					"Select Environments",
					"Select at least one environment.",
					s.window,
				)
				s.showEnvironmentPicker()
				return
			}

			s.showVariables()
		},
		s.window,
	)
}

func (s *Screen) showVariables() {
	headers := []fyne.CanvasObject{
		widget.NewLabelWithStyle(
			"Variable",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
	}

	for _, id := range s.selected {
		headers = append(headers,
			widget.NewLabelWithStyle(
				s.environmentName(id),
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
		)
	}

	rows := container.NewVBox(
		container.NewGridWithColumns(len(headers), headers...),
		widget.NewSeparator(),
	)

	for _, variable := range s.variables {
		variable := variable

		cells := []fyne.CanvasObject{
			widget.NewLabelWithStyle(
				variable.Key,
				fyne.TextAlignLeading,
				fyne.TextStyle{Bold: true},
			),
		}

		for _, id := range s.selected {
			id := id
			value := variable.Values[id]
			key := variable.Key + ":" + id

			valueLabel := widget.NewLabel(
				s.displayValue(key, value),
			)
			valueLabel.Truncation = fyne.TextTruncateEllipsis

			toggle := widget.NewButtonWithIcon(
				"",
				theme.VisibilityIcon(),
				func() {
					s.visible[key] = !s.visible[key]
					valueLabel.SetText(
						s.displayValue(key, value),
					)
				},
			)
			toggle.Importance = widget.LowImportance

			valueCell := container.NewBorder(
				nil,
				nil,
				nil,
				toggle,
				valueLabel,
			)

			cells = append(cells, valueCell)
		}

		rows.Add(
			container.NewGridWithColumns(len(cells), cells...),
		)
		rows.Add(widget.NewSeparator())
	}

	backButton := widget.NewButtonWithIcon(
		"",
		theme.NavigateBackIcon(),
		func() {
			if s.onBack != nil {
				s.onBack()
			}
		},
	)

	title := widget.NewLabelWithStyle(
		"Variables",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	changeButton := widget.NewButton(
		"Change Environments",
		s.showEnvironmentPicker,
	)

	header := container.NewBorder(
		nil,
		nil,
		container.NewHBox(backButton, title),
		changeButton,
	)

	selectedLabel := widget.NewLabel(s.selectedEnvironmentNames())

	table := container.NewVScroll(rows)

	body := container.NewBorder(
		header,
		nil,
		nil,
		nil,
		container.NewBorder(
			selectedLabel,
			nil,
			nil,
			nil,
			table,
		),
	)

	s.content.Objects = []fyne.CanvasObject{body}
	s.content.Refresh()
}

func (s *Screen) displayValue(key, value string) string {
	if !s.visible[key] {
		return "••••••••"
	}

	return value
}

func (s *Screen) environmentName(id string) string {
	for _, env := range s.environments {
		if env.ID == id {
			return env.Name
		}
	}

	return id
}

func (s *Screen) selectedEnvironmentNames() string {
	names := make([]string, 0, len(s.selected))

	for _, id := range s.selected {
		names = append(names, s.environmentName(id))
	}

	result := ""
	for i, name := range names {
		if i > 0 {
			result += " · "
		}
		result += name
	}

	return result
}
