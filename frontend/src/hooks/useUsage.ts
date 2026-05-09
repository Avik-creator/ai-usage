import { useState, useEffect, useCallback, useRef } from "react";
import type { ProviderStatus } from "../types";
import { GetAll, Refresh } from "../../wailsjs/go/main/App";
import { EventsOn, EventsOff } from "../../wailsjs/runtime/runtime";

const REFRESH_INTERVAL = 5 * 60 * 1000;

export function useUsage() {
  const [statuses, setStatuses] = useState<ProviderStatus[]>([]);
  const [lastUpdated, setLastUpdated] = useState<Date | null>(null);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [nextUpdateIn, setNextUpdateIn] = useState<number>(0);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const tick = useCallback(() => {
    setNextUpdateIn((prev) => {
      if (prev <= 1) return REFRESH_INTERVAL / 1000;
      return prev - 1;
    });
  }, []);

  useEffect(() => {
    timerRef.current = setInterval(tick, 1000);
    return () => {
      if (timerRef.current) clearInterval(timerRef.current);
    };
  }, [tick]);

  const resetCountdown = useCallback(() => {
    setNextUpdateIn(REFRESH_INTERVAL / 1000);
  }, []);

  const load = useCallback(async () => {
    try {
      const data = await GetAll();
      setStatuses(data as ProviderStatus[]);
      setLastUpdated(new Date());
      resetCountdown();
    } catch (e) {
      console.error("Failed to load usage:", e);
    }
  }, [resetCountdown]);

  useEffect(() => {
    load();
    EventsOn("usage:updated", (data: ProviderStatus[]) => {
      setStatuses(data as ProviderStatus[]);
      setLastUpdated(new Date());
      setIsRefreshing(false);
      resetCountdown();
    });
    return () => {
      EventsOff("usage:updated");
    };
  }, [load, resetCountdown]);

  const refresh = useCallback(async () => {
    setIsRefreshing(true);
    try {
      await Refresh();
    } catch (e) {
      console.error("Refresh failed:", e);
      setIsRefreshing(false);
    }
  }, []);

  return { statuses, lastUpdated, isRefreshing, refresh, nextUpdateIn };
}
