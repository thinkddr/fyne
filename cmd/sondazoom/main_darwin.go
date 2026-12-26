// Temporary probe: does a double click on the top of a Fyne window zoom it on macOS?
package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices
#include <stdint.h>
#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>

typedef struct { double x, y, w, h, cy, ch, sh, vw, vh; int zoomed, key, active; } estado;

static estado leer(uintptr_t p) {
	NSWindow *w = (NSWindow *)p;
	NSRect f = w.frame, c = [w contentRectForFrameRect:f];
	NSRect v = w.screen.visibleFrame;
	estado e = {f.origin.x, f.origin.y, f.size.width, f.size.height, c.origin.y, c.size.height,
		[NSScreen screens][0].frame.size.height, v.size.width, v.size.height, w.isZoomed, w.isKeyWindow, NSApp.isActive};
	return e;
}

static void estilo(uintptr_t p, int cual) {
	NSWindow *win = (NSWindow *)p;
	if (cual & 1) win.titlebarAppearsTransparent = YES;
	if (cual & 2) win.titleVisibility = NSWindowTitleHidden;
	if (cual & 4) win.backgroundColor = [NSColor colorWithSRGBRed:0.1 green:0.2 blue:0.4 alpha:1];
	if (cual & 8) win.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
	if (cual & 16) win.titlebarSeparatorStyle = NSTitlebarSeparatorStyleNone;
}

static void colocar(uintptr_t p) {
	NSWindow *w = (NSWindow *)p;
	[w setFrame:NSMakeRect(120, 150, 700, 450) display:YES];
	[NSApp activateIgnoringOtherApps:YES];
	[w makeKeyAndOrderFront:nil];
}

static void zoomear(uintptr_t p) { [(NSWindow *)p zoom:nil]; }

static const char *vista(uintptr_t p, double dy) {
	NSWindow *w = (NSWindow *)p;
	NSView *marco = w.contentView.superview;
	NSView *v = [marco hitTest:NSMakePoint(w.frame.size.width / 2, w.frame.size.height - dy)];
	return strdup([[v description] UTF8String]);
}

static void raton(double x, double y, CGEventType t, int n) {
	CGEventRef e = CGEventCreateMouseEvent(NULL, t, CGPointMake(x, y), kCGMouseButtonLeft);
	if (n > 0) CGEventSetIntegerValueField(e, kCGMouseEventClickState, n);
	CGEventPost(kCGHIDEventTap, e);
	CFRelease(e);
}
*/
import "C"

import (
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/widget"
)

type barra struct {
	widget.BaseWidget
	al func()
}

func (b *barra) CreateRenderer() fyne.WidgetRenderer {
	r := canvas.NewRectangle(color.NRGBA{R: 200, G: 40, B: 40, A: 255})
	r.SetMinSize(fyne.NewSize(100, 56))
	return widget.NewSimpleRenderer(r)
}
func (b *barra) DoubleTapped(*fyne.PointEvent) { b.al() }

func leer(h C.uintptr_t) (e C.estado) {
	fyne.DoAndWait(func() { e = C.leer(h) })
	return e
}

func doble(x, y float64) {
	C.raton(C.double(x), C.double(y), C.kCGEventMouseMoved, 0)
	time.Sleep(150 * time.Millisecond)
	for n := C.int(1); n <= 2; n++ {
		C.raton(C.double(x), C.double(y), C.kCGEventLeftMouseDown, n)
		time.Sleep(40 * time.Millisecond)
		C.raton(C.double(x), C.double(y), C.kCGEventLeftMouseUp, n)
		time.Sleep(60 * time.Millisecond)
	}
	time.Sleep(1500 * time.Millisecond)
}

func ver(que string, e C.estado) {
	fmt.Printf("  %-10s frame=%.0fx%.0f+%.0f+%.0f content=%.0f zoomed=%d key=%d active=%d visible=%.0fx%.0f\n",
		que, e.w, e.h, e.x, e.y, e.ch, e.zoomed, e.key, e.active, e.vw, e.vh)
}

func main() {
	a := app.NewWithID("eu.example.sondazoom")
	w := a.NewWindow("Sonda")
	w.SetPadded(false)
	b := &barra{}
	b.ExtendBaseWidget(b)
	w.SetContent(container.NewBorder(b, nil, nil, nil, canvas.NewRectangle(color.White)))
	w.Resize(fyne.NewSize(700, 422))
	var h C.uintptr_t
	toques := 0
	b.al = func() { toques++; C.zoomear(h) }
	go func() {
		time.Sleep(3 * time.Second)
		fyne.DoAndWait(func() {
			w.(driver.NativeWindow).RunNative(func(c any) { h = C.uintptr_t(c.(driver.MacWindowContext).NSWindow) })
		})
		for _, est := range []C.int{0, 31} {
			fyne.DoAndWait(func() { C.estilo(h, est) })
			for _, dy := range []float64{4, 14, 24, 28 + 28} {
				fyne.DoAndWait(func() { C.colocar(h) })
				time.Sleep(800 * time.Millisecond)
				e := leer(h)
				var v string
				fyne.DoAndWait(func() { v = C.GoString(C.vista(h, C.double(dy))) })
				fmt.Printf("== estilo=%d dy=%.0f vista=%s\n", est, dy, v)
				ver("antes", e)
				t0 := toques
				doble(float64(e.x+e.w/2), float64(e.sh-e.y-e.h)+dy)
				d := leer(h)
				ver("despues", d)
				fmt.Printf("  toques=%d RESULT estilo=%d dy=%.0f cambia=%v\n", toques-t0, est, dy, d.w != e.w || d.h != e.h)
				if len(os.Args) > 1 {
					_ = exec.Command("screencapture", "-x", fmt.Sprintf("%s/e%d-dy%.0f.png", os.Args[1], est, dy)).Run()
				}
			}
		}
		os.Exit(0)
	}()
	w.ShowAndRun()
}
