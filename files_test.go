// SPDX-License-Identifier: Apache-2.0
// Copyright 2024 Marcus Soll
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestSniffFileKind(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"png", append([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, []byte("rest of file")...), fileKindImage},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}, fileKindImage},
		{"gif", []byte("GIF89a...."), fileKindImage},
		{"webp", []byte("RIFF....WEBPVP8 "), fileKindImage},
		{"pdf", []byte("%PDF-1.7\n%binary\n"), fileKindPDF},
		{"html with script", []byte("<html><script>alert(1)</script></html>"), fileKindOther},
		{"svg with script", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), fileKindOther},
		{"polyglot png with script payload", append([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, []byte("<script>alert(1)</script>")...), fileKindImage},
		{"polyglot pdf with html payload", []byte("%PDF-1.4\n<html><script>alert(1)</script>"), fileKindPDF},
		{"empty", []byte{}, fileKindOther},
		{"plain text", []byte("hello world, this is just text"), fileKindOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sniffFileKind(tt.data); got != tt.want {
				t.Errorf("sniffFileKind() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSniffFileKindLongInput(t *testing.T) {
	// More than sniffLen bytes: only the beginning decides, like http.DetectContentType.
	data := append([]byte("%PDF-1.7\n"), make([]byte, 10000)...)
	if got := sniffFileKind(data); got != fileKindPDF {
		t.Errorf("sniffFileKind() = %q, want %q", got, fileKindPDF)
	}
}

func TestSanitizeFileName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`normal.pdf`, "normal.pdf"},
		{`evil";x.html`, "evil__x.html"},
		{"evil\r\nInjected: yes", "evil__Injected: yes"},
		{`back\slash`, "back_slash"},
	}
	for _, tt := range tests {
		if got := sanitizeFileName(tt.in); got != tt.want {
			t.Errorf("sanitizeFileName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSetFileResponseHeaders(t *testing.T) {
	tests := []struct {
		name            string
		data            []byte
		wantContentType string
		wantDisposition string
		wantCSP         string
		wantNosniff     bool
	}{
		{"image inline", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, "image/png", "inline", "sandbox", true},
		{"pdf inline", []byte("%PDF-1.7\n"), "application/pdf", "inline", "", true},
		{"html forced download", []byte("<html><script>alert(1)</script></html>"), "application/octet-stream", "attachment", "", true},
		{"svg forced download", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "application/octet-stream", "attachment", "", true},
		{"png named html still image", append([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, []byte("<script>alert(1)</script>")...), "image/png", "inline", "sandbox", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.Header{}
			setFileResponseHeaders(h, tt.data, "file.txt")
			if got := h.Get("Content-Type"); got != tt.wantContentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantContentType)
			}
			d := h.Get("Content-Disposition")
			if !strings.HasPrefix(d, tt.wantDisposition+";") {
				t.Errorf("Content-Disposition = %q, want prefix %q", d, tt.wantDisposition)
			}
			if !strings.Contains(d, `filename="file.txt"`) {
				t.Errorf("Content-Disposition = %q, want sanitized filename", d)
			}
			if got := h.Get("Content-Security-Policy"); got != tt.wantCSP {
				t.Errorf("Content-Security-Policy = %q, want %q", got, tt.wantCSP)
			}
			if tt.wantNosniff && h.Get("X-Content-Type-Options") != "nosniff" {
				t.Error("X-Content-Type-Options = nosniff missing")
			}
		})
	}
}
