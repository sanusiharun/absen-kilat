import { apiResponse } from "@/lib/api";

export const EXPORT_FORMATS = {
  csv: { label: "CSV", mime: "text/csv" },
  xlsx: { label: "Excel", mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" },
} as const;
export type ExportFormat = keyof typeof EXPORT_FORMATS;

/** Unduh berkas ekspor; `path` sudah memuat query from, to, dan format. */
export async function downloadReport(path: string, format: ExportFormat, filename: string) {
  const { label, mime } = EXPORT_FORMATS[format];
  const response = await apiResponse(path, { headers: { Accept: mime } });
  if (response.headers.get("content-type")?.split(";")[0] !== mime) {
    throw new Error(`Respons ekspor bukan berkas ${label}.`);
  }
  const url = URL.createObjectURL(await response.blob());
  const link = document.createElement("a");
  link.href = url;
  link.download = `${filename}.${format}`;
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}
