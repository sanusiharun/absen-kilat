"use client";

/* KruHub form adapters preserve native events and date contracts. */

import type { ChangeEvent, ReactNode } from "react";
import { cn } from "@/lib/utils";
import { Input as ShadcnInput } from "@/components/ui/input";
import {
  NativeSelect,
  NativeSelectOption,
} from "@/components/ui/native-select";

type SelectOption = { value: string; label: string };

export function Select({
  value,
  onChange,
  options,
  children,
  className = "",
  selectClassName = "",
  id,
  disabled,
  pill = false,
}: {
  value: string | number;
  onChange: (e: ChangeEvent<HTMLSelectElement>) => void;
  options?: SelectOption[];
  children?: ReactNode;
  className?: string;
  selectClassName?: string;
  id?: string;
  disabled?: boolean;
  pill?: boolean;
}) {
  return (
    <NativeSelect
      id={id}
      value={value}
      onChange={onChange}
      disabled={disabled}
      size={pill ? "sm" : "default"}
      className={cn("w-full", className)}
      selectClassName={cn(
        "w-full",
        pill ? "rounded-full px-3 text-xs font-medium" : "h-[38px] rounded-lg px-3 py-2",
        selectClassName,
      )}
    >
      {options
        ? options.map((option) => (
            <NativeSelectOption key={option.value} value={option.value}>
              {option.label}
            </NativeSelectOption>
          ))
        : children}
    </NativeSelect>
  );
}

export function DateInput({
  value,
  onChange,
  id,
  className = "",
  min,
  max,
  invalid,
}: {
  value: string;
  onChange: (e: ChangeEvent<HTMLInputElement>) => void;
  id?: string;
  className?: string;
  min?: string;
  max?: string;
  invalid?: boolean;
}) {
  return (
    <ShadcnInput
      id={id}
      type="date"
      value={value}
      onChange={onChange}
      min={min}
      max={max}
      aria-invalid={invalid || undefined}
      className={cn("h-[38px] appearance-none dark:[color-scheme:dark]", className)}
    />
  );
}

export function Input({
  value,
  onChange,
  placeholder,
  id,
  className = "",
  type = "text",
}: {
  value: string;
  onChange: (e: ChangeEvent<HTMLInputElement>) => void;
  placeholder?: string;
  id?: string;
  className?: string;
  type?: string;
}) {
  return (
    <ShadcnInput
      id={id}
      type={type}
      value={value}
      onChange={onChange}
      placeholder={placeholder}
      className={className}
    />
  );
}
