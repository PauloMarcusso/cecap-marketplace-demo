package router_test

import (
	"bytes"
	"image"
	"image/png"
)

// tinyPNG é uma foto real mínima: o servidor reescreve o contêiner e recusa bytes fingidos.
func tinyPNG() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}
