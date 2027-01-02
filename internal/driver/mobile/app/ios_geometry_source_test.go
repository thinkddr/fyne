// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package app

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// These contracts complement the native UIKit compilation: Linux mobile tests
// cannot compile the Objective-C bridge and used to miss its global-screen path.
func iosGeometrySource(t *testing.T, name string) []byte {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the native source")
	}
	source, err := os.ReadFile(filepath.Join(filepath.Dir(file), name))
	if err != nil {
		t.Fatal(err)
	}
	// A checkout can turn the native sources into CRLF (Windows with autocrlf): the
	// contracts are about the code, not its line endings.
	return bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
}

// sourceSection is source from the first start to the first end after it (to the end
// of source when end is empty). A missing marker fails the test instead of slicing
// with -1.
func sourceSection(t *testing.T, source, start, end string) string {
	t.Helper()
	i := strings.Index(source, start)
	if i < 0 {
		t.Fatalf("the native source has no %q", start)
	}
	section := source[i:]
	if end == "" {
		return section
	}
	j := strings.Index(section, end)
	if j < 0 {
		t.Fatalf("the native source has no %q after %q", end, start)
	}
	return section[:j]
}

func TestIOSGeometryUsesTheAttachedView(t *testing.T) {
	text := string(iosGeometrySource(t, "darwin_ios.m"))
	for _, required := range []string{
		"CGRect bounds = self.view.bounds", "CGFloat scale = self.view.contentScaleFactor",
		"scene.effectiveGeometry.interfaceOrientation", "self.view.safeAreaInsets",
		"viewDidLayoutSubviews", "viewSafeAreaInsetsDidChange", "UIKeyboardWillChangeFrameNotification",
		"fromCoordinateSpace:window.screen.coordinateSpace", "ios_keyboard_bottom_inset",
		"ios_drawable_pixels(bounds.size.width, scale)", "ios_drawable_pixels(bounds.size.height, scale)",
		"ios_view_pixels(inset.top, scale)", "ios_view_pixels(home, scale)",
		"self.view edgeInsetsForLayoutRegion:", "safeAreaLayoutRegionWithCornerAdaptation:",
		"UIViewLayoutRegionAdaptivityAxisHorizontal", "UIViewLayoutRegionAdaptivityAxisVertical",
		"CGFloat scale = view.contentScaleFactor", "locationInView:view",
		"sendTouches(TOUCH_TYPE_CANCEL, touches, self.view)",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("iOS geometry is missing %q", required)
		}
	}
	for _, legacy := range []string{"statusBarOrientation", "nativeScale", "keyboardHeight", "UIApplication.sharedApplication.keyWindow"} {
		if strings.Contains(text, legacy) {
			t.Errorf("iOS geometry still uses global or unconverted %q", legacy)
		}
	}
	// The one remaining use only initializes the physical DisplayMetrics at launch.
	if strings.Count(text, "nativeBounds") > 1 {
		t.Error("window geometry still reads the physical screen bounds")
	}
}

// An Apple Pencil comes with its pressure and with every position that was measured, and
// not a second time as a finger.
func TestIOSPencilIsNotAFinger(t *testing.T) {
	text := string(iosGeometrySource(t, "darwin_ios.m"))
	fingers := sourceSection(t, text, "static void sendTouches(", "\n}\n")
	if !strings.Contains(fingers, "if (touch.type == UITouchTypePencil) {\n\t\t\tcontinue;") {
		t.Error("a pencil is also sent as a finger")
	}
	pencil := sourceSection(t, text, "static void sendPencil(", "\n}\n")
	for _, required := range []string{
		"coalescedTouchesForTouch:touch", "i + 1 < measured.count", "preciseLocationInView:view", "TOUCH_TOOL_PEN",
	} {
		if !strings.Contains(pencil, required) {
			t.Errorf("the pencil is missing %q", required)
		}
	}
	for change, handler := range map[string]string{
		"BEGIN": "touchesBegan", "MOVE": "touchesMoved", "END": "touchesEnded", "CANCEL": "touchesCancelled",
	} {
		body := sourceSection(t, text, "- (void)"+handler+":", "\n}\n")
		for _, required := range []string{
			"sendPencil(TOUCH_TYPE_" + change + ", touches, event, self.view)",
			"sendTouches(TOUCH_TYPE_" + change + ", touches, self.view)",
		} {
			if !strings.Contains(body, required) {
				t.Errorf("%s does not call %q", handler, required)
			}
		}
	}
}

func TestIOSConfigDoesNotRotateAlreadyOrientedPixels(t *testing.T) {
	source, err := parser.ParseFile(token.NewFileSet(), "darwin_ios.go", iosGeometrySource(t, "darwin_ios.go"), 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(source, func(node ast.Node) bool {
		assignment, ok := node.(*ast.AssignStmt)
		if !ok || len(assignment.Lhs) != 2 || len(assignment.Rhs) != 2 {
			return true
		}
		name := func(expression ast.Expr) string {
			if id, ok := expression.(*ast.Ident); ok {
				return id.Name
			}
			return ""
		}
		if name(assignment.Lhs[0]) == "width" && name(assignment.Lhs[1]) == "height" &&
			name(assignment.Rhs[0]) == "height" && name(assignment.Rhs[1]) == "width" {
			t.Error("Go swaps the view pixels a second time in landscape")
		}
		return true
	})
}
