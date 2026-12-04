import { PAGE_SIZE } from "./pagination.ts";

export type AttendanceFilters = {
  from: string;
  to: string;
  status: string;
  type: string;
  approval: string;
  search: string;
};

export const EMPTY_FILTERS: AttendanceFilters = {
  from: "",
  to: "",
  status: "",
  type: "",
  approval: "",
  search: "",
};

// Nilai <input type="date"> selalu YYYY-MM-DD, jadi cukup dibandingkan sebagai string.
export function invalidRange({ from, to }: AttendanceFilters): boolean {
  return from !== "" && to !== "" && to < from;
}

// page dimulai dari 0. Nama parameter mengikuti GET /admin/attendance.
export function attendanceQuery(filters: AttendanceFilters, page: number): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value) params.set(key, value);
  }
  params.set("limit", String(PAGE_SIZE));
  params.set("offset", String(page * PAGE_SIZE));
  return params.toString();
}
