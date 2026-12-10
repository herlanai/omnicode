//go:build darwin

package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"structs"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"omnicode/internal/desktop"
	"omnicode/internal/ui"
)

func TestAIBackupNativeFirstShowCloseAndRestore(t *testing.T) {
	if os.Getenv("OMNICODE_AI_BACKUP_NATIVE_TEST") != "1" {
		t.Skip("requires isolated macOS native window test")
	}
	type point struct {
		_    structs.HostLayout
		X, Y float64
	}
	type size struct {
		_    structs.HostLayout
		W, H float64
	}
	type rect struct {
		_      structs.HostLayout
		Origin point
		Size   size
	}
	sel := objc.RegisterName
	uiDo := func(fn func() error) {
		t.Helper()
		done := make(chan error, 1)
		desktop.RunOnMain(func() { done <- fn() })
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("backup native dispatch timeout")
		}
	}
	root, dbPath := t.TempDir(), filepath.Join(t.TempDir(), "backup-native.sqlite")
	var a *app
	uiDo(func() error {
		a = newApp(root)
		store, err := openProjectStore(dbPath)
		if err != nil {
			return err
		}
		a.projects = store
		a.win = desktop.NewWindow(desktop.WindowOptions{Title: "omnicode isolated backup acceptance", Width: 400, Height: 240, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, Content: func(c *ui.Context) { ui.Text(c, "Isolated backup acceptance") }})
		return nil
	})
	defer uiDo(func() error {
		if a.backupWindow != nil {
			a.backupWindow.Destroy()
		}
		a.win.Destroy()
		return a.projects.db.Close()
	})
	// Observe the first available native window directly. No invalidate, resize,
	// focus or interaction is allowed before checking the initial button layout.
	firstWindow := func() objc.ID {
		t.Helper()
		var handle objc.ID
		for deadline := time.Now().Add(10 * time.Second); ; {
			uiDo(func() error {
				if a.backupWindow != nil {
					handle = objc.ID(a.backupWindow.NativeHandle())
				}
				if handle == 0 {
					return nil
				}
				content := handle.Send(sel("contentView"))
				bounds := objc.Send[rect](content, sel("bounds"))
				flipped := objc.Send[bool](content, sel("isFlipped"))
				for i := 0; i < 3; i++ {
					button := handle.Send(sel("standardWindowButton:"), uint64(i))
					if button == 0 || objc.Send[bool](button, sel("isHidden")) {
						return fmt.Errorf("missing native window button %d", i)
					}
					frame := objc.Send[rect](content, sel("convertRect:fromView:"), objc.Send[rect](button, sel("bounds")), button)
					top := bounds.Size.H - frame.Origin.Y - frame.Size.H
					if flipped {
						top = frame.Origin.Y
					}
					if math.Abs(top-11) > 2 {
						return fmt.Errorf("first-show button %d top=%g bounds=%+v frame=%+v", i, top, bounds, frame)
					}
					if i == 0 && math.Abs(frame.Origin.X-12) > 2 {
						return fmt.Errorf("close button left=%g", frame.Origin.X)
					}
				}
				return nil
			})
			if handle != 0 {
				return handle
			}
			if time.Now().After(deadline) {
				t.Fatal("backup native window not created")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitClosed := func() {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; {
			closed := false
			uiDo(func() error { closed = a.backupWindow == nil && !a.backups.open; return nil })
			if closed {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("backup window did not close")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	uiDo(func() error {
		a.showAIBackups(a.root, true)
		if len(a.backups.versions) != 0 {
			return fmt.Errorf("empty database unexpectedly contains backups")
		}
		return nil
	})
	window := firstWindow()
	if imagePath := os.Getenv("OMNICODE_AI_BACKUP_NATIVE_SCREENSHOT"); imagePath != "" {
		var number int64
		uiDo(func() error { number = int64(window.Send(sel("windowNumber"))); return nil })
		if output, err := exec.Command("/usr/sbin/screencapture", "-x", "-l", strconv.FormatInt(number, 10), imagePath).CombinedOutput(); err != nil {
			t.Logf("window capture unavailable, using native frame-view bitmap: %v %s", err, output)
			uiDo(func() error {
				frame := window.Send(sel("contentView")).Send(sel("superview"))
				bounds := objc.Send[rect](frame, sel("bounds"))
				bitmap := frame.Send(sel("bitmapImageRepForCachingDisplayInRect:"), bounds)
				if bitmap == 0 {
					return fmt.Errorf("native snapshot bitmap unavailable")
				}
				frame.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), bounds, bitmap)
				properties := objc.ID(objc.GetClass("NSDictionary")).Send(sel("dictionary"))
				data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4), properties)
				file := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), imagePath)
				if data == 0 || !objc.Send[bool](data, sel("writeToFile:atomically:"), file, true) {
					return fmt.Errorf("native snapshot save failed")
				}
				return nil
			})
		}
	}
	uiDo(func() error {
		window.Send(sel("standardWindowButton:"), uint64(0)).Send(sel("performClick:"), objc.ID(0))
		return nil
	})
	waitClosed()
	// Exercise the actual backup child window's native accessibility action,
	// then assert exact restoration of deleted bytes and zero-byte files.
	for _, tc := range []struct {
		name string
		data []byte
	}{{"deleted.txt", []byte("原始\r\nbytes\x00\n")}, {"empty.txt", []byte{}}} {
		path := filepath.Join(a.root, tc.name)
		uiDo(func() error {
			if err := os.WriteFile(path, tc.data, 0640); err != nil {
				return err
			}
			if err := a.applyApprovedChange(a.root, aiChange{Path: tc.name, Before: &aiFile{Data: tc.data, Mode: 0640}, After: nil}); err != nil {
				return err
			}
			a.showAIBackups(path, false)
			if a.backups.selected == nil || a.backups.diff == nil || a.backups.saved == nil || !bytes.Equal(a.backups.saved.Data, tc.data) {
				return fmt.Errorf("native preview was not initialized: %s", a.backups.err)
			}
			return nil
		})
		window = firstWindow()
		uiDo(func() error {
			wanted := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "恢复已删除的文件")
			seen := map[objc.ID]bool{}
			var find func(objc.ID, int) objc.ID
			find = func(node objc.ID, depth int) objc.ID {
				if node == 0 || depth > 12 || seen[node] {
					return 0
				}
				seen[node] = true
				label := node.Send(sel("accessibilityLabel"))
				if label != 0 && objc.Send[bool](label, sel("isEqualToString:"), wanted) {
					return node
				}
				children := node.Send(sel("accessibilityChildren"))
				for i, n := uint64(0), uint64(children.Send(sel("count"))); i < n; i++ {
					if got := find(children.Send(sel("objectAtIndex:"), i), depth+1); got != 0 {
						return got
					}
				}
				return 0
			}
			button := find(window.Send(sel("contentView")), 0)
			if button == 0 {
				return fmt.Errorf("restore button absent from native accessibility tree")
			}
			if !objc.Send[bool](button, sel("accessibilityPerformPress")) {
				return fmt.Errorf("native restore press rejected")
			}
			return nil
		})
		waitClosed()
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, tc.data) {
			t.Fatalf("%s restored %q want %q: %v", tc.name, got, tc.data, err)
		}
	}
}
