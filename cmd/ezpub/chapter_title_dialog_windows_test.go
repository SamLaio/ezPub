//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
)

// 這項測試會短暫開啟真實對話框，以驗證關閉／釋放控制項後的回傳值。
func TestChapterTitleDialogResultAfterClose(t *testing.T) {
	if os.Getenv("EZPUB_GUI_TEST") != "1" {
		t.Skip("設定 EZPUB_GUI_TEST=1 執行 Windows 對話框整合測試")
	}
	for _, tc := range []struct {
		name, edited, button, want string
		accepted                   bool
	}{
		{name: "未修改", button: "確定", want: "第一章 初見", accepted: true},
		{name: "修改名稱", edited: "  第一章 重逢  ", button: "確定", want: "第一章 重逢", accepted: true},
		{name: "取消修改", edited: "不應套用", button: "取消"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			done := make(chan error, 1)
			go func() {
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					hwnd := win.FindWindow(nil, syscall.StringToUTF16Ptr("編輯章節名稱"))
					var pid uint32
					win.GetWindowThreadProcessId(hwnd, &pid)
					if hwnd == 0 || pid != uint32(os.Getpid()) {
						time.Sleep(10 * time.Millisecond)
						continue
					}
					var edit, button win.HWND
					win.EnumChildWindows(hwnd, syscall.NewCallback(func(child win.HWND, _ uintptr) uintptr {
						var class [128]uint16
						_, _ = win.GetClassName(child, &class[0], len(class))
						if strings.EqualFold(syscall.UTF16ToString(class[:]), "Edit") {
							edit = child
						}
						var text [128]uint16
						win.SendMessage(child, win.WM_GETTEXT, uintptr(len(text)), uintptr(unsafe.Pointer(&text[0])))
						if syscall.UTF16ToString(text[:]) == tc.button {
							button = child
						}
						return 1
					}), 0)
					if edit == 0 || button == 0 || !win.IsWindowVisible(hwnd) {
						time.Sleep(10 * time.Millisecond)
						continue
					}
					if tc.edited != "" {
						text := syscall.StringToUTF16Ptr(tc.edited)
						win.SendMessage(edit, win.WM_SETTEXT, 0, uintptr(unsafe.Pointer(text)))
						runtime.KeepAlive(text)
					}
					// 送出按鈕通知，不要求測試視窗搶占使用者的前景焦點。
					win.PostMessage(button, win.WM_COMMAND, 0, uintptr(button))
					done <- nil
					return
				}
				hwnd := win.FindWindow(nil, syscall.StringToUTF16Ptr("編輯章節名稱"))
				var pid uint32
				win.GetWindowThreadProcessId(hwnd, &pid)
				if pid == uint32(os.Getpid()) {
					win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
				}
				done <- fmt.Errorf("找不到可操作的章名對話框")
			}()
			got, accepted := editChapterTitleDialog(nil, "第一章 初見")
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if got != tc.want || accepted != tc.accepted {
				t.Fatalf("回傳 (%q, %v)，預期 (%q, %v)", got, accepted, tc.want, tc.accepted)
			}
		})
	}
}
