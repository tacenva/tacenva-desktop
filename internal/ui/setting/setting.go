package setting

import (
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

type Screen struct {
	Content fyne.CanvasObject
}

func New(
	window fyne.Window,
	version string,
	onChangePassword func(
		currentPassword string,
		newPassword string,
	) error,
	onGetServerConfig func() (
		hostname string,
		port int,
		err error,
	),
	onUpdateServerConfig func(
		hostname string,
		port int,
	) error,
) *Screen {
	// Security

	currentPasswordEntry := widget.NewPasswordEntry()
	currentPasswordEntry.SetPlaceHolder("Current master password")

	newPasswordEntry := widget.NewPasswordEntry()
	newPasswordEntry.SetPlaceHolder("New master password")

	confirmPasswordEntry := widget.NewPasswordEntry()
	confirmPasswordEntry.SetPlaceHolder("Confirm new master password")

	var changePasswordButton *widget.Button

	changePasswordButton = widget.NewButton(
		"Change Password",
		func() {
			currentPassword := currentPasswordEntry.Text
			newPassword := newPasswordEntry.Text
			confirmPassword := confirmPasswordEntry.Text

			switch {
			case currentPassword == "":
				dialog.ShowInformation("Invalid Input", "Current master password is required.", window)
				return
			case newPassword == "":
				dialog.ShowInformation("Invalid Input", "New master password is required.", window)
				return
			case confirmPassword == "":
				dialog.ShowInformation("Invalid Input", "Confirm password is required.", window)
				return
			case newPassword != confirmPassword:
				dialog.ShowInformation("Invalid Input", "New password and confirmation do not match.", window)
				return
			case currentPassword == newPassword:
				dialog.ShowInformation("Invalid Input", "New password must be different from the current password.", window)
				return
			}

			runWithLoading(
				window,
				changePasswordButton,
				"Changing Password",
				func() error {
					return onChangePassword(currentPassword, newPassword)
				},
				func(err error) {
					if err != nil {
						dialog.ShowError(err, window)
						return
					}

					currentPasswordEntry.SetText("")
					newPasswordEntry.SetText("")
					confirmPasswordEntry.SetText("")

					dialog.ShowInformation(
						"Success",
						"Master password changed successfully.",
						window,
					)
				},
			)
		},
	)

	securityContent := container.NewVBox(
		widget.NewLabelWithStyle(
			"Security",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		widget.NewLabel("Manage your vault security settings."),
		widget.NewSeparator(),
		widget.NewLabelWithStyle(
			"Change Password",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		widget.NewLabel("Update the master password used to protect your vault."),
		horizontalField("Current Password", currentPasswordEntry),
		horizontalField("New Password", newPasswordEntry),
		horizontalField("Confirm Password", confirmPasswordEntry),
		changePasswordButton,
	)

	// Network

	hostnameEntry := widget.NewEntry()
	hostnameEntry.SetPlaceHolder("Hostname")

	portEntry := widget.NewEntry()
	portEntry.SetPlaceHolder("Port")

	var saveNetworkButton *widget.Button

	saveNetworkButton = widget.NewButton(
		"Save Changes",
		func() {
			hostname := strings.ToLower(strings.TrimSpace(hostnameEntry.Text))
			port, err := strconv.Atoi(strings.TrimSpace(portEntry.Text))

			switch {
			case hostname == "":
				dialog.ShowInformation("Invalid Input", "Hostname is required.", window)
				return
			case strings.ContainsAny(hostname, " \t\r\n"):
				dialog.ShowInformation("Invalid Input", "Hostname cannot contain whitespace.", window)
				return
			case err != nil:
				dialog.ShowInformation("Invalid Input", "Port must be a valid number.", window)
				return
			case port < 1 || port > 65535:
				dialog.ShowInformation("Invalid Input", "Port must be between 1 and 65535.", window)
				return
			}

			dialog.ShowConfirm(
				"Restart Required",
				"Changing the hostname or port requires restarting tacenva-daemon for the changes to take effect.\n\nSave these changes?",
				func(confirmed bool) {
					if !confirmed {
						return
					}

					runWithLoading(
						window,
						saveNetworkButton,
						"Saving Network Settings",
						func() error {
							return onUpdateServerConfig(hostname, port)
						},
						func(err error) {
							if err != nil {
								dialog.ShowError(err, window)
								return
							}

							hostnameEntry.SetText(hostname)
							portEntry.SetText(strconv.Itoa(port))

							dialog.ShowInformation(
								"Restart Required",
								"Network settings saved successfully.\n\nRestart tacenva-daemon for the changes to take effect.",
								window,
							)
						},
					)
				},
				window,
			)
		},
	)

	networkContent := container.NewVBox(
		widget.NewLabelWithStyle(
			"Network",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		widget.NewLabel("Configure how this Source of Truth identifies itself on the network."),
		widget.NewSeparator(),
		widget.NewLabelWithStyle(
			"Server Address",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		widget.NewLabel("Change the hostname and port used by this server."),
		horizontalField("Hostname", hostnameEntry),
		horizontalField("Port", portEntry),
		saveNetworkButton,
	)

	hostname, port, err := onGetServerConfig()
	if err != nil {
		dialog.ShowError(err, window)
	} else {
		hostnameEntry.SetText(hostname)
		portEntry.SetText(strconv.Itoa(port))
	}

	// Navigation

	sections := []string{
		"Security",
		"Network",
	}

	navigation := widget.NewList(
		func() int {
			return len(sections)
		},
		func() fyne.CanvasObject {
			return container.NewPadded(
				widget.NewLabel("Section"),
			)
		},
		func(id widget.ListItemID, object fyne.CanvasObject) {
			object.(*fyne.Container).Objects[0].(*widget.Label).SetText(
				sections[id],
			)
		},
	)

	contentContainer := container.NewStack(securityContent)

	navigation.OnSelected = func(id widget.ListItemID) {
		switch id {
		case 0:
			contentContainer.Objects = []fyne.CanvasObject{
				securityContent,
			}
		case 1:
			contentContainer.Objects = []fyne.CanvasObject{
				networkContent,
			}
		}

		contentContainer.Refresh()
	}

	navigation.Select(0)

	sidebar := container.NewBorder(
		widget.NewLabelWithStyle(
			"Settings",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		nil,
		nil,
		nil,
		navigation,
	)

	sidebarContainer := container.New(
		layout.NewCustomPaddedLayout(16, 16, 16, 16),
		container.NewGridWrap(
			fyne.NewSize(190, 400),
			sidebar,
		),
	)

	mainArea := container.New(
		layout.NewCustomPaddedLayout(32, 32, 32, 32),
		contentContainer,
	)

	body := container.NewBorder(
		nil,
		nil,
		sidebarContainer,
		nil,
		mainArea,
	)

	versionLabel := widget.NewLabel("Version " + version)
	versionLabel.Alignment = fyne.TextAlignCenter
	versionLabel.TextStyle = fyne.TextStyle{
		Monospace: true,
	}

	content := container.NewBorder(
		nil,
		container.NewCenter(versionLabel),
		nil,
		nil,
		body,
	)

	return &Screen{
		Content: content,
	}
}

func horizontalField(
	label string,
	input fyne.CanvasObject,
) fyne.CanvasObject {
	labelContainer := container.NewGridWrap(
		fyne.NewSize(150, input.MinSize().Height),
		widget.NewLabel(label),
	)

	return container.NewBorder(
		nil,
		nil,
		labelContainer,
		nil,
		input,
	)
}

func runWithLoading(
	window fyne.Window,
	button *widget.Button,
	title string,
	action func() error,
	onComplete func(error),
) {
	button.Disable()

	progress := widget.NewProgressBarInfinite()
	progress.Start()

	loadingDialog := dialog.NewCustomWithoutButtons(
		title,
		container.NewVBox(
			widget.NewLabel("Please wait..."),
			progress,
		),
		window,
	)

	loadingDialog.Show()

	go func() {
		err := action()

		fyne.Do(func() {
			progress.Stop()
			loadingDialog.Hide()
			button.Enable()
			onComplete(err)
		})
	}()
}
