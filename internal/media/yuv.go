package media

import (
	"image"

	"github.com/egoist/mygo/ui"
)

// The gains that turn Y′CbCr into RGB, for the three standards a video may
// use: the luma, then the red, green and blue gains of the chroma.
type yuvGains struct {
	y          float64
	rCr, gCb   float64
	gCr, bCb   float64
	fullRange  bool
	limitScale float64
}

var yuvStandards = map[ui.YUVMatrix]yuvGains{
	// Standard definition's standard.
	ui.BT601: {y: 1.164383, rCr: 1.596027, gCb: 0.391762, gCr: 0.812968, bCb: 2.017232},
	// HD video's standard.
	ui.BT709: {y: 1.164383, rCr: 1.792741, gCb: 0.213248, gCr: 0.532909, bCb: 2.112402},
	// UHD video's standard.
	ui.BT2020: {y: 1.164383, rCr: 1.474602, gCb: 0.111574, gCr: 0.388754, bCb: 2.127410},
}

// yuvToRGBA converts a Y′CbCr frame into a picture.
//
// It is the slow way to show a video: the GPU takes such a frame as it is,
// without a conversion. It is here for the frames that need a picture, such
// as the first frame a wallpaper's colour is taken from.
func yuvToRGBA(img *ui.YUVImage) *image.RGBA {
	if img == nil {
		return nil
	}
	w, h := img.Width, img.Height
	if w <= 0 || h <= 0 {
		return nil
	}
	gains, ok := yuvStandards[img.Matrix]
	if !ok {
		gains = yuvStandards[ui.BT709]
	}
	luma := img.Planes[0]
	cbPlane, crPlane := img.Planes[1], img.Planes[2]
	if img.Format == ui.NV12 {
		// The chroma of NV12 is one plane of pairs of bytes.
		cbPlane, crPlane = nil, nil
	}
	cw, ch := (w+1)/2, (h+1)/2
	if len(luma) < img.Strides[0]*(h-1)+w {
		return nil
	}
	if img.Format == ui.NV12 {
		if len(img.Planes[1]) < img.Strides[1]*(ch-1)+2*cw {
			return nil
		}
	} else if len(cbPlane) < img.Strides[1]*(ch-1)+cw ||
		len(crPlane) < img.Strides[2]*(ch-1)+cw {
		return nil
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	pix := dst.Pix
	// A limited range leaves the ends of the scale to black and white.
	low, scale := 16.0, 1.0
	if img.FullRange {
		low, scale = 0.0, 255.0/256.0
	}
	for y := 0; y < h; y++ {
		row := y * img.Strides[0]
		crow := (y / 2) * img.Strides[1]
		for x := 0; x < w; x++ {
			yy := (float64(luma[row+x]) - low) * scale
			var cb, cr float64
			if img.Format == ui.NV12 {
				cb = float64(img.Planes[1][crow+x/2*2]) - 128
				cr = float64(img.Planes[1][crow+x/2*2+1]) - 128
			} else {
				cb = float64(cbPlane[y/2*img.Strides[1]+x/2]) - 128
				cr = float64(crPlane[y/2*img.Strides[2]+x/2]) - 128
			}
			o := (y*w + x) * 4
			pix[o+0] = clampByte(yy + gains.rCr*cr)
			pix[o+1] = clampByte(yy - gains.gCb*cb - gains.gCr*cr)
			pix[o+2] = clampByte(yy + gains.bCb*cb)
			pix[o+3] = 255
		}
	}
	return dst
}

// clampByte turns a sample into a byte.
func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}
