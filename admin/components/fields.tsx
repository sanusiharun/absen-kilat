"use client";

/* KruHub form adapters over the official shadcn/ui (Base UI) Select and
 * Calendar + Popover date picker. Values stay plain strings: Select uses ""
 * for the "none/all" option and DatePicker uses the YYYY-MM-DD date-only
 * contract in local time (no UTC day shift). */

import { useState } from "react";
import { format } from "date-fns";
import { id as localeId } from "date-fns/locale";
import { id as dayPickerId } from "react-day-picker/locale";
import { CalendarIcon, Clock2Icon } from "lucide-react";
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Calendar } from "@/components/ui/calendar";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import {
  Select as ShadcnSelect,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { formatDateOnly, parseDateOnly } from "@/lib/date-only";

export type SelectOption = { value: string; label: string };

export function Select({
  value,
  onValueChange,
  options,
  placeholder,
  className = "",
  id,
  disabled,
  invalid,
  size = "default",
  "aria-label": ariaLabel,
}: {
  value: string;
  onValueChange: (value: string) => void;
  options: SelectOption[];
  placeholder?: string;
  className?: string;
  id?: string;
  disabled?: boolean;
  invalid?: boolean;
  size?: "sm" | "default";
  "aria-label"?: string;
}) {
  // Base UI represents "no value" as null; KruHub forms/filters use "".
  const items = options.map((o) => ({ label: o.label, value: o.value === "" ? null : o.value }));
  return (
    <ShadcnSelect
      items={items}
      value={value === "" ? null : value}
      onValueChange={(v) => onValueChange((v as string | null) ?? "")}
      disabled={disabled}
    >
      <SelectTrigger
        id={id}
        size={size}
        aria-label={ariaLabel}
        aria-invalid={invalid || undefined}
        className={cn("w-full", className)}
      >
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent>
        <SelectGroup>
          {items.map((item) => (
            <SelectItem key={item.value ?? ""} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </ShadcnSelect>
  );
}

const FIRST_MONTH = new Date(1990, 0);
const LAST_MONTH = new Date(new Date().getFullYear() + 5, 11);

export function DatePicker({
  value,
  onValueChange,
  id,
  className = "",
  min,
  max,
  invalid,
  placeholder = "Pilih tanggal",
  clearable = false,
  disabled,
  "aria-label": ariaLabel,
}: {
  value: string;
  onValueChange: (value: string) => void;
  id?: string;
  className?: string;
  min?: string;
  max?: string;
  invalid?: boolean;
  placeholder?: string;
  clearable?: boolean;
  disabled?: boolean;
  "aria-label"?: string;
}) {
  const [open, setOpen] = useState(false);
  const selected = parseDateOnly(value);
  const minDate = parseDateOnly(min);
  const maxDate = parseDateOnly(max);
  const disabledDays = [
    ...(minDate ? [{ before: minDate }] : []),
    ...(maxDate ? [{ after: maxDate }] : []),
  ];
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            variant="outline"
            id={id}
            disabled={disabled}
            aria-label={ariaLabel}
            aria-invalid={invalid || undefined}
            data-empty={!selected}
            className={cn(
              "w-full justify-start px-2.5 font-normal data-[empty=true]:text-muted-foreground",
              className,
            )}
          />
        }
      >
        <CalendarIcon data-icon="inline-start" />
        {selected ? format(selected, "d MMM yyyy", { locale: localeId }) : <span>{placeholder}</span>}
      </PopoverTrigger>
      <PopoverContent className="w-auto p-0" align="start">
        <Calendar
          mode="single"
          locale={dayPickerId}
          captionLayout="dropdown"
          startMonth={FIRST_MONTH}
          endMonth={LAST_MONTH}
          selected={selected}
          defaultMonth={selected ?? maxDate}
          disabled={disabledDays}
          onSelect={(d) => {
            if (!d) return;
            onValueChange(formatDateOnly(d));
            setOpen(false);
          }}
        />
        {clearable && selected && (
          <div className="border-t p-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="w-full"
              onClick={() => {
                onValueChange("");
                setOpen(false);
              }}
            >
              Hapus tanggal
            </Button>
          </div>
        )}
      </PopoverContent>
    </Popover>
  );
}

// Jam saja (HH:mm): komposisi resmi "Calendar — With Time" (InputGroup + ikon jam).
export function TimeInput({
  value,
  onValueChange,
  id,
  required,
  invalid,
  className = "",
  "aria-label": ariaLabel,
}: {
  value: string;
  onValueChange: (value: string) => void;
  id?: string;
  required?: boolean;
  invalid?: boolean;
  className?: string;
  "aria-label"?: string;
}) {
  return (
    <InputGroup className={className}>
      <InputGroupInput
        id={id}
        type="time"
        required={required}
        aria-label={ariaLabel}
        aria-invalid={invalid || undefined}
        value={value}
        onChange={(e) => onValueChange(e.target.value)}
        className="appearance-none [&::-webkit-calendar-picker-indicator]:hidden [&::-webkit-calendar-picker-indicator]:appearance-none"
      />
      <InputGroupAddon>
        <Clock2Icon className="text-muted-foreground" />
      </InputGroupAddon>
    </InputGroup>
  );
}
