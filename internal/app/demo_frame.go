package app

import (
	"image"
	"image/color"

	"github.com/egoist/mygo/ui"
)

// demoMirrorBitmap 是演示模式下的假手机画面：渐变壁纸 + 几张卡片，
// 让没有设备的人也能看到镜像窗口的样子。
func demoMirrorBitmap(w, h int) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	top := color.RGBA{91, 107, 250, 255}
	bottom := color.RGBA{22, 24, 38, 255}
	for y := 0; y < h; y++ {
		t := float64(y) / float64(h)
		c := color.RGBA{
			R: uint8(float64(top.R)*(1-t) + float64(bottom.R)*t),
			G: uint8(float64(top.G)*(1-t) + float64(bottom.G)*t),
			B: uint8(float64(top.B)*(1-t) + float64(bottom.B)*t),
			A: 255,
		}
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	// 状态栏和几张半透明卡片。
	blend := func(r image.Rectangle, alpha float64) {
		for y := r.Min.Y; y < r.Max.Y && y < h; y++ {
			for x := r.Min.X; x < r.Max.X && x < w; x++ {
				base := img.RGBAAt(x, y)
				img.SetRGBA(x, y, color.RGBA{
					R: uint8(float64(base.R)*(1-alpha) + 255*alpha),
					G: uint8(float64(base.G)*(1-alpha) + 255*alpha),
					B: uint8(float64(base.B)*(1-alpha) + 255*alpha),
					A: 255,
				})
			}
		}
	}
	blend(image.Rect(0, 0, w, 54), 0.06)       // 状态栏
	blend(image.Rect(28, 84, w-28, 356), 0.22) // 大卡片
	blend(image.Rect(28, 384, w/2-16, 704), 0.18)
	blend(image.Rect(w/2+16, 384, w-28, 704), 0.18)
	blend(image.Rect(28, 732, w-28, 960), 0.14)
	blend(image.Rect(24, h-96, w-24, h-32), 0.12) // dock
	return ui.NewBitmap(img)
}
