//go:generate goversioninfo
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"sync"
	"time"

	"fyne.io/systray"
	"github.com/micmonay/keybd_event"
	"golang.design/x/clipboard"
	"golang.design/x/hotkey"
	"golang.design/x/hotkey/mainthread"
)

var (
	isActive   = true
	stateMutex sync.Mutex
	hk         *hotkey.Hotkey
	greenIcon  []byte
	blackIcon  []byte
)

func main() {
	// Инициализируем иконки заранее
	greenIcon = createIcon(color.RGBA{R: 46, G: 204, B: 113, A: 255}) // Ярко-зелёный
	blackIcon = createIcon(color.RGBA{R: 35, G: 35, B: 35, A: 255})   // Чёрный (тёмно-графитовый)

	mainthread.Init(func() {
		systray.Run(onReady, onExit)
	})
}

func onReady() {
	if err := clipboard.Init(); err != nil {
		panic(err)
	}

	systray.SetIcon(greenIcon)
	systray.SetTitle("CleanFormat")
	systray.SetTooltip("CleanFormat: Active (Ctrl+Alt+V)")

	mToggle := systray.AddMenuItem("Status: Active (Click to Pause)", "Toggle CleanFormat ON/OFF")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit", "Exit CleanFormat")

	// Запускаем фоновый обработчик горячей клавиши
	go hotkeyLoop()

	// Обработка кликов по меню в трее
	go func() {
		for {
			select {
			case <-mToggle.ClickedCh:
				stateMutex.Lock()
				isActive = !isActive
				active := isActive
				stateMutex.Unlock()

				if active {
					systray.SetIcon(greenIcon)
					systray.SetTooltip("CleanFormat: Active (Ctrl+Alt+V)")
					mToggle.SetTitle("Status: Active (Click to Pause)")
				} else {
					systray.SetIcon(blackIcon)
					systray.SetTooltip("CleanFormat: Paused")
					mToggle.SetTitle("Status: Paused (Click to Resume)")
				}

			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	if hk != nil {
		_ = hk.Unregister()
	}
}

func hotkeyLoop() {
	kb, err := keybd_event.NewKeyBonding()
	if err != nil {
		panic(err)
	}

	if runtime.GOOS == "linux" {
		time.Sleep(2 * time.Second)
	}

	kb.SetKeys(keybd_event.VK_V)
	if runtime.GOOS == "darwin" {
		kb.HasSuper(true)
	} else {
		kb.HasCTRL(true)
	}

	hk = hotkey.New([]hotkey.Modifier{hotkey.ModCtrl, hotkey.ModAlt}, hotkey.KeyV)
	if err := hk.Register(); err != nil {
		panic(fmt.Sprintf("Failed to register hotkey: %v", err))
	}

	ctx := context.Background()

	for range hk.Keydown() {
		stateMutex.Lock()
		active := isActive
		stateMutex.Unlock()

		// Если утилита на паузе (чёрная иконка) — ничего не делаем
		if !active {
			continue
		}

		rawText, err := clipboard.Read(ctx, clipboard.FmtText)
		if err != nil || len(rawText) == 0 {
			continue
		}

		clipboard.Write(ctx, clipboard.FmtText, rawText)

		<-hk.Keyup()
		time.Sleep(50 * time.Millisecond)

		_ = kb.Launching()
	}
}

// createIcon генерирует иконку нужного цвета в формате ICO (для Windows) или PNG (для macOS/Linux)
func createIcon(c color.RGBA) []byte {
	const size = 32
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// Рисуем аккуратный скруглённый квадрат с белой буквой "C" в центре
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Простая обрезка уголков для скругления
			if (x < 4 && y < 4) || (x >= size-4 && y < 4) || (x < 4 && y >= size-4) || (x >= size-4 && y >= size-4) {
				img.Set(x, y, color.RGBA{0, 0, 0, 0})
				continue
			}
			img.Set(x, y, c)
		}
	}

	// Белый индикатор в центре
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			if (y >= 13 && y <= 18) && (x >= 13) {
				continue // вырез справа, чтобы получилась буква "C"
			}
			img.Set(x, y, white)
		}
	}

	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	pngBytes := pngBuf.Bytes()

	// На macOS и Linux systray принимает PNG напрямую
	if runtime.GOOS != "windows" {
		return pngBytes
	}

	// На Windows systray требует формат .ICO (оборачиваем PNG в ICO-заголовок)
	var icoBuf bytes.Buffer
	_ = binary.Write(&icoBuf, binary.LittleEndian, uint16(0))             // Reserved
	_ = binary.Write(&icoBuf, binary.LittleEndian, uint16(1))             // Type (1 = ICO)
	_ = binary.Write(&icoBuf, binary.LittleEndian, uint16(1))             // Image count
	icoBuf.WriteByte(size)                                                // Width
	icoBuf.WriteByte(size)                                                // Height
	icoBuf.WriteByte(0)                                                   // Color palette
	icoBuf.WriteByte(0)                                                   // Reserved
	_ = binary.Write(&icoBuf, binary.LittleEndian, uint16(1))             // Color planes
	_ = binary.Write(&icoBuf, binary.LittleEndian, uint16(32))            // Bits per pixel
	_ = binary.Write(&icoBuf, binary.LittleEndian, uint32(len(pngBytes))) // Size of PNG data
	_ = binary.Write(&icoBuf, binary.LittleEndian, uint32(22))            // Offset to PNG data
	icoBuf.Write(pngBytes)

	return icoBuf.Bytes()
}