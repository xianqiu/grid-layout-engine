import { drawLayout } from "./draw.mjs";
import { cellWidth } from "./metrics.mjs";

const container = document.getElementById("dependency-graph");
const columnPosition = document.getElementById("column-position");
const columnValue = columnPosition.querySelector("span");
const example = document.getElementById("example");
const fileInput = document.getElementById("test-file");
const form = document.getElementById("layout-form");
const rowInput = document.getElementById("rows");
const submit = form.querySelector("button");
const status = document.getElementById("layout-status");
let columns = 0;
let selectedFile;
let hasLayout = false;
let activeRequest;

function updateColumnPosition() {
  if (!columns) return;
  const current = Math.min(columns, Math.floor(Math.max(0, container.scrollLeft) / cellWidth) + 1);
  const total = String(columns);
  const value = `${String(current).padStart(total.length, "0")} / ${total}`;
  if (columnValue.textContent === value) return;
  columnValue.textContent = value;
  columnPosition.setAttribute("aria-label", `Column ${current} of ${columns}`);
}
container.addEventListener("scroll", updateColumnPosition, { passive: true });

async function storedPreviewFile(mode, file) {
  const database = await new Promise((resolve, reject) => {
    const request = indexedDB.open("grid-layout-preview", 1);
    request.onupgradeneeded = () => request.result.createObjectStore("files");
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
    request.onblocked = () => reject(new Error("Preview storage unavailable"));
  });
  try {
    return await new Promise((resolve, reject) => {
      const transaction = database.transaction("files", mode);
      const store = transaction.objectStore("files");
      const request = mode === "readwrite" ? store.put(file, "last") : store.get("last");
      transaction.oncomplete = () => resolve(request.result);
      transaction.onabort = () => reject(transaction.error);
    });
  } finally {
    database.close();
  }
}

async function requestLayout(rows, file, signal) {
  const url = new URL("./layout.json", location.href);
  if (rows !== undefined) url.searchParams.set("rowCount", rows);
  const request = { signal };
  if (typeof file === "string") {
    url.searchParams.set("example", file);
  } else if (file) {
    url.searchParams.set("file", file.name);
    request.method = "POST";
    request.body = file;
  }
  const response = await fetch(url, request);
  const data = await response.json();
  if (!response.ok) throw new Error(data.error?.message ?? `HTTP ${response.status}`);
  return data;
}

async function updateLayout(rows, file = selectedFile, restore = false) {
  activeRequest?.abort();
  activeRequest = new AbortController();
  const { signal } = activeRequest;
  rowInput.disabled = true;
  submit.disabled = true;
  status.textContent = "";
  try {
    let data;
    if (restore && document.body.hasAttribute("data-restore-file")) {
      const saved = await storedPreviewFile("readonly").catch(() => undefined);
      if (saved && !signal.aborted) {
        data = await requestLayout(undefined, saved, signal).catch(() => undefined);
        if (data) file = saved;
      }
    }
    if (signal.aborted) return;
    if (!data && restore && document.body.hasAttribute("data-restore-file")) file = "tree";
    data ??= await requestLayout(rows, file, signal);
    if (signal.aborted) return;
    const layout = data.layout;
    drawLayout(container, layout);
    columns = layout.columns;
    const changed = file !== selectedFile;
    if (changed) {
      container.scrollLeft = 0;
      container.scrollTop = 0;
    }
    updateColumnPosition();
    columnPosition.hidden = false;
    if (data.file) {
      const name = data.file.replace(/\.json$/i, "");
      if (typeof file !== "string") example.querySelector('option[value=""]').textContent = name;
      example.value = typeof file === "string" ? file : "";
      example.title = name;
      document.title = name;
    }
    selectedFile = file;
    rowInput.value = layout.targetRowCount;
    status.textContent = layout.warnings.map(warning => warning.message).join(" ");
    hasLayout = true;
    if (changed && file && !restore) {
      await storedPreviewFile("readwrite", file).catch(() => {
        if (!signal.aborted) status.textContent += " Unable to remember this file for next time.";
      });
    }
  } catch (error) {
    if (!signal.aborted) {
      example.value = typeof selectedFile === "string" ? selectedFile : "";
      status.textContent = hasLayout ? error.message : `${error.message} Open a test file to continue.`;
    }
  } finally {
    if (!signal.aborted) {
      rowInput.disabled = !hasLayout;
      submit.disabled = !hasLayout;
    }
  }
}
example.addEventListener("change", () => {
  example.blur();
  updateLayout(undefined, example.value);
});
fileInput.addEventListener("change", () => {
  const file = fileInput.files[0];
  fileInput.value = "";
  if (file) updateLayout(undefined, file);
});
form.addEventListener("submit", event => {
  event.preventDefault();
  updateLayout(rowInput.value);
});
await updateLayout(undefined, undefined, true);
