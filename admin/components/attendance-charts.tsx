"use client";

/* Grafik presensi KruHub di atas shadcn/ui Chart resmi (ChartContainer +
 * ChartConfig, Recharts v3). Warna memakai token --chart-* agar kontras di
 * mode terang/gelap; data dan perhitungan tetap dari API. */

import { Bar, BarChart, CartesianGrid, Label, Line, LineChart, Pie, PieChart, XAxis, YAxis } from "recharts";
import {
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/components/ui/chart";
import { cn } from "@/lib/utils";

export const attendanceChartConfig = {
  present: { label: "Hadir", color: "var(--chart-5)" },
  late: { label: "Terlambat", color: "var(--chart-3)" },
  absent: { label: "Tidak Hadir", color: "var(--chart-4)" },
} satisfies ChartConfig;

type Trend = { date: string; present: number; late: number; absent: number };

// Recharts v3 mengurutkan legenda per nama; pertahankan urutan seri KruHub.
const STATUS_ORDER = ["present", "late", "absent"];
const byStatusOrder = (item: { dataKey?: unknown; payload?: unknown }) => {
  const key = String((item.payload as { status?: string } | undefined)?.status ?? item.dataKey);
  return STATUS_ORDER.indexOf(key);
};

export function AttendanceTrendChart({ data, className }: { data: Trend[]; className?: string }) {
  return (
    <ChartContainer config={attendanceChartConfig} className={cn("aspect-auto h-[240px] w-full", className)}>
      <LineChart accessibilityLayer data={data} margin={{ top: 4, right: 8, left: -22, bottom: 0 }}>
        <CartesianGrid vertical={false} />
        <XAxis
          dataKey="date"
          tickLine={false}
          axisLine={false}
          tickMargin={8}
          tickFormatter={(d: string) => d.slice(5)}
        />
        <YAxis tickLine={false} axisLine={false} allowDecimals={false} />
        <ChartTooltip cursor={false} content={<ChartTooltipContent />} />
        {(["present", "late", "absent"] as const).map((key) => (
          <Line key={key} dataKey={key} type="monotone" stroke={`var(--color-${key})`} strokeWidth={2} dot={false} />
        ))}
        <ChartLegend itemSorter={byStatusOrder} content={<ChartLegendContent />} />
      </LineChart>
    </ChartContainer>
  );
}

export function AttendanceStatusDonut({
  present,
  late,
  absent,
}: {
  present: number;
  late: number;
  absent: number;
}) {
  const total = present + late + absent;
  const data = [
    { status: "present", value: present, fill: "var(--color-present)" },
    { status: "late", value: late, fill: "var(--color-late)" },
    { status: "absent", value: absent, fill: "var(--color-absent)" },
  ];
  return (
    <ChartContainer config={attendanceChartConfig} className="mx-auto aspect-square max-h-[240px] w-full">
      <PieChart>
        <ChartTooltip cursor={false} content={<ChartTooltipContent hideLabel nameKey="status" />} />
        <Pie data={data} dataKey="value" nameKey="status" innerRadius={55} strokeWidth={5}>
          <Label
            content={({ viewBox }) =>
              viewBox && "cx" in viewBox && "cy" in viewBox ? (
                <text x={viewBox.cx} y={viewBox.cy} textAnchor="middle" dominantBaseline="middle">
                  <tspan x={viewBox.cx} y={viewBox.cy} className="fill-foreground text-2xl font-bold">
                    {total}
                  </tspan>
                  <tspan x={viewBox.cx} y={(viewBox.cy || 0) + 20} className="fill-muted-foreground">
                    Total Presensi
                  </tspan>
                </text>
              ) : null
            }
          />
        </Pie>
        <ChartLegend itemSorter={byStatusOrder} content={<ChartLegendContent nameKey="status" />} />
      </PieChart>
    </ChartContainer>
  );
}

const locationChartConfig = {
  count: { label: "Absen", color: "var(--chart-1)" },
} satisfies ChartConfig;

export function LocationBarChart({ data }: { data: { location: string; count: number }[] }) {
  return (
    <ChartContainer config={locationChartConfig} className="aspect-auto h-[220px] w-full">
      <BarChart accessibilityLayer data={data} layout="vertical" margin={{ top: 0, right: 12, left: 8, bottom: 0 }}>
        <XAxis type="number" dataKey="count" tickLine={false} axisLine={false} allowDecimals={false} />
        <YAxis type="category" dataKey="location" width={120} tickLine={false} axisLine={false} />
        <ChartTooltip cursor={false} content={<ChartTooltipContent hideLabel={false} />} />
        <Bar dataKey="count" fill="var(--color-count)" radius={6} barSize={18} />
      </BarChart>
    </ChartContainer>
  );
}
