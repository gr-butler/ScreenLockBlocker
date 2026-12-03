package main

import (
	"log"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/micmonay/keybd_event"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procSetThreadExecState = kernel32.NewProc("SetThreadExecutionState")
)

const (
	esContinuous      uintptr = 0x80000000
	esSystemRequired  uintptr = 0x00000001
	esDisplayRequired uintptr = 0x00000002
)

// keyTapDelay is the pause between the key events of a double tap. It is kept
// short because the lock is inverted until the second tap lands.
const keyTapDelay = 10 * time.Millisecond

func setAwake(awake bool) {
	if awake {
		procSetThreadExecState.Call(esContinuous | esSystemRequired | esDisplayRequired)
	} else {
		procSetThreadExecState.Call(esContinuous)
	}
}

func main() {
	setAwake(true)
	defer setAwake(false)

	var running int32 = 0 // atomic flag
	stopChan := make(chan struct{}, 1)

	// --- UI ---
	a := app.New()
	w := a.NewWindow("Poke Controller")

	keySelect := widget.NewSelect([]string{"None", "Scroll Lock", "Num Lock", "Caps Lock"}, nil)
	keySelect.SetSelected("None")

	periodEntry := widget.NewEntry()
	periodEntry.SetText("240")

	startBtn := widget.NewButton("Start", func() {
		if !atomic.CompareAndSwapInt32(&running, 0, 1) {
			return // already running
		}

		selectedKey := keySelect.Selected
		periodSecs, err := strconv.Atoi(periodEntry.Text)
		if err != nil || periodSecs <= 0 {
			periodSecs = 240
		}

		useKey := selectedKey != "None"
		var kb keybd_event.KeyBonding
		if useKey {
			kb, err = keybd_event.NewKeyBonding()
			if err != nil {
				panic(err)
			}
			switch selectedKey {
			case "Scroll Lock":
				kb.SetKeys(keybd_event.VK_SCROLLLOCK)
			case "Num Lock":
				kb.SetKeys(keybd_event.VK_NUMLOCK)
			case "Caps Lock":
				kb.SetKeys(keybd_event.VK_CAPITAL)
			}
		}

		go func() {
			log.Println("Loop started")
			for {
				log.Println("Poke")
				if useKey {
					// Tap twice so the lock ends up in the state it started in.
					for i := 0; i < 2; i++ {
						if err := kb.Press(); err != nil {
							panic(err)
						}
						time.Sleep(keyTapDelay)
						if err := kb.Release(); err != nil {
							panic(err)
						}
						time.Sleep(keyTapDelay)
					}
				}

				select {
				case <-stopChan:
					log.Println("Loop stopped")
					return
				case <-time.After(time.Duration(periodSecs) * time.Second):
				}
			}
		}()
	})

	stopBtn := widget.NewButton("Stop", func() {
		if !atomic.CompareAndSwapInt32(&running, 1, 0) {
			return // already stopped
		}
		stopChan <- struct{}{}
	})

	quitBtn := widget.NewButton("Quit", func() {
		a.Quit()
	})

	helpBtn := widget.NewButtonWithIcon("", theme.HelpIcon(), func() {
		dialog.ShowInformation("How it works",
			"This app keeps Windows awake and prevents the screen from "+
				"locking or sleeping.\n\n"+
				"\u2022 Screen-lock/sleep prevention starts automatically when "+
				"the app launches and stays active until you close it.\n\n"+
				"\u2022 Toggle Key (optional): periodically double-taps a key "+
				"(Scroll/Num/Caps Lock), leaving it in its original state. "+
				"Choose 'None' to disable.\n\n"+
				"\u2022 Period: how often (in seconds) the key is double-tapped.\n\n"+
				"\u2022 Start/Stop: control the optional key-toggling loop. "+
				"Sleep prevention remains on regardless.",
			w)
	})

	w.SetContent(container.NewVBox(
		container.NewHBox(widget.NewLabel("Toggle Key:"), layout.NewSpacer(), helpBtn),
		keySelect,
		widget.NewLabel("Period (seconds):"),
		periodEntry,
		container.NewHBox(startBtn, stopBtn, quitBtn),
	))

	// Keep the app running in the system tray when the window is closed.
	if desk, ok := a.(desktop.App); ok {
		m := fyne.NewMenu("Poke Controller",
			fyne.NewMenuItem("Show", func() {
				w.Show()
			}),
			fyne.NewMenuItem("Quit", func() {
				a.Quit()
			}),
		)
		desk.SetSystemTrayMenu(m)
	}

	// Hide the window instead of quitting so the app stays in the tray.
	w.SetCloseIntercept(func() {
		w.Hide()
	})

	w.ShowAndRun()
}
