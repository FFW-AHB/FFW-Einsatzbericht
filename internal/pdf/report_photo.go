package pdf

import (
	"errors"
	"fmt"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/photoimage"
)

func (d *doc) reportPhoto(p model.Photo, path func(string) string) (string, float64, float64, error) {
	if path == nil {
		return "", 0, 0, errors.New("Fotopfad-Auflösung fehlt")
	}
	data, err := photoimage.ReadFile(path(p.File))
	if err != nil {
		return "", 0, 0, err
	}
	im, err := photoimage.Decode(data, p.QuarterTurns)
	if err != nil {
		return "", 0, 0, err
	}
	return d.raster(im, fmt.Sprintf("report-photo:%s:%d", p.File, p.QuarterTurns))
}
