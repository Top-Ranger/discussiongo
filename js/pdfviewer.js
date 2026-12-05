// SPDX-License-Identifier: Apache-2.0
// Copyright 2024 Marcus Soll
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Inline PDF preview based on Mozilla PDF.js (served locally from js/pdfjs).
// The PDF is only rendered onto canvases; embedded PDF JavaScript is disabled.

import * as pdfjsLib from "./pdfjs/pdf.min.mjs";

pdfjsLib.GlobalWorkerOptions.workerSrc = new URL("./pdfjs/pdf.worker.min.mjs", import.meta.url).href;

const maxPages = 100;

function showError(container, message) {
  container.textContent = "";
  const errorBox = document.getElementById("pdf-error");
  errorBox.textContent = message;
  errorBox.removeAttribute("hidden");
}

async function renderPDF() {
  const container = document.getElementById("pdf-viewer");
  const id = new URLSearchParams(window.location.search).get("id");
  if (!id) {
    showError(container, "Missing file id");
    return;
  }

  let data;
  try {
    const resp = await fetch("getFile.html?id=" + encodeURIComponent(id));
    if (!resp.ok) {
      throw new Error("HTTP " + resp.status);
    }
    data = await resp.arrayBuffer();
  } catch (e) {
    showError(container, "Could not load file: " + e.message);
    return;
  }

  let pdf;
  try {
    pdf = await pdfjsLib.getDocument({
      data: data,
      isEvalSupported: false,
      disableAutoFetch: true,
      disableStream: true,
      verbosity: pdfjsLib.VerbosityLevel.ERRORS,
    }).promise;
  } catch (e) {
    showError(container, "Could not render PDF: " + e.message);
    return;
  }

  const pageCount = Math.min(pdf.numPages, maxPages);
  if (pdf.numPages > maxPages) {
    const limitBox = document.getElementById("pdf-page-limit");
    limitBox.textContent = limitBox.textContent.replace("{pages}", String(maxPages));
    limitBox.removeAttribute("hidden");
  }
  for (let pageNumber = 1; pageNumber <= pageCount; pageNumber++) {
    try {
      const page = await pdf.getPage(pageNumber);
      const baseViewport = page.getViewport({ scale: 1 });
      const availableWidth = container.clientWidth > 0 ? container.clientWidth : baseViewport.width;
      const scale = availableWidth / baseViewport.width;
      const viewport = page.getViewport({ scale: scale * (window.devicePixelRatio || 1) });

      const wrapper = document.createElement("div");
      wrapper.className = "pdf-page";
      const canvas = document.createElement("canvas");
      canvas.width = Math.floor(viewport.width);
      canvas.height = Math.floor(viewport.height);
      canvas.style.width = Math.floor(baseViewport.width * scale) + "px";
      canvas.style.height = Math.floor(baseViewport.height * scale) + "px";
      wrapper.appendChild(canvas);
      container.appendChild(wrapper);

      await page.render({ canvasContext: canvas.getContext("2d"), viewport: viewport }).promise;
    } catch (e) {
      showError(container, "Could not render page " + pageNumber + ": " + e.message);
      return;
    }
  }
}

renderPDF();
