"use client";

import { useCallback, useRef, type MouseEvent } from "react";

export function useDialogReturnFocus() {
  const triggerRef = useRef<HTMLElement | null>(null);

  const rememberTrigger = useCallback((event: MouseEvent<HTMLElement>) => {
    triggerRef.current = event.currentTarget;
  }, []);

  const finalFocus = useCallback(() => {
    const trigger = triggerRef.current;
    return trigger?.isConnected && !trigger.hasAttribute("disabled") ? trigger : null;
  }, []);

  return { rememberTrigger, finalFocus };
}
