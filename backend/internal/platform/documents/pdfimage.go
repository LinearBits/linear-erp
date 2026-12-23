package documents

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // a logo may be one
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp" // a logo may be one
)

// maxLogoPixels keeps a small file that unpacks to a huge picture from taking
// the server's memory.
const maxLogoPixels = 4096 * 4096

// addImage stores a picture and returns its number and size in pixels; ok is
// false for one that cannot be read, which is left off the paper.
func (w *pdfWriter) addImage(data []byte) (index, width, height int, ok bool) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > maxLogoPixels {
		return 0, 0, 0, false
	}
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, 0, false
	}
	size := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /BitsPerComponent 8", config.Width, config.Height)
	if format == "jpeg" && (config.ColorModel == color.YCbCrModel || config.ColorModel == color.GrayModel) {
		space := "/DeviceRGB"
		if config.ColorModel == color.GrayModel {
			space = "/DeviceGray"
		}
		w.images = append(w.images, w.addRaw(size+" /ColorSpace "+space+" /Filter /DCTDecode", data))
		return len(w.images) - 1, config.Width, config.Height, true
	}
	colours := make([]byte, 0, 3*config.Width*config.Height)
	alpha := make([]byte, 0, config.Width*config.Height)
	bounds := picture.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA)
			colours = append(colours, c.R, c.G, c.B)
			alpha = append(alpha, c.A)
		}
	}
	mask := w.addStream(size+" /ColorSpace /DeviceGray", alpha)
	w.images = append(w.images, w.addStream(fmt.Sprintf("%s /ColorSpace /DeviceRGB /SMask %d 0 R", size, mask), colours))
	return len(w.images) - 1, config.Width, config.Height, true
}
