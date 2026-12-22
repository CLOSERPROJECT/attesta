package org

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path"
	"strings"
	"time"
)

// demoUpload saves a sample file as an upload of the step's person for one File field of
// its Task, and returns the value the form would send.
func demoUpload(ctx context.Context, files FileStore, target Upload, name string) (any, error) {
	if files == nil {
		return nil, fmt.Errorf("file %q: the replay has no file store", name)
	}
	content, err := demoSample(name)
	if err != nil {
		return nil, err
	}
	target.Name = cleanFileName(name)
	target.Type = detectFileType(content[:min(len(content), fileSniffBytes)], target.Name)
	// The real time, not the demo clock: the clean-up of uploads compares with it.
	target.UploadedAt = time.Now()
	saved, err := files.Save(ctx, target, bytes.NewReader(content), int64(len(content)), nil)
	if err != nil {
		return nil, fmt.Errorf("file %q: %w", name, err)
	}
	return map[string]any{fileIDKey: saved.ID}, nil
}

// demoSample makes a small file that opens, says it is demo data and differs by name.
func demoSample(name string) ([]byte, error) {
	text := "Demo data: " + name
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf":
		return demoPDF(text), nil
	case ".png":
		var out bytes.Buffer
		err := png.Encode(&out, demoImage(name))
		return out.Bytes(), err
	case ".jpg", ".jpeg":
		var out bytes.Buffer
		err := jpeg.Encode(&out, demoImage(name), nil)
		return out.Bytes(), err
	case ".zip":
		return demoZip(text)
	case ".csv":
		return []byte("note,file\ndemo data," + name + "\n"), nil
	case ".json":
		return json.Marshal(map[string]string{"note": "demo data", "file": name})
	case ".txt", ".jwt":
		return []byte(text + "\n"), nil
	case ".pem":
		return []byte("-----BEGIN DEMO DATA-----\n" + base64.StdEncoding.EncodeToString([]byte(text)) + "\n-----END DEMO DATA-----\n"), nil
	}
	return nil, fmt.Errorf("file %q: no sample for this extension", name)
}

func demoPDF(text string) []byte {
	escaped := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(text)
	page := "BT /F1 14 Tf 50 780 Td (" + escaped + ") Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(page), page),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}

// demoImage is striped in colours taken from the name, so that two samples look different.
func demoImage(name string) image.Image {
	sum := sha256.Sum256([]byte(name))
	colours := [2]color.RGBA{{sum[0], sum[1], sum[2], 255}, {sum[3], sum[4], sum[5], 255}}
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	stripe := 16 + int(sum[6])%32
	for y := range 240 {
		for x := range 320 {
			img.SetRGBA(x, y, colours[(x+y)/stripe%2])
		}
	}
	return img
}

func demoZip(text string) ([]byte, error) {
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	entry, err := archive.Create("README.txt")
	if err != nil {
		return nil, err
	}
	if _, err := entry.Write([]byte(text + "\n")); err != nil {
		return nil, err
	}
	err = archive.Close()
	return out.Bytes(), err
}
