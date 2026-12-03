package http

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxImageBytes = 5 << 20

type ImageHandler struct {
	directory string
}

func (h *ImageHandler) Upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "expected multipart image upload, maximum 5 MiB")
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "image exceeds 5 MiB")
		return
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		writeError(w, http.StatusBadRequest, "only JPEG and PNG images are supported")
		return
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 25000000 {
		writeError(w, http.StatusBadRequest, "image must contain at most 25 million pixels")
		return
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid image data")
		return
	}
	extension := ".jpg"
	if format == "png" {
		extension = ".png"
	}
	name := uuid.NewString() + extension
	path := filepath.Join(h.directory, name)
	output, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not store image")
		return
	}
	_, writeErr := output.Write(data)
	closeErr := output.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		writeError(w, http.StatusInternalServerError, "could not store image")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"imageUrl": "/uploads/" + name})
}

func (h *ImageHandler) Serve(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	validExtension := strings.HasSuffix(name, ".jpg") || strings.HasSuffix(name, ".png")
	if len(name) != 40 || !validExtension {
		writeError(w, http.StatusNotFound, "image not found")
		return
	}
	if _, err := uuid.Parse(name[:36]); err != nil {
		writeError(w, http.StatusNotFound, "image not found")
		return
	}
	file, err := os.Open(filepath.Join(h.directory, name))
	if err != nil {
		writeError(w, http.StatusNotFound, "image not found")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		writeError(w, http.StatusNotFound, "image not found")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
