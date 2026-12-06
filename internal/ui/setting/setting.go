package setting

import (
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
) *Screen {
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
				dialog.ShowInformation(
					"Invalid Input",
					"Current master password is required.",
					window,
				)
				return

			case newPassword == "":
				dialog.ShowInformation(
					"Invalid Input",
					"New master password is required.",
					window,
				)
				return

			case confirmPassword == "":
				dialog.ShowInformation(
					"Invalid Input",
					"Confirm password is required.",
					window,
				)
				return

			case newPassword != confirmPassword:
				dialog.ShowInformation(
					"Invalid Input",
					"New password and confirmation do not match.",
					window,
				)
				return

			case currentPassword == newPassword:
				dialog.ShowInformation(
					"Invalid Input",
					"New password must be different from the current password.",
					window,
				)
				return
			}

			runWithLoading(
				window,
				changePasswordButton,
				"Changing Password",
				func() error {
					return onChangePassword(
						currentPassword,
						newPassword,
					)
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
		widget.NewLabel(
			"Manage your vault security settings.",
		),
		widget.NewSeparator(),
		widget.NewLabelWithStyle(
			"Change Password",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		widget.NewLabel(
			"Update the master password used to protect your vault.",
		),
		horizontalField("Current Password", currentPasswordEntry),
		horizontalField("New Password", newPasswordEntry),
		horizontalField("Confirm Password", confirmPasswordEntry),
		changePasswordButton,
	)

	mainContent := container.New(
		layout.NewCustomPaddedLayout(24, 24, 32, 24),
		container.NewScroll(securityContent),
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
		mainContent,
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
